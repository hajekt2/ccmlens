package pub

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/designstate"
)

// SearchSchemaVersion is the compatibility boundary for the package search
// document. It starts at 1 because no search document has been released: this
// is the first one, not a revision of an older shape.
const SearchSchemaVersion = 1

// PackageSearchKind names the search document. Like every other document this
// CLI writes, it says what it is, so a stored file is identified rather than
// guessed at from the fields present.
const PackageSearchKind = "package_search"

// SearchSnippetLimit bounds a hit's snippet in characters, counting the
// ellipses that mark a cut. A search that returned whole code bodies would be a
// default report with extra steps, and a caller that wants the whole body
// already has it from the report at detailed depth.
const SearchSnippetLimit = 160

// SearchHit is one field of one package object that contains the term.
//
// A hit is a field, not an object, because the same object can answer a query
// in its name, in its wording, and in its source, and a caller that has to say
// which one reads the report otherwise. The identity members mirror the report
// object's own so a hit can be paired back to it: object_type plus oi is the
// report's pairing key, and name is what a reader recognizes.
type SearchHit struct {
	ObjectType string  `json:"object_type"`
	Name       string  `json:"name"`
	OI         *uint32 `json:"oi,omitempty"`
	Field      string  `json:"field"`
	Snippet    string  `json:"snippet"`
}

// SearchTypeCount is how many of the matching fields belong to one object type.
//
// It is a count of hits, not of objects: one object can answer through its name,
// its settings and its wording at once, and each of those is a place the term
// occurs.
type SearchTypeCount struct {
	ObjectType string `json:"object_type"`
	Hits       int    `json:"hits"`
}

// SearchResult is one package's search page.
//
// The pagination members carry the same names and meaning as their design
// `object search` counterparts, so one pager reads both CLIs. The document also
// states the depth it searched at: wording and source exist in detailed only,
// and an empty hit list means something different when the reader can see that
// the search did look at them.
//
// `total_hits` and `hits_by_object_type` describe the whole searched scope, not
// the page, so one call answers "how many places say this" without walking every
// page to find out. A page is a delivery limit, not the bound on the answer. The
// report emits both on every run, including a search that matched nothing, and
// the published schema declares them optional: a search document saved before the
// counts existed has no such member, and a schema that demanded one would reject
// a stored answer that nothing about this release invalidated.
type SearchResult struct {
	SchemaVersion int      `json:"schema_version"`
	Kind          string   `json:"kind"`
	JSONMode      JSONMode `json:"json_mode"`
	ToolVersion   string   `json:"tool_version"`
	File          string   `json:"file"`
	SHA256        string   `json:"sha256"`
	Term          string   `json:"term"`
	// ObjectTypes is the --type selection the search was narrowed to, absent
	// when it covered the whole package. The package report carries the same
	// member, so a search and a report can be shown to describe one scope.
	ObjectTypes []string `json:"object_types,omitempty"`
	Offset      int      `json:"offset"`
	Limit       int      `json:"limit"`
	TotalHits   int      `json:"total_hits" jsonschema:"optional" description:"Matching fields in the whole searched scope, not the page, so it does not change with --offset. A zero means no field matched; the field is optional so a search document that carries no counts still validates."`
	HasMore     bool     `json:"has_more"`
	// HitsByObjectType splits TotalHits by object type. It is written as an empty
	// array when nothing matched, so a reader never has to tell "no type matched"
	// apart from a build that did not count.
	HitsByObjectType []SearchTypeCount    `json:"hits_by_object_type" jsonschema:"optional" description:"How total_hits splits by object type, the type holding the most matches first and the type name breaking a tie. It covers the whole searched scope, so it does not change with --offset, and it reports nothing when no field matched."`
	Format           FormatGeneration     `json:"format"`
	Warnings         []string             `json:"warnings,omitempty"`
	UnsupportedTypes []UnknownCatalogType `json:"unsupported_types,omitempty"`
	Hits             []SearchHit          `json:"hits"`
}

// searchGCPercent and searchMemoryLimit bound a search's garbage: never collect
// less often than a multiple of the live set, and never let that budget grow past
// a stated amount of memory.
const (
	searchGCPercent   = 600
	searchMemoryLimit = 320 << 20
)

// SearchPackage searches one package file, taking each object's searchable
// values as its text is read and keeping only the hits.
//
// This is the same answer a search over the full report of the same file gives,
// and it is the one command a user runs: a package's text is its largest detail,
// and a search that keeps the whole decoded package in order to look at it holds
// the package's memory rather than the hits'. The objects are still visited in
// report order and matched by the same searchableValues, so hits and their order
// are the ones the snapshot route reports.
func SearchPackage(path, term string, offset, limit int, objectTypes []string) (SearchResult, error) {
	data, release, err := mapPackageFile(path)
	if err != nil {
		return SearchResult{}, err
	}
	defer release()
	// A search reads a package of hundreds of megabytes while holding almost
	// none of it: each owner's text is released once it has been matched. The
	// collector sizes its next cycle from the live heap, so a live set this
	// small turns one pass into hundreds of collections that together cost more
	// CPU than the pass. The cycle budget is therefore a multiple of what the
	// search keeps rather than a fraction of the package it reads, and it is
	// capped so a package holding more objects does not get a budget that costs
	// more memory than the read saves.
	previousGCPercent := debug.SetGCPercent(searchGCPercent)
	previousMemoryLimit := debug.SetMemoryLimit(searchMemoryLimit)
	defer func() {
		debug.SetGCPercent(previousGCPercent)
		debug.SetMemoryLimit(previousMemoryLimit)
	}()
	search := newSearchMatches(term)
	selected := make(map[string]struct{}, len(objectTypes))
	for _, objectType := range objectTypes {
		selected[objectType] = struct{}{}
	}
	report, err := buildPackageReportVisit(path, data, true, func(object *PackageObject) {
		if len(selected) > 0 {
			if _, ok := selected[object.ObjectType]; !ok {
				return
			}
		}
		search.add(snapshotObject(*object, true))
	})
	if err != nil {
		return SearchResult{}, err
	}
	return search.page(SearchResult{
		SchemaVersion: SearchSchemaVersion, Kind: PackageSearchKind, JSONMode: report.Mode,
		ToolVersion: buildinfo.Version, File: report.File, SHA256: report.SHA256,
		Term: term, ObjectTypes: narrowScope(nil, objectTypes), Offset: offset, Limit: limit,
		Format: report.Format, Warnings: report.Warnings,
		UnsupportedTypes: report.UnknownCatalogTypes,
	}), nil
}

// searchMatches collects every field that contains a term, in the order the
// objects are offered.
type searchMatches struct {
	needle []rune
	hits   []SearchHit
}

func newSearchMatches(term string) *searchMatches {
	return &searchMatches{needle: foldRunes(term)}
}

func (matches *searchMatches) add(object SnapshotObject) {
	for _, value := range searchableValues(object) {
		index, matched := matchFolded(value, matches.needle)
		if index < 0 {
			continue
		}
		matches.hits = append(matches.hits, SearchHit{
			ObjectType: object.ObjectType,
			Name:       object.Name,
			OI:         object.OI,
			Field:      value.field,
			Snippet:    snippet(matched, index, len(matches.needle)),
		})
	}
}

// page cuts the collected hits into one page, on a header the caller filled from
// the document it searched. The counts are read off the whole collected hit list
// rather than the page, so they hold whatever --offset and --limit were asked
// for: the walk already found every match, so stating how many there were costs
// one pass over hits it is keeping anyway. Both counts are written even when the
// list is empty, so a reader can tell a search that matched nothing apart from a
// build that never counted.
func (matches *searchMatches) page(header SearchResult) SearchResult {
	page, hasMore := searchPage(matches.hits, header.Offset, header.Limit)
	if page == nil {
		page = []SearchHit{}
	}
	header.TotalHits = len(matches.hits)
	header.HitsByObjectType = searchCountsByType(matches.hits)
	header.HasMore = hasMore
	header.Hits = page
	return header
}

// searchCountsByType tallies the hits per object type, leading with the type that
// holds the most so the answer to "where is this concentrated" reads first. The
// type name breaks a tie, and neither the map iteration nor a locale can reach
// the output, so one package and one term count identically on every run. No
// type is counted with zero hits, the counts sum to the total, and a search that
// matched nothing gets an empty list rather than an absent member: the count is
// written on every run.
func searchCountsByType(hits []SearchHit) []SearchTypeCount {
	counted := make(map[string]int, len(hits))
	for _, hit := range hits {
		counted[hit.ObjectType]++
	}
	rows := make([]SearchTypeCount, 0, len(counted))
	for objectType, count := range counted {
		rows = append(rows, SearchTypeCount{ObjectType: objectType, Hits: count})
	}
	sort.Slice(rows, func(first, second int) bool {
		if rows[first].Hits != rows[second].Hits {
			return rows[first].Hits > rows[second].Hits
		}
		return rows[first].ObjectType < rows[second].ObjectType
	})
	return rows
}

// searchPage slices one page and reports whether a further one exists. The
// whole hit list is known before the page is cut, so has_more is decided against
// it rather than inferred from a full page, which is what a caller that only sees
// one page would otherwise have to guess.
func searchPage(hits []SearchHit, offset, limit int) ([]SearchHit, bool) {
	if offset >= len(hits) {
		return []SearchHit{}, false
	}
	end := offset + limit
	hasMore := end < len(hits)
	if end > len(hits) {
		end = len(hits)
	}
	return hits[offset:end], hasMore
}

// FormatTextSearch renders the hits as one line each. The JSON document is the
// contract; this is the operator view, and it carries the same four facts a hit
// carries so a reader can go from a line to `inspect` or a filtered report.
func FormatTextSearch(result SearchResult) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Package     : %s\n", result.File)
	fmt.Fprintf(&out, "SHA-256     : %s\n", result.SHA256)
	fmt.Fprintf(&out, "Term        : %s\n", result.Term)
	scope := "the whole package"
	if len(result.ObjectTypes) > 0 {
		scope = strings.Join(result.ObjectTypes, ", ")
	}
	fmt.Fprintf(&out, "Scope       : %s\n", scope)
	fmt.Fprintf(&out, "Depth       : %s\n", result.JSONMode)
	fmt.Fprintf(&out, "Matches     : %d field%s match the term\n", result.TotalHits, plural(result.TotalHits))
	if len(result.HitsByObjectType) > 1 {
		counts := make([]string, 0, len(result.HitsByObjectType))
		for _, row := range result.HitsByObjectType {
			counts = append(counts, fmt.Sprintf("%s %d", row.ObjectType, row.Hits))
		}
		fmt.Fprintf(&out, "By type     : %s\n", strings.Join(counts, ", "))
	}
	if len(result.Hits) == 0 {
		out.WriteString("\nNo object in this package matches the term.\n")
		return out.String()
	}
	// The name and the field are the answer to "where", so their columns grow
	// to the longest value on the page instead of cutting it: two rules whose
	// names differ only past a fixed width would otherwise print as one.
	nameWidth, fieldWidth := len("NAME"), len("FIELD")
	for _, hit := range result.Hits {
		nameWidth = max(nameWidth, utf8.RuneCountInString(hit.Name))
		fieldWidth = max(fieldWidth, utf8.RuneCountInString(hit.Field))
	}
	fmt.Fprintf(&out, "\n%-20s %-*s %-*s %s\n", "OBJECT TYPE", nameWidth, "NAME", fieldWidth, "FIELD", "MATCH")
	for _, hit := range result.Hits {
		fmt.Fprintf(&out, "%-20s %-*s %-*s %s\n", clip(hit.ObjectType, 20), nameWidth, hit.Name, fieldWidth, hit.Field, hit.Snippet)
	}
	if result.HasMore {
		fmt.Fprintf(&out, "\nMore matches follow: --offset %d --limit %d\n", result.Offset+result.Limit, result.Limit)
	}
	return out.String()
}

// plural marks a count of one, because "0 fields" and "1 fields" read as a
// template that did not look at the number.
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// clip keeps the object type column readable. It cuts the value rather than
// wrapping it, because a wrapped row stops being one row.
func clip(value string, width int) string {
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	return string(runes[:width-1]) + "…"
}

// searchableValue is one searchable string of one object, named by the report
// field it came from.
//
// label carries a second string to match when the value itself is not what a
// reader would type: a variable setting's own name. A hit is still one hit, so
// a setting whose name and value both match is reported once, on its value.
type searchableValue struct {
	field string
	text  string
	label string
}

// searchableValues lists every field of a report object that search reads, in
// the order a hit on it is reported.
//
// The wording fields overlap on purpose. `text_content` holds the content
// streams the package stored for the object, `text_runs` holds the wording of
// the text boxes attributed to it, and `composed_text_runs` holds the flattened
// composed stream. Neither contains the others: a
// multi-language signature survives only as a content stream, and the wording
// of components placed on a page survives only in its composed stream. So one
// phrase can be reported twice for one object, once per field that carries it,
// and the FIELD column says which.
//
// Fields outside the search scope - data-file mappings, function argument
// declarations, font properties, and availability declarations - are not read.
func searchableValues(object SnapshotObject) []searchableValue {
	values := make([]searchableValue, 0, 8)
	if object.Name != "" {
		values = append(values, searchableValue{field: "name", text: object.Name})
	}
	for _, setting := range []struct{ field, text string }{
		{"data_type", object.DataType},
		{"calc_method", object.CalcMethod},
		{"compute_time", object.ComputeTime},
		{"post_sort", object.PostSort},
	} {
		if setting.text != "" {
			values = append(values, searchableValue{field: setting.field, text: setting.text})
		}
	}
	if object.VariableSettings != nil {
		values = append(values, walkSettings(reflect.ValueOf(object.VariableSettings), "variable_settings")...)
	}
	if object.Code != nil && *object.Code != "" {
		values = append(values, searchableValue{field: "code", text: *object.Code})
	}
	for index, stream := range object.TextContent {
		if stream != "" {
			values = append(values, searchableValue{field: fmt.Sprintf("text_content[%d]", index), text: stream})
		}
	}
	if wording := renderRunWordings(object.TextRuns); wording != "" {
		values = append(values, searchableValue{field: "text_runs", text: wording})
	}
	if wording := renderRunWordings(object.ComposedTextRuns); wording != "" {
		values = append(values, searchableValue{field: "composed_text_runs", text: wording})
	}
	return values
}

// renderRunWordings folds styled runs into the wording they represent: literal
// text as itself and a reference as the variable's name in braces, which is how
// `text_content` renders the same reference. Runs are consecutive fragments of
// one stream, so searching the folded stream finds a phrase that a font or
// colour change splits across two runs.
func renderRunWordings(runs []TextRun) string {
	runs = wordingRuns(runs)
	if len(runs) == 0 {
		return ""
	}
	var out strings.Builder
	for _, run := range runs {
		if run.Kind == designstate.RunVariable {
			out.WriteString("{" + run.Variable + "}")
			continue
		}
		out.WriteString(run.Text)
	}
	return out.String()
}

// walkSettings collects every variable setting this build decoded, addressed by
// the JSON path the report publishes it at, so a hit names the setting a reader
// then finds in the report. A setting that is absent contributes nothing: an
// absent setting is not a value, and matching an empty one would report a
// variable as holding a default it does not have.
//
// The settings types publish strings and counts, so those are the two leaves
// read here. A setting of another kind needs a case here as well as a
// field on the settings type, or search would skip it silently.
func walkSettings(value reflect.Value, path string) []searchableValue {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return nil
		}
		return walkSettings(value.Elem(), path)
	case reflect.Struct:
		var values []searchableValue
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name == "" || name == "-" {
				name = field.Name
			}
			values = append(values, walkSettings(value.Field(index), path+"."+name)...)
		}
		return values
	case reflect.Slice:
		var values []searchableValue
		for index := 0; index < value.Len(); index++ {
			values = append(values, walkSettings(value.Index(index), fmt.Sprintf("%s[%d]", path, index))...)
		}
		return values
	case reflect.String:
		if value.String() == "" {
			return nil
		}
		return []searchableValue{{field: path, text: value.String(), label: leafName(path)}}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return []searchableValue{{field: path, text: strconv.FormatUint(value.Uint(), 10), label: leafName(path)}}
	default:
		return nil
	}
}

// leafName is the last segment of a settings path, which is the name a reader
// types when asking which variables carry that setting.
func leafName(path string) string {
	if index := strings.LastIndexByte(path, '.'); index >= 0 {
		path = path[index+1:]
	}
	if index := strings.LastIndexByte(path, '['); index >= 0 {
		path = path[:index]
	}
	return path
}

// EncodeSearchResult renders the document. Compact output is one line because a
// caller that pipes a search into another command should not have to know that
// JSON can be pretty-printed.
func EncodeSearchResult(result SearchResult, compact bool) (string, error) {
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(result); err != nil {
		return "", fmt.Errorf("encode JSON: %w", err)
	}
	return out.String(), nil
}
