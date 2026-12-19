package exstream

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func compactStringMap(values map[string]string) map[string]string {
	result := map[string]string{}
	for key, value := range values {
		if strings.TrimSpace(value) != "" && strings.TrimSpace(value) != "0" {
			result[key] = value
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func compactStringSlice(values ...string) []string {
	var result []string
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, value)
		}
	}
	return result
}

func documentPagePositionLabel(code string) string {
	switch strings.TrimSpace(code) {
	case "0":
		return "as-placed"
	case "1":
		return "specific"
	case "2":
		return "campaign"
	case "3":
		return "flow-page"
	case "4":
		return "last-flow-page"
	case "5":
		return "last-flow-page-always"
	case "6":
		return "pass-through-filler-auto"
	case "7":
		return "pass-through-fixed-number"
	default:
		return ""
	}
}

func parseInt(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// DeletedLifecycleLabel is the state a deleted row is in, whether the row stores
// a lifecycle code in the Trashcan range or only the Trashcan folder link that a
// row without a code has. It is the label VersionStatusLabel already gives a
// stored deleted code, named once so a row that proves its delete the other way
// publishes the same word.
const DeletedLifecycleLabel = "Deleted"

// VersionStatusLabel names the lifecycle state one stored VERSION_STATUS code
// records. A soft-deleted version stores 1000 + the status it held, and restore
// reverses that offset, so every code from 1000 to 1500 names a deleted
// version: 1002 is a deleted Approved version and 1003 a deleted Archived one.
func VersionStatusLabel(status int64) string {
	switch status {
	case 0:
		return "WIP"
	case 2:
		return "Approved"
	case 3:
		return "Archived"
	}
	if status >= int64(catalog.TrashcanStatusOffset) && status <= int64(catalog.TrashcanDeletedStatusMax) {
		return DeletedLifecycleLabel
	}
	if status > 0 {
		return "Other"
	}
	return ""
}

// rowStatus reads one row's stored lifecycle code and the label to publish for
// it. It publishes what settledRowStatus settles, and WIP for code zero when the
// row settles nothing: a table without the column whose row sits in an ordinary
// folder, or a versioned row whose projection omits the column.
func rowStatus(table string, row map[string]string) (status int64, label string) {
	if status, label, settled := settledRowStatus(table, row); settled {
		return status, label
	}
	return 0, VersionStatusLabel(0)
}

// settledRowStatus answers the lifecycle question one row can prove and says
// whether it can answer at all, so every surface that publishes a row's state
// answers from the same rule:
//   - A stored VERSION_STATUS settles it with that code's label.
//   - A row of a table that stores VERSION_STATUS but no VERSION settles on the
//     unrecorded label when the code is blank: the table has no approval state
//     to record.
//   - A row of a table with no VERSION_STATUS column settles on the deleted
//     label when its FOLDER_OI is 2000000001, the Trashcan folder, for the
//     tables designmodel.FolderLinkMarksTrashcan accepts. A row of any other table
//     says nothing from its folder link.
//
// Whether the code column is in the read at all is the open repository's
// answer, which designmodel.storedLifecycleColumns gives to the listing, the
// description and where-used alike, so a repository that stores a lifecycle
// code reports no Trashcan state from the folder link. Anywhere else an absent
// code proves nothing - a versioned row's projection left the code out - and
// settled is false: a full row read then publishes WIP, and a reference
// publishes no label.
func settledRowStatus(table string, row map[string]string) (status int64, label string, settled bool) {
	if text, stored := row["VERSION_STATUS"]; stored && strings.TrimSpace(text) != "" {
		status = parseInt(text)
		return status, VersionStatusLabel(status), true
	}
	definition, held := catalog.Current().Table(strings.ToUpper(table))
	if !held {
		return 0, "", false
	}
	_, statused := definition.Column("VERSION_STATUS")
	_, versioned := definition.Column("VERSION")
	if statused {
		if versioned {
			return 0, "", false
		}
		// A family that versions nothing and stores a lifecycle code has no approval state to
		// record when the row holds none: zero is itself a stored code and none is stored here.
		return 0, UnknownLifecycleLabel, true
	}
	// The table stores no lifecycle code, so the Trashcan folder link answers,
	// for the tables designmodel.FolderLinkMarksTrashcan accepts and only when the
	// read carried no code column.
	if _, codeRead := row["VERSION_STATUS"]; !codeRead && designmodel.FolderLinkMarksTrashcan(table) {
		if folder, stored := row["FOLDER_OI"]; stored && parseInt(folder) == int64(designmodel.TrashcanFolderOI()) {
			return 0, DeletedLifecycleLabel, true
		}
	}
	return 0, "", false
}

func displayVersion(version int64) string {
	if version == 0 {
		return ""
	}
	major := version / 100
	minor := version % 100
	if minor == 0 {
		return fmt.Sprintf("%d", major)
	}
	return fmt.Sprintf("%d.%02d", major, minor)
}

func unresolved(relation string, items []GraphObject) []UnresolvedRef {
	var result []UnresolvedRef
	for _, item := range items {
		if item.OI == 0 {
			result = append(result, UnresolvedRef{Relation: relation, Seq: item.Seq, RefOI: item.RefOI})
		}
	}
	return result
}

func unresolvedObjectRefs(relation string, items []ObjectRef) []UnresolvedRef {
	var result []UnresolvedRef
	for _, item := range items {
		if item.OI != 0 && strings.TrimSpace(item.Name) == "" {
			result = append(result, UnresolvedRef{Relation: relation, RefOI: item.OI})
		}
	}
	return result
}

func lifecycleFindings(graph ApplicationGraph) []string {
	var findings []string
	add := func(kind string, item GraphObject) {
		if item.Status != 2 {
			findings = append(findings, fmt.Sprintf("%s %q OI %d version %s is %s (%d)", kind, item.Name, item.OI, item.DisplayVersion, item.StatusLabel, item.Status))
		}
		if strings.TrimSpace(item.CheckoutUser) != "" {
			findings = append(findings, fmt.Sprintf("%s %q OI %d is checked out by %s", kind, item.Name, item.OI, item.CheckoutUser))
		}
	}
	for _, item := range graph.Documents {
		add("document", item)
	}
	for _, item := range graph.OutputQueues {
		add("output queue", item)
	}
	for _, item := range graph.DataFiles {
		add("data file", item)
	}
	for _, item := range graph.Variables {
		add("variable", item)
	}
	for _, item := range graph.StyleSheets {
		add("style sheet", item)
	}
	for _, item := range graph.PaperTypes {
		add("paper type", item)
	}
	for _, item := range graph.Campaigns {
		add("campaign", item)
	}
	return findings
}

func applicationGraphSummary(graph ApplicationGraph) ApplicationGraphSummary {
	summary := ApplicationGraphSummary{
		Documents:         len(graph.Documents),
		OutputQueues:      len(graph.OutputQueues),
		DataFiles:         len(graph.DataFiles),
		Variables:         len(graph.Variables),
		VariableRefs:      len(graph.VariableRefs),
		Metadata:          len(graph.MetadataRefs),
		MetadataVariables: len(graph.MetadataVariables),
		StyleSheets:       len(graph.StyleSheets),
		PaperTypes:        len(graph.PaperTypes),
		Campaigns:         len(graph.Campaigns),
		InteractiveViews:  len(graph.InteractiveViews),
		AuthorViews:       len(graph.AuthorViews),
		IncludedApps:      len(graph.IncludedApps),
		IncludedByApps:    len(graph.IncludedByApps),
		SearchKeys:        len(graph.SearchKeys),
		BarcodePrefixes:   len(graph.BarcodePrefixes),
		UnresolvedRefs:    len(graph.UnresolvedRefs),
		LifecycleFindings: len(graph.LifecycleFindings),
	}
	summary.DirectDependencies = summary.Documents +
		summary.OutputQueues +
		summary.DataFiles +
		summary.Variables +
		summary.VariableRefs +
		summary.Metadata +
		summary.MetadataVariables +
		summary.StyleSheets +
		summary.PaperTypes +
		summary.Campaigns +
		summary.InteractiveViews +
		summary.AuthorViews +
		summary.IncludedApps +
		summary.SearchKeys +
		summary.BarcodePrefixes
	return summary
}

func documentLifecycleFindings(doc DocumentDescription) []string {
	var findings []string
	if doc.Document.Status != 2 {
		findings = append(findings, fmt.Sprintf("document %q OI %d version %s is %s (%d)", doc.Document.Name, doc.Document.OI, doc.Document.DisplayVersion, doc.Document.StatusLabel, doc.Document.Status))
	}
	if strings.TrimSpace(doc.Document.CheckoutUser) != "" {
		findings = append(findings, fmt.Sprintf("document %q OI %d is checked out by %s", doc.Document.Name, doc.Document.OI, doc.Document.CheckoutUser))
	}
	for _, item := range doc.Pages {
		if item.Status != 2 {
			findings = append(findings, fmt.Sprintf("page %q OI %d version %s is %s (%d)", item.Name, item.OI, item.DisplayVersion, item.StatusLabel, item.Status))
		}
	}
	for _, item := range doc.Sections {
		if item.Status != 2 {
			findings = append(findings, fmt.Sprintf("section %q OI %d version %s is %s (%d)", item.Name, item.OI, item.DisplayVersion, item.StatusLabel, item.Status))
		}
	}
	return findings
}

func applicationDescriptionFindings(value ApplicationDescription) []string {
	var findings []string
	app := value.Application
	if app.Status != 2 {
		findings = append(findings, fmt.Sprintf("application %q OI %d version %s is %s (%d)", app.Name, app.OI, app.DisplayVersion, app.StatusLabel, app.Status))
	}
	if strings.TrimSpace(app.CheckoutUser) != "" {
		findings = append(findings, fmt.Sprintf("application %q OI %d is checked out by %s", app.Name, app.OI, app.CheckoutUser))
	}
	for _, ref := range value.VariableRefs {
		if ref.Status != 0 && ref.Status != 2 {
			findings = append(findings, fmt.Sprintf("variable ref %q OI %d version %s is %s (%d)", ref.Role, ref.OI, ref.DisplayVersion, ref.StatusLabel, ref.Status))
		}
	}
	return findings
}

// approvalGapFindings names every reference an approved read had to resolve to
// a version that is not approved.
//
// It is one sentence per reference and it says what the consequence is,
// because the consequence is the point: an application whose approved design
// references an object with no approved version is inconsistent, so this list
// is what an operator checks before a package is built from it. An empty list
// is the ordinary case, and a latest read produces one by construction.
//
// The findings are sorted, so two reads of one application produce the same
// list in the same order.
func approvalGapFindings(lists map[string][]ObjectRef) []string {
	var findings []string
	for _, name := range sortedListNames(lists) {
		for _, ref := range lists[name] {
			if !ref.ApprovedVersionMissing {
				continue
			}
			findings = append(findings, approvalGapFinding(ref))
		}
	}
	return uniqueStrings(findings)
}

func approvalGapFinding(ref ObjectRef) string {
	name := strings.TrimSpace(ref.Name)
	if name == "" {
		name = "(unnamed)"
	}
	kind := strings.TrimSpace(ref.Role)
	if kind == "" {
		kind = "object"
	}
	newest := strings.TrimSpace(ref.StatusLabel)
	if newest == "" {
		newest = "unapproved"
	}
	return fmt.Sprintf("%s %q OI %d has no approved version; the approved design references it and the newest version is %s (%s), which is what an Exstream package build of this application fails on",
		kind, name, ref.OI, displayVersion(ref.Version), newest)
}

func sortedListNames(lists map[string][]ObjectRef) []string {
	names := make([]string, 0, len(lists))
	for name := range lists {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// objectRefLists is every ObjectRef a result carries, named by where it sits.
//
// It walks the result rather than reading a list of fields, because a
// reference that escapes the walk is an approval gap nobody is told about, and
// references do not only sit in []ObjectRef members: a search key names its
// variable, its page, and its queue one reference at a time, and a barcode
// prefix does the same. Struct, pointer, slice, and array are followed; a map
// is not, because no result puts a reference in one, and anything deeper than
// a result document is not a result document.
func objectRefLists(result any) map[string][]ObjectRef {
	lists := map[string][]ObjectRef{}
	collectObjectRefs(reflect.ValueOf(result), "", lists, 0)
	return lists
}

// objectRefWalkDepth bounds the walk. Eight levels is more than the deepest
// result document has - a content tree reaches its paragraph components in
// five - and a bound is what keeps a future self-referential type from turning
// a reporting pass into a hang.
const objectRefWalkDepth = 8

func collectObjectRefs(value reflect.Value, path string, lists map[string][]ObjectRef, depth int) {
	if depth > objectRefWalkDepth || !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			collectObjectRefs(value.Elem(), path, lists, depth)
		}
	case reflect.Slice, reflect.Array:
		if value.Type().Elem() == reflect.TypeOf(ObjectRef{}) {
			if refs, ok := value.Interface().([]ObjectRef); ok && len(refs) > 0 {
				lists[path] = append(lists[path], refs...)
				return
			}
		}
		for index := 0; index < value.Len(); index++ {
			collectObjectRefs(value.Index(index), path, lists, depth+1)
		}
	case reflect.Struct:
		if value.Type() == reflect.TypeOf(ObjectRef{}) {
			if ref, ok := value.Interface().(ObjectRef); ok && ref.OI != 0 {
				lists[path] = append(lists[path], ref)
			}
			return
		}
		valueType := value.Type()
		for index := 0; index < valueType.NumField(); index++ {
			field := valueType.Field(index)
			if !field.IsExported() {
				continue
			}
			collectObjectRefs(value.Field(index), joinRefPath(path, field.Name), lists, depth+1)
		}
	}
}

func joinRefPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
