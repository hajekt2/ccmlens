package exstream

import (
	"context"
	"encoding/binary"
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// ContentDecodeHealth is the repository-wide sequential-reader census.
//
// It includes every non-null COMPONENT and LIBRARYCOMPONENT payload rather
// than only the component types with registered readers. That distinction is
// explicit on each family, so a family with no reader is reported as a named
// boundary instead of disappearing from the denominator.
type ContentDecodeHealth struct {
	Status       string                      `json:"status"`
	Summary      ContentDecodeHealthSummary  `json:"summary"`
	Sources      []ContentDecodeHealthSource `json:"sources"`
	Families     []ContentDecodeHealthFamily `json:"families"`
	Stops        []ContentDecodeHealthStop   `json:"stops,omitempty"`
	VersionStops []ContentDecodeHealthStop   `json:"version_stops,omitempty"`
}

type ContentDecodeHealthSummary struct {
	PayloadRows              int64 `json:"payload_rows"`
	NoContentRows            int64 `json:"no_content_rows"`
	RegisteredReaderRows     int64 `json:"registered_reader_rows"`
	ReadExactly              int64 `json:"read_exactly"`
	Stopped                  int64 `json:"stopped"`
	OutsideSupportedVersions int64 `json:"outside_supported_versions"`
}

type ContentDecodeHealthSource struct {
	Table         string `json:"table"`
	Exists        bool   `json:"exists"`
	Rows          int64  `json:"rows"`
	NoContentRows int64  `json:"no_content_rows"`
}

type ContentDecodeHealthFamily struct {
	ComponentTypes           []int64                     `json:"component_types"`
	Family                   string                      `json:"family"`
	ReaderRegistered         bool                        `json:"reader_registered"`
	Rows                     int64                       `json:"rows"`
	NoContentRows            int64                       `json:"no_content_rows"`
	ReadExactly              int64                       `json:"read_exactly"`
	Stopped                  int64                       `json:"stopped"`
	OutsideSupportedVersions int64                       `json:"outside_supported_versions"`
	Sources                  []ContentDecodeHealthSource `json:"sources"`
}

type ContentDecodeHealthStop struct {
	ComponentTypes []int64 `json:"component_types"`
	Family         string  `json:"family"`
	Reason         string  `json:"reason"`
	Rows           int64   `json:"rows"`
}

type contentDecodeHealthFamilyCensus struct {
	family              ContentDecodeHealthFamily
	componentTypes      map[int64]struct{}
	sourceRows          map[string]int64
	sourceNoContentRows map[string]int64
	stops               map[string]*contentDecodeHealthFindingCensus
	versionStops        map[string]*contentDecodeHealthFindingCensus
}

type contentDecodeHealthFindingCensus struct {
	rows           int64
	componentTypes map[int64]struct{}
}

type contentDecodeHealthCollector struct {
	summary  ContentDecodeHealthSummary
	sources  map[string]ContentDecodeHealthSource
	families map[string]*contentDecodeHealthFamilyCensus
}

type contentDecodeHealthRow struct {
	table         string
	componentType int64
	content       []byte
}

type contentDecodeHealthObservation struct {
	table            string
	componentType    int64
	readerRegistered bool
	noContent        bool
	complete         bool
	stop             string
}

const (
	// Keep enough work in flight to finish a large repository under the CLI's
	// default timeout without retaining the whole population at once.
	contentDecodeHealthBatchSize  = 512
	contentDecodeHealthBatchBytes = 8 << 20
	contentDecodeHealthMaxWorkers = 16
)

func newContentDecodeHealthCollector() *contentDecodeHealthCollector {
	return &contentDecodeHealthCollector{
		sources:  map[string]ContentDecodeHealthSource{},
		families: map[string]*contentDecodeHealthFamilyCensus{},
	}
}

// ContentDecodeHealth reports how the sequential reader handles
// the component payloads stored in a repository.
func (s Store) ContentDecodeHealth(ctx context.Context) (ContentDecodeHealth, error) {
	result, _, err := s.contentDecodeHealth(ctx)
	return result, err
}

func (s Store) contentDecodeHealth(ctx context.Context) (ContentDecodeHealth, designmodel.ComponentPayloadStats, error) {
	if s.readModel == nil {
		return ContentDecodeHealth{}, designmodel.ComponentPayloadStats{}, fmt.Errorf("decode health requires a shared read model")
	}
	collector := newContentDecodeHealthCollector()
	batch := newContentHealthBatch()
	consume := func(rows []contentDecodeHealthRow) {
		for _, observation := range decodeContentHealthBatch(rows) {
			collector.observeResult(observation)
		}
	}
	sources, stats, err := s.readModel.VisitComponentPayloads(ctx, func(row designmodel.ComponentPayload) error {
		batch.append(contentDecodeHealthRow{table: row.Table, componentType: row.ComponentType, content: row.Content}, consume)
		return nil
	})
	if err != nil {
		return ContentDecodeHealth{}, stats, err
	}
	batch.flush(consume)
	if err := ctx.Err(); err != nil {
		return ContentDecodeHealth{}, stats, err
	}
	for _, source := range sources {
		value := collector.sources[source.Table]
		value.Table, value.Exists = source.Table, source.Exists
		collector.sources[source.Table] = value
	}
	return collector.report(), stats, nil
}

func (c *contentDecodeHealthCollector) observeResult(observation contentDecodeHealthObservation) {
	table := observation.table
	componentType := observation.componentType
	source := c.sources[table]
	source.Table = table
	source.Exists = true

	familyName := contentDecodeHealthFamilyName(componentType)
	family := c.families[familyName]
	if family == nil {
		family = &contentDecodeHealthFamilyCensus{
			family: ContentDecodeHealthFamily{
				Family:           familyName,
				ReaderRegistered: observation.readerRegistered,
			},
			componentTypes:      map[int64]struct{}{},
			sourceRows:          map[string]int64{},
			sourceNoContentRows: map[string]int64{},
			stops:               map[string]*contentDecodeHealthFindingCensus{},
			versionStops:        map[string]*contentDecodeHealthFindingCensus{},
		}
		c.families[familyName] = family
	}
	family.componentTypes[componentType] = struct{}{}
	family.family.ReaderRegistered = family.family.ReaderRegistered || observation.readerRegistered

	if observation.noContent {
		c.summary.NoContentRows++
		source.NoContentRows++
		c.sources[table] = source
		family.family.NoContentRows++
		family.sourceNoContentRows[table]++
		return
	}

	c.summary.PayloadRows++
	source.Rows++
	c.sources[table] = source
	family.family.Rows++
	family.sourceRows[table]++
	if observation.readerRegistered {
		c.summary.RegisteredReaderRows++
	}

	if observation.complete {
		c.summary.ReadExactly++
		family.family.ReadExactly++
	} else {
		reason := strings.TrimSpace(observation.stop)
		if reason == "" {
			reason = "reader stopped without a named reason"
		}
		c.summary.Stopped++
		family.family.Stopped++
		recordContentDecodeHealthFinding(family.stops, reason, componentType)
		if isContentDecodeVersionStop(reason) {
			c.summary.OutsideSupportedVersions++
			family.family.OutsideSupportedVersions++
			recordContentDecodeHealthFinding(family.versionStops, reason, componentType)
		}
	}

}

func recordContentDecodeHealthFinding(
	findings map[string]*contentDecodeHealthFindingCensus,
	key string,
	componentType int64,
) {
	finding := findings[key]
	if finding == nil {
		finding = &contentDecodeHealthFindingCensus{componentTypes: map[int64]struct{}{}}
		findings[key] = finding
	}
	finding.rows++
	finding.componentTypes[componentType] = struct{}{}
}

func newContentDecodeHealthObservation(
	table string,
	componentType int64,
	content []byte,
) contentDecodeHealthObservation {
	observation := contentDecodeHealthObservation{
		table:            table,
		componentType:    componentType,
		readerRegistered: payload.ReadsComponentType(int32(componentType)),
	}
	if len(content) == 0 {
		observation.noContent = true
		return observation
	}
	if len(content) < 4 {
		observation.stop = "payload is shorter than the four-byte version word"
		return observation
	}
	read := payload.ReadComponent(content, int32(componentType))
	observation.complete = read.Complete
	observation.stop = read.Stopped
	return observation
}

func decodeContentHealthBatch(rows []contentDecodeHealthRow) []contentDecodeHealthObservation {
	observations := make([]contentDecodeHealthObservation, len(rows))
	if len(rows) == 0 {
		return observations
	}
	workers := min(runtime.GOMAXPROCS(0), contentDecodeHealthMaxWorkers, len(rows))
	jobs := make(chan int)
	var wait sync.WaitGroup
	wait.Add(workers)
	for range workers {
		go func() {
			defer wait.Done()
			for index := range jobs {
				row := rows[index]
				observations[index] = newContentDecodeHealthObservation(
					row.table,
					row.componentType,
					row.content,
				)
			}
		}()
	}
	for index := range rows {
		jobs <- index
	}
	close(jobs)
	wait.Wait()
	return observations
}

func (c *contentDecodeHealthCollector) report() ContentDecodeHealth {
	report := ContentDecodeHealth{Status: "healthy", Summary: c.summary}
	if c.summary.PayloadRows == 0 {
		report.Status = "unavailable"
	} else if c.summary.Stopped > 0 {
		report.Status = "findings"
	}

	for _, table := range []string{"COMPONENT", "LIBRARYCOMPONENT"} {
		source, ok := c.sources[table]
		if !ok {
			source = ContentDecodeHealthSource{Table: table}
		}
		report.Sources = append(report.Sources, source)
	}

	familyNames := make([]string, 0, len(c.families))
	for familyName := range c.families {
		familyNames = append(familyNames, familyName)
	}
	sort.Strings(familyNames)
	for _, familyName := range familyNames {
		census := c.families[familyName]
		for componentType := range census.componentTypes {
			census.family.ComponentTypes = append(census.family.ComponentTypes, componentType)
		}
		sort.Slice(census.family.ComponentTypes, func(i, j int) bool {
			return census.family.ComponentTypes[i] < census.family.ComponentTypes[j]
		})
		for _, table := range []string{"COMPONENT", "LIBRARYCOMPONENT"} {
			rows := census.sourceRows[table]
			noContentRows := census.sourceNoContentRows[table]
			if rows > 0 || noContentRows > 0 {
				census.family.Sources = append(census.family.Sources, ContentDecodeHealthSource{
					Table:         table,
					Exists:        true,
					Rows:          rows,
					NoContentRows: noContentRows,
				})
			}
		}
		report.Families = append(report.Families, census.family)
		for _, reason := range sortedContentDecodeHealthKeys(census.stops) {
			finding := census.stops[reason]
			report.Stops = append(report.Stops, ContentDecodeHealthStop{
				ComponentTypes: sortedContentDecodeHealthComponentTypes(finding.componentTypes),
				Family:         census.family.Family,
				Reason:         reason,
				Rows:           finding.rows,
			})
		}
		for _, reason := range sortedContentDecodeHealthKeys(census.versionStops) {
			finding := census.versionStops[reason]
			report.VersionStops = append(report.VersionStops, ContentDecodeHealthStop{
				ComponentTypes: sortedContentDecodeHealthComponentTypes(finding.componentTypes),
				Family:         census.family.Family,
				Reason:         reason,
				Rows:           finding.rows,
			})
		}
	}
	return report
}

func sortedContentDecodeHealthKeys(values map[string]*contentDecodeHealthFindingCensus) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedContentDecodeHealthComponentTypes(values map[int64]struct{}) []int64 {
	componentTypes := make([]int64, 0, len(values))
	for componentType := range values {
		componentTypes = append(componentTypes, componentType)
	}
	sort.Slice(componentTypes, func(i, j int) bool {
		return componentTypes[i] < componentTypes[j]
	})
	return componentTypes
}

// isContentDecodeVersionStop separates a version ceiling from every other stop.
//
// It keys on the boundary code rather than on the sentence, because the code is
// the stable half of a stop and the wording around it is not. Every class
// version ceiling renders its code as "[CLS-nnn]" and nothing else does.
func isContentDecodeVersionStop(reason string) bool {
	return strings.Contains(reason, "[CLS-")
}

func contentDecodeHealthFamilyName(componentType int64) string {
	switch componentType {
	case 2, 20:
		return "shape"
	case 5:
		return "table"
	case 6:
		return "image"
	case 8:
		return "text-frame"
	case 12:
		return "component-id-list"
	case 13:
		return "barcode"
	case 14:
		return "text-flow"
	case 15:
		return "paragraph"
	case 19:
		return "reference"
	case 37:
		return "group"
	case 38, 39, 40:
		return "live-control"
	case 43:
		return "container"
	default:
		return "component-type-" + strconv.FormatInt(componentType, 10)
	}
}

// ContentDecodeRejectionReason is the bounded diagnostic taxonomy for a
// payload or text slice that an existing structural gate rejected. It is
// instrumentation only: unattributed is used when the current decoder does not
// expose a more specific gate without adding new recognition logic.
type ContentDecodeRejectionReason string

const (
	ContentDecodeRejectionPayloadUnavailable           ContentDecodeRejectionReason = "payload-unavailable"
	ContentDecodeRejectionUnrecognizedHeader           ContentDecodeRejectionReason = "unrecognized-header"
	ContentDecodeRejectionEnvelopeLengthMismatch       ContentDecodeRejectionReason = "envelope-length-mismatch"
	ContentDecodeRejectionMarkerNotFound               ContentDecodeRejectionReason = "marker-not-found"
	ContentDecodeRejectionEnvelopeNotUnique            ContentDecodeRejectionReason = "envelope-not-unique"
	ContentDecodeRejectionTrailerInvalid               ContentDecodeRejectionReason = "trailer-invalid"
	ContentDecodeRejectionParagraphBodyUnrecognized    ContentDecodeRejectionReason = "paragraph-body-unrecognized"
	ContentDecodeRejectionTextEnvelopeUnrecognized     ContentDecodeRejectionReason = "text-envelope-unrecognized"
	ContentDecodeRejectionTextBodyUnrecognized         ContentDecodeRejectionReason = "text-body-unrecognized"
	ContentDecodeRejectionGroupBodyUnrecognized        ContentDecodeRejectionReason = "group-body-unrecognized"
	ContentDecodeRejectionTableEnvelopeUnrecognized    ContentDecodeRejectionReason = "table-envelope-unrecognized"
	ContentDecodeRejectionTableBodyStreamUnvalidated   ContentDecodeRejectionReason = "table-body-stream-unvalidated"
	ContentDecodeRejectionTableBodyEnvelopeUnvalidated ContentDecodeRejectionReason = "table-body-envelope-unvalidated"
	ContentDecodeRejectionUnsupportedComponentType     ContentDecodeRejectionReason = "unsupported-component-type"
	ContentDecodeRejectionUnattributed                 ContentDecodeRejectionReason = "unattributed"
)

func finalizeContentPayloadDecodeResult(result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	if result.Status == "decoded" || result.RejectionReason != "" {
		return result
	}
	result.RejectionReason = classifyContentDecodeRejection(result.Reason)
	return result
}

func classifyContentDecodeRejection(reason string) ContentDecodeRejectionReason {
	lower := strings.ToLower(reason)
	switch {
	case strings.Contains(lower, "payload is empty"):
		return ContentDecodeRejectionPayloadUnavailable
	case strings.Contains(lower, "unsupported content header"):
		return ContentDecodeRejectionUnrecognizedHeader
	case strings.Contains(lower, "not uniquely"),
		strings.Contains(lower, "multiple valid candidates"),
		strings.Contains(lower, "overlap"):
		return ContentDecodeRejectionEnvelopeNotUnique
	case strings.Contains(lower, "trailer"),
		strings.Contains(lower, "terminator"),
		strings.Contains(lower, "suffix"):
		return ContentDecodeRejectionTrailerInvalid
	case strings.Contains(lower, "truncated"),
		strings.Contains(lower, "shorter"),
		strings.Contains(lower, "aligned"),
		strings.Contains(lower, "length"),
		strings.Contains(lower, "bounds"):
		return ContentDecodeRejectionEnvelopeLengthMismatch
	case strings.Contains(lower, "marker"),
		strings.Contains(lower, "prefix"),
		strings.Contains(lower, "0 candidates"),
		strings.Contains(lower, "0 validated candidates"):
		return ContentDecodeRejectionMarkerNotFound
	case strings.Contains(lower, "structured 0x71"):
		return ContentDecodeRejectionParagraphBodyUnrecognized
	case strings.Contains(lower, "group-member") && strings.Contains(lower, "body"):
		return ContentDecodeRejectionGroupBodyUnrecognized
	case strings.Contains(lower, "text body"):
		return ContentDecodeRejectionTextBodyUnrecognized
	case strings.Contains(lower, "table cell body streams"):
		return ContentDecodeRejectionTableBodyStreamUnvalidated
	case strings.Contains(lower, "table cell body envelope"):
		return ContentDecodeRejectionTableBodyEnvelopeUnvalidated
	default:
		return ContentDecodeRejectionUnattributed
	}
}

func isUnsupportedComponentPayload(componentType int64, raw []byte) bool {
	if len(raw) < 4 {
		return false
	}
	header := binary.LittleEndian.Uint32(raw[:4])
	if header == 0xffffffff {
		return componentType != 37
	}
	if header != 0xffffff48 {
		return false
	}
	return !payload.ReadsComponentType(int32(componentType))
}

func isUnsupportedLibraryComponentPayload(componentType int64, raw []byte) bool {
	if len(raw) < 4 || binary.LittleEndian.Uint32(raw[:4]) != 0xffffff48 {
		return false
	}
	return !payload.ReadsComponentType(int32(componentType))
}
