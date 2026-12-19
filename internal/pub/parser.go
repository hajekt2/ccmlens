package pub

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

func extractDesignManagerVersion(catalog *packageCatalog) *string {
	if catalog == nil {
		return nil
	}
	return stringPtr(fmt.Sprint(catalog.designManagerVersion))
}

// packageObjectVersionLabels maps the package object version selector at header
// offset 0x80 to the label the package overview prints. A selector above 8
// prints no line at all. This is a package **approval state**, not a version
// number.
//
// Four of the labels end in a user name or a version label, which this package
// cannot reproduce and does not try to: the state is copied from the header,
// and the name is not stored in the archive. Those four report the state alone,
// which is what the package actually declares.
//
// Cases 7 and 8 carry fixed wording for an empty label: "Version label"
// and "Custom approval state" are printed verbatim when the string is not set.
var packageObjectVersionLabels = map[uint32]string{
	0: "WIP for user",
	1: "WIP for all users",
	2: "Approved only",
	3: "Submitted for user",
	4: "Submitted or Approved only",
	5: "Rejected for user",
	6: "Rejected for all users",
	7: "Version label",
	8: "Custom approval state",
}

func extractPackageObjectVersion(data []byte) *string {
	offset := 0x80
	if markerEnd, ok := packageHeaderEnd(data); ok {
		_, createdByEnd, createdByOK := readEncodedString(data, markerEnd+12)
		if createdByOK {
			offset = createdByEnd + 40
		}
	}
	if offset < 0 || offset+4 > len(data) {
		return nil
	}
	if label, ok := packageObjectVersionLabels[u32(data, offset)]; ok {
		return stringPtr(label)
	}
	return nil
}

func BuildPackageReport(path string, includeDetail bool) (*PackageReport, error) {
	data, release, err := mapPackageFile(path)
	if err != nil {
		return nil, err
	}
	defer release()
	return buildPackageReportData(path, data, includeDetail)
}

func buildPackageReportData(path string, data []byte, includeDetail bool) (*PackageReport, error) {
	return buildPackageReportVisit(path, data, includeDetail, nil)
}

// buildPackageReportVisit builds the report, handing each object to visit as soon
// as its text is projected. A visitor reads what it needs from the object and
// then drops the text, which is what keeps a package-sized text set out of the
// peak of a command that answers one object at a time. The report's objects are
// the same either way; only the moment their wording is released differs.
func buildPackageReportVisit(path string, data []byte, includeDetail bool,
	visit func(*PackageObject)) (*PackageReport, error) {
	containerWarnings, err := validatePackage(data)
	if err != nil {
		return nil, err
	}
	catalog, err := readPackageCatalog(data)
	if err != nil {
		return nil, err
	}
	if len(catalog.rows) == 0 {
		return nil, fmt.Errorf("invalid package: catalog is empty")
	}
	header := readPackageHeader(data)
	overview := map[string]any{
		"creation_date": ptrValue(header.creationDate), "created_by": ptrValue(header.createdBy),
		"design_manager_version": ptrValue(extractDesignManagerVersion(catalog)),
		"application":            ptrValue(header.appName), "application_path": ptrValue(readApplicationPath(data)),
		"application_oi":         ptrValue(headerAppOI(header)),
		"application_revised":    ptrValue(header.appRevisedDate),
		"application_version":    ptrValue(headerAppVersion(header)),
		"package_as_of_date":     ptrValue(header.asOfDate),
		"package_object_version": ptrValue(extractPackageObjectVersion(data)),
	}
	objects, unknownTypes := buildInventory(data, catalog)
	attachFileInfo(objects, data, catalog)
	// Variable settings are inventory metadata and are reported in every mode,
	// as file information is. The reader validates the complete versioned field
	// sequence against the object's own block-run boundary.
	attachVariableInfo(objects, data, catalog)
	// Embedded code, stored sources, and paragraph text all require whole-file
	// scans and are only ever reported in detail mode, so the default inventory
	// report never pays for them.
	if includeDetail {
		code := readCodeRecords(data, catalog)
		attachCodeArtifacts(objects, code)
		attachStoredSources(objects, data, code)
		attachTextContentEach(objects, data, catalog, visit)
	}
	// buildInventory already emits objects in report order, so no sort is needed.
	counts := map[string]int{}
	for _, object := range objects {
		counts[object.ObjectType]++
	}
	summaryCounts := orderedCounts(counts)
	summary := map[string]any{"object_count": len(objects), "counts_by_type": summaryCounts}
	updateVariableDefaultSummary(summary, objects)
	digest := sha256.Sum256(data)
	generation := describeGeneration(catalog.designManagerVersion)
	return &PackageReport{
		File: path, SHA256: hex.EncodeToString(digest[:]), Mode: reportMode(includeDetail),
		Overview: overview, Objects: objects,
		Summary:             summary,
		UnknownCatalogTypes: unknownTypes,
		Format:              generation,
		Warnings:            append(generation.generationWarnings(), containerWarnings...),
	}, nil
}

// reportMode names the depth a report was built at, so the report itself states
// whether an absent code body means "no code" or "not decoded".
func reportMode(includeDetail bool) JSONMode {
	if includeDetail {
		return JSONModeDetailed
	}
	return JSONModeStandard
}

func ptrValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

// objectTypeSortRanks ranks each semantic object type by the position of its
// section in the format's report. Two type codes can share one semantic name -
// the two encoding sections do - and the first section wins, as a scan in
// section order would. It is built once because the diff sorts by it per
// finding, where a scan would cost a full pass over the section list each time.
var objectTypeSortRanks = func() map[string]int {
	ranks := make(map[string]int, len(reportSections))
	for i, code := range reportSections {
		name := objectTypeName(code)
		if _, seen := ranks[name]; !seen {
			ranks[name] = i
		}
	}
	return ranks
}()

// objectTypeSortOrder ranks a semantic object type by the position of its section
// in the format's report, so summary counts follow report order.
func objectTypeSortOrder(value string) int {
	if rank, ok := objectTypeSortRanks[value]; ok {
		return rank
	}
	return len(reportSections)
}

type orderedCount struct {
	Name  string
	Count int
}

func orderedCounts(counts map[string]int) map[string]int {
	items := make([]orderedCount, 0, len(counts))
	for name, count := range counts {
		items = append(items, orderedCount{name, count})
	}
	sort.Slice(items, func(i, j int) bool {
		if objectTypeSortOrder(items[i].Name) != objectTypeSortOrder(items[j].Name) {
			return objectTypeSortOrder(items[i].Name) < objectTypeSortOrder(items[j].Name)
		}
		return items[i].Name < items[j].Name
	})
	out := make(map[string]int, len(items))
	for _, item := range items {
		out[item.Name] = item.Count
	}
	return out
}
