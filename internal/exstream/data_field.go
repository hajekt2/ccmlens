package exstream

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// WhereUsedDataField names the data-file layout row a `data_field` query
// resolved to. The field has no OI of its own: an XML field is the tag name
// plus the layout path that places it, a record field is the record and byte
// offset, and both are stored under the data file that owns the row. The
// variable a row maps is the walked object, so `object` names it and this block
// says which field of which file led there.
//
// The member names are the ones `document describe --references` already
// publishes for a data_field entry, so one field has one spelling on both
// commands.
type WhereUsedDataField struct {
	DataFile        string `json:"data_file,omitempty"`
	DataFileOI      int64  `json:"data_file_oi,omitempty"`
	DataFileVersion int64  `json:"data_file_version,omitempty"`
	TagName         string `json:"tag_name,omitempty"`
	LayoutPath      string `json:"layout_path,omitempty"`
	LogicalPath     string `json:"logical_path,omitempty"`
	RecordNum       int64  `json:"record_num,omitempty"`
	Seq             int64  `json:"seq,omitempty"`
	NodeType        string `json:"node_type,omitempty"`
	Usage           string `json:"usage,omitempty"`
	FormatType      string `json:"format_type,omitempty"`
	Offset          string `json:"offset,omitempty"`
	Length          string `json:"length,omitempty"`
}

// AmbiguousDataFieldError reports that one field reference named several layout
// rows, so the answer is not one field. It carries the candidates instead of
// picking one, because a silent choice would answer a different question than
// the caller asked.
type AmbiguousDataFieldError struct {
	DataFile   string
	Field      string
	Matched    int
	Candidates []DataFieldCandidate
}

// DataFieldCandidate is one layout row a field reference matched.
type DataFieldCandidate struct {
	Seq         int64  `json:"seq"`
	RecordNum   int64  `json:"record_num,omitempty"`
	Offset      string `json:"offset,omitempty"`
	TagName     string `json:"tag_name,omitempty"`
	LayoutPath  string `json:"layout_path,omitempty"`
	LogicalPath string `json:"logical_path,omitempty"`
	Variable    string `json:"variable,omitempty"`
	VariableOI  string `json:"variable_oi,omitempty"`
}

func (e AmbiguousDataFieldError) Error() string {
	parts := make([]string, 0, len(e.Candidates))
	for _, candidate := range e.Candidates {
		parts = append(parts, candidate.describe())
	}
	tail := ""
	if e.Matched > len(e.Candidates) {
		tail = fmt.Sprintf(" and %d more", e.Matched-len(e.Candidates))
	}
	return fmt.Sprintf("data file %q: field %q names %d layout rows, so it is not one field; qualify it with a layout path (\"<layout path>/<tag>\") or the variable name, or list them with `datafile describe --field`: %s%s",
		e.DataFile, e.Field, e.Matched, strings.Join(parts, "; "), tail)
}

// IsAmbiguousDataField reports whether an error means the field reference named
// several layout rows rather than one.
func IsAmbiguousDataField(err error) bool {
	var target AmbiguousDataFieldError
	return errors.As(err, &target)
}

func (c DataFieldCandidate) describe() string {
	parts := []string{}
	if c.TagName != "" {
		parts = append(parts, fmt.Sprintf("tag %q", c.TagName))
		if path := firstNonEmpty(c.LayoutPath, c.LogicalPath); path != "" {
			parts = append(parts, fmt.Sprintf("at %q", path))
		}
		if c.RecordNum != 0 {
			parts = append(parts, fmt.Sprintf("record %d", c.RecordNum))
		}
	} else {
		parts = append(parts, fmt.Sprintf("record %d offset %s", c.RecordNum, c.Offset))
	}
	if c.Variable != "" {
		parts = append(parts, fmt.Sprintf("maps variable %q", c.Variable))
	} else {
		parts = append(parts, "maps no variable")
	}
	return strings.Join(parts, " ")
}

// dataFieldCandidateOf names one layout row for an ambiguity report.
//
// A row's Name is the variable it maps only when the row maps one: a structure
// row stores a tag and no variable, and its Name is therefore the tag. Reporting
// that as a mapped variable would invent a mapping the repository does not
// store, which is worse than naming no variable at all.
func dataFieldCandidateOf(item DataFileLayoutItem) DataFieldCandidate {
	return DataFieldCandidate{
		Seq: item.Seq, RecordNum: item.RecordNum, Offset: item.Begin, TagName: item.TagName,
		LayoutPath: item.LayoutPath, LogicalPath: item.LogicalPath,
		Variable: dataFieldRowVariable(item), VariableOI: item.VariableOI,
	}
}

// dataFieldRowVariable is the variable a layout row maps, and empty when it maps
// none. A row without a stored variable OI is a structure row.
func dataFieldRowVariable(item DataFileLayoutItem) string {
	if strings.TrimSpace(item.VariableOI) == "" {
		return ""
	}
	return firstNonEmpty(item.VariableName, item.Name)
}

// maxDataFieldCandidates bounds the candidates one refusal lists. The list is
// evidence for the caller's next attempt, not a page of the layout, so it stops
// at a readable number and says how many it left out.
var maxDataFieldCandidates = 10

// DataFieldWhereUsed resolves one data-file field to the layout row it names
// and walks the variable that row maps, so a source-system change ("the feed
// drops field X") is answered from the field itself rather than from the
// variable name the field happens to be stored under.
//
// The walk is the one `object where-used --kind variable` performs, from the same
// start, so the two answers agree and the data_field block beside it says which
// file and layout path led there.
func (s Store) DataFieldWhereUsed(ctx context.Context, dataFile, field, mode string) (WhereUsed, error) {
	s = s.WithMode(mode)
	resolved, err := s.resolveDataField(ctx, dataFile, field, mode)
	if err != nil {
		return WhereUsed{}, err
	}
	result := WhereUsed{
		Kind:      "data_field",
		Table:     resolved.table,
		Mode:      mode,
		DataField: dataFieldOf(resolved),
	}
	variableOI := parseInt(resolved.item.VariableOI)
	if variableOI == 0 {
		return result, notFoundf("data file %q: field %q resolved to %s, which maps no variable, so no impact can be walked",
			resolved.file.Name, field, dataFieldCandidateOf(resolved.item).describe())
	}
	object, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "variable", variableOI)
	if err != nil {
		return result, err
	}
	result.Object = object
	if object.Version == 0 {
		return result, notFoundf("data file %q: field %q maps variable OI %d, which has no version in mode %q",
			resolved.file.Name, field, variableOI, mode)
	}
	reached := newWhereUsedReached()
	if err := s.whereUsedWalk(ctx, "variable", object, mode, &result, reached); err != nil {
		return result, err
	}
	sortWhereUsed(&result, reached)
	return result, nil
}

// DataFileDescriptionField describes one data file and lists only the layout
// rows one field reference names. It is `datafile describe` with `--field`: the
// page, the item count and the truncation then speak about the matching rows,
// so a user can see every row a tag names instead of paging a whole layout.
func (s Store) DataFileDescriptionField(ctx context.Context, name, mode, field string, offset, limit int) (ObjectDescription, error) {
	s = s.WithMode(mode)
	return s.objectDescriptionPage(ctx, name, mode, "data_file", dataFileLayoutPage{Offset: offset, Limit: limit, Field: field})
}

// resolvedDataField is one field reference resolved to the layout rows it
// names, with the data file that owns them.
type resolvedDataField struct {
	file  ObjectRef
	table string
	items []DataFileLayoutItem
	// item is the one row the reference named, set only when exactly one row
	// matched; DataFieldWhereUsed walks that row's variable.
	item DataFileLayoutItem
}

func dataFieldOf(resolved resolvedDataField) *WhereUsedDataField {
	item := resolved.item
	return &WhereUsedDataField{
		DataFile:        resolved.file.Name,
		DataFileOI:      resolved.file.OI,
		DataFileVersion: resolved.file.Version,
		TagName:         item.TagName,
		LayoutPath:      item.LayoutPath,
		LogicalPath:     item.LogicalPath,
		RecordNum:       item.RecordNum,
		Seq:             item.Seq,
		NodeType:        item.NodeType,
		Usage:           item.Usage,
		FormatType:      item.FormatType,
		Offset:          item.Begin,
		Length:          item.Length,
	}
}

// resolveDataField selects the data file, reads its selected-version layout and
// matches the field reference against it. A reference that names no row is not
// found; one that names several is ambiguous and carries the candidates.
func (s Store) resolveDataField(ctx context.Context, dataFile, field, mode string) (resolvedDataField, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return resolvedDataField{}, fmt.Errorf("a data field reference is required")
	}
	if s.readModel == nil {
		return resolvedDataField{}, fmt.Errorf("datafiles require the shared read model")
	}
	columns, err := s.dataFileDescriptionColumns(ctx, dataFile, mode)
	if err != nil {
		return resolvedDataField{}, err
	}
	file := ObjectRef{
		Role: "data_file", DXFElement: objectRefDXFElement("data_file"), DXFReference: objectRefDXFReference("data_file"),
		OI: parseInt(columns["OI"]), Version: parseInt(columns["VERSION"]), DisplayVersion: displayVersion(parseInt(columns["VERSION"])),
		Name: columns["NAME"], Status: parseInt(columns["VERSION_STATUS"]), StatusLabel: VersionStatusLabel(parseInt(columns["VERSION_STATUS"])),
	}
	xml := strings.TrimSpace(columns["FILEFORMAT"]) == "10"
	kind := dataFileEnumLabel("FILEFORMAT", columns["FILEFORMAT"])
	if xml {
		kind = "xml"
	}
	table := "DATAAREA"
	if xml {
		table = "XMLLAYOUT"
	}
	layout, err := s.dataFileWholeLayout(ctx, file.OI, file.Version, kind, xml, table)
	if err != nil {
		return resolvedDataField{}, err
	}
	query := parseDataFieldQuery(field)
	items := matchDataFieldRows(layout.Items, query)
	resolved := resolvedDataField{file: file, table: table, items: items}
	switch len(items) {
	case 0:
		return resolved, notFoundf("data file %q: no layout row matches field %q at mode %q", file.Name, field, mode)
	case 1:
		resolved.item = items[0]
		return resolved, nil
	}
	ambiguous := AmbiguousDataFieldError{DataFile: file.Name, Field: field}
	for _, item := range items {
		if len(ambiguous.Candidates) == maxDataFieldCandidates {
			break
		}
		ambiguous.Candidates = append(ambiguous.Candidates, dataFieldCandidateOf(item))
	}
	ambiguous.Matched = len(items)
	return resolved, ambiguous
}

// dataFieldLayoutChunk bounds one read of a whole layout. The layout is read in
// chunks so one read's rows stay proportional to the chunk rather than to a
// file with thousands of record fields.
const dataFieldLayoutChunk = 500

// dataFileWholeLayout reads every layout row of one data-file version, in the
// order and shape `datafile describe` publishes.
func (s Store) dataFileWholeLayout(ctx context.Context, oi, version int64, kind string, xml bool, table string) (DataFileLayout, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil {
		return DataFileLayout{}, err
	}
	records, err := s.dataFileRecords(ctx, oi, version)
	if err != nil {
		return DataFileLayout{}, err
	}
	layout := DataFileLayout{Kind: kind, Records: records}
	if !exists {
		return layout, nil
	}
	indicators := recordIndicatorMap(records)
	for offset := 0; ; {
		page, err := s.readDataFileLayout(ctx, oi, version, kind, xml, indicators, dataFileLayoutPage{Offset: offset, Limit: dataFieldLayoutChunk})
		if err != nil {
			return layout, err
		}
		layout.ItemCount = page.ItemCount
		layout.Items = append(layout.Items, page.Items...)
		if len(page.Items) == 0 || offset+len(page.Items) >= page.ItemCount {
			break
		}
		offset += len(page.Items)
	}
	return layout, nil
}

// dataFieldQuery is one parsed field reference. A caller may name a record
// field as "<record>:<offset>", an XML field as "<layout path>/<tag>", a bare
// tag name, or the variable the row maps.
type dataFieldQuery struct {
	raw       string
	record    int64
	offset    int64
	hasRecord bool
	path      string
	name      string
	hasPath   bool
}

func parseDataFieldQuery(raw string) dataFieldQuery {
	query := dataFieldQuery{raw: strings.TrimSpace(raw), name: strings.TrimSpace(raw)}
	if record, offset, held := strings.Cut(query.raw, ":"); held {
		// Zero is a real byte offset, so the form is chosen by whether both
		// parts parse as numbers and never by a non-zero value. A record number
		// starts at one; an offset starts at zero.
		recordNum, recordOK := parseDataFieldNumber(record)
		offsetNum, offsetOK := parseDataFieldNumber(offset)
		if recordOK && offsetOK && recordNum > 0 {
			query.record, query.offset, query.hasRecord = recordNum, offsetNum, true
		}
	}
	if index := strings.LastIndex(query.raw, "/"); index >= 0 {
		query.path, query.name, query.hasPath = strings.TrimSpace(query.raw[:index]), strings.TrimSpace(query.raw[index+1:]), true
	}
	return query
}

// parseDataFieldNumber reads one decimal number and reports whether the whole
// text was one, so a stored zero is a value and not a missing one.
func parseDataFieldNumber(text string) (int64, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// matchDataFieldRows returns the layout rows one reference names, at the first
// stage that names any: a record and offset, a tag under a layout path, a tag,
// or the variable a row maps. The stages are ordered so a name that is both a
// tag and a variable name resolves to the tag, which is the field's own name.
func matchDataFieldRows(items []DataFileLayoutItem, query dataFieldQuery) []DataFileLayoutItem {
	if query.hasRecord {
		matched := make([]DataFileLayoutItem, 0, 1)
		for _, item := range items {
			offset, held := parseDataFieldNumber(item.Begin)
			if held && item.RecordNum == query.record && offset == query.offset {
				matched = append(matched, item)
			}
		}
		return matched
	}
	if query.name == "" {
		return nil
	}
	if query.hasPath {
		return dataFieldRowsMatching(items, func(item DataFileLayoutItem) bool {
			return dataFieldRowTag(item) == query.name && dataFieldRowPath(item) == query.path
		})
	}
	for _, match := range []func(DataFileLayoutItem) bool{
		func(item DataFileLayoutItem) bool { return item.TagName == query.name },
		func(item DataFileLayoutItem) bool { return dataFieldRowVariable(item) == query.name },
		func(item DataFileLayoutItem) bool { return strings.EqualFold(item.TagName, query.name) },
		func(item DataFileLayoutItem) bool { return strings.EqualFold(dataFieldRowVariable(item), query.name) },
	} {
		if matched := dataFieldRowsMatching(items, match); len(matched) != 0 {
			return matched
		}
	}
	return nil
}

// dataFieldRowsMatching keeps the rows a predicate accepts, in layout order.
func dataFieldRowsMatching(items []DataFileLayoutItem, match func(DataFileLayoutItem) bool) []DataFileLayoutItem {
	var matched []DataFileLayoutItem
	for _, item := range items {
		if match(item) {
			matched = append(matched, item)
		}
	}
	return matched
}

// dataFieldRowTag is the tag a row's field is named by. A row with no variable
// is a structure tag, and its name is already the tag.
func dataFieldRowTag(item DataFileLayoutItem) string {
	return firstNonEmpty(item.TagName, item.Name)
}

// dataFieldRowPath is the layout path that places the tag, which is the
// stored level text when the row carries one and the logical path otherwise.
func dataFieldRowPath(item DataFileLayoutItem) string {
	return firstNonEmpty(item.LayoutPath, item.LogicalPath)
}
