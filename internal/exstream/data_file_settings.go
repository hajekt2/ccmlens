package exstream

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// DataFileVersion names the stored data-file row a design state reaches.
//
// A data file's mapping belongs to a version, not just an OI. Keeping both
// here prevents a latest-version lookup from silently describing a different
// row than the identity the application snapshot published.
type DataFileVersion struct {
	OI      int64
	Version int64
}

// DataFileSettings is the subset of one EX_DATAFILE row and its mapping tables
// that the shared design-state contract carries. The repository has many more
// data-file columns, but the package does not, so those belong to the
// repository-specific data-file description rather than this cross-source
// projection.
type DataFileSettings struct {
	FileType    string
	Format      string
	Datasource  string
	SourcePath  string
	DatamapPath string
	RootPath    string
	Encoding    string
	Delimiter   string
	Mappings    []DataFileMapping

	// Unavailable is deliberately attached to the row result. A missing column
	// is not the same fact as a row that stores no value, and the CLI must state
	// the affected contract member on this object rather than broadening a
	// document-level declaration.
	Unavailable []DataFileFieldUnavailable
}

type DataFileMapping struct {
	Path string
	// Attribute is the XML attribute the variable reads, and empty for a mapping
	// that reads the text of its element.
	Attribute    string
	VariableOI   int64
	VariableName string
	Layout       *int64
	Begin        *int64
	Length       *int64
}

type DataFileFieldUnavailable struct {
	Path   string
	Reason string
	// Partial is set when the member is reported and only some of its values are
	// missing.
	Partial bool
}

// DataFileSettingsByVersion reads the data-file rows reached by an application
// in batches of Store.batchSize() owner OIs.
//
// A data file has facts in several tables, so each table gets its own bounded
// read, but none of those reads becomes a per-object query.
//
// EX_DATAFILE is the identity row. EX_DATAFILE_AUX supplies the two paths the
// package records beside it, DATAAREA supplies record-file mappings, and
// XMLAREA/XMLLAYOUT supply XML and JSON mappings. Every select list is built
// from the live table description, because older repositories omit columns
// that newer ones have. A missing optional column therefore removes only its
// answer and lets the object declare that one contract path, instead of making
// the entire application state fail.
//
// The query order is explicit and the final XML mapping order is by path and
// variable OI. That is not an arbitrary normalization: internal/pub's package projection
// sorts its XML mappings by path before emitting the shared document, and the
// repository must use the same deterministic order for the two sources to be
// comparable.
func (s Store) DataFileSettingsByVersion(ctx context.Context,
	files []DataFileVersion) (map[DataFileVersion]DataFileSettings, error) {
	settings := map[DataFileVersion]DataFileSettings{}
	wanted := map[DataFileVersion]bool{}
	seenOI := map[int64]bool{}
	var pending []int64
	for _, file := range files {
		if file.OI == 0 || wanted[file] {
			continue
		}
		wanted[file] = true
		if !seenOI[file.OI] {
			seenOI[file.OI] = true
			pending = append(pending, file.OI)
		}
	}
	if len(pending) == 0 {
		return settings, nil
	}

	exists, err := s.tableExists(ctx, "EX_DATAFILE")
	if err != nil || !exists {
		return settings, err
	}
	columnSet, err := s.tableColumnSet(ctx, "EX_DATAFILE")
	if err != nil {
		return settings, err
	}
	if !columnSet["OI"] || !columnSet["VERSION"] {
		return settings, nil
	}

	baseColumns := []string{"FILESPEC", "FILETYPE", "FILEFORMAT", "DELIMITER", "XML_ENCODING"}
	selects := columnsPresent(columnSet, baseColumns)
	rows, err := s.dataFileOwnerRows(ctx, "EX_DATAFILE", "OI", "VERSION",
		selects, []string{"OI", "VERSION"}, pending)
	if err != nil {
		return settings, err
	}
	for _, row := range rows {
		key := DataFileVersion{OI: parseInt(row["OI"]), Version: parseInt(row["VERSION"])}
		if !wanted[key] {
			continue
		}
		settings[key] = dataFileSettingsFromRow(row, columnSet)
	}
	if len(settings) == 0 {
		return settings, nil
	}

	if err := s.dataFileSettingsAux(ctx, pending, wanted, settings); err != nil {
		return settings, err
	}

	dataAreaRows, dataAreaColumns, err := s.dataFileMappingRows(ctx, "DATAAREA",
		[]string{"RECORD_NUM", "SEQ_NUM", "VARIABLE_OI", "OFFSETCOLUMN", "LENGTH"},
		[]string{"OWNER_OI", "OWNER_VERSION", "RECORD_NUM", "SEQ_NUM"}, pending)
	if err != nil {
		return settings, err
	}
	s.applyRecordDataFileMappings(settings, wanted, dataAreaRows, dataAreaColumns)

	xmlAreaRows, xmlAreaColumns, err := s.dataFileMappingRows(ctx, "XMLAREA",
		[]string{"RECORD_NUM", "SEQ_NUM", "VARIABLE_OI", "LOGICALPATH", "WORDINDEX"},
		[]string{"OWNER_OI", "OWNER_VERSION", "RECORD_NUM", "SEQ_NUM"}, pending)
	if err != nil {
		return settings, err
	}
	xmlLayoutRows, _, err := s.dataFileMappingRows(ctx, "XMLLAYOUT",
		[]string{"SEQ_NUM", "TAGNAME", "TAGNAME255", "LEVELTEXT"},
		[]string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"}, pending)
	if err != nil {
		return settings, err
	}
	attributes, err := s.dataFileAttributeNames(ctx, xmlAreaRows, pending)
	if err != nil {
		return settings, err
	}
	s.applyXMLDataFileMappings(settings, wanted, xmlAreaRows, xmlLayoutRows, attributes,
		xmlAreaColumns)
	if err := s.dataFileMappingVariableNames(ctx, settings); err != nil {
		return settings, err
	}

	return settings, nil
}

func dataFileSettingsFromRow(row map[string]string, columns map[string]bool) DataFileSettings {
	settings := DataFileSettings{
		FileType:   dataFileDesignStateLabel("FILETYPE", row["FILETYPE"]),
		Format:     dataFileDesignStateLabel("FILEFORMAT", row["FILEFORMAT"]),
		Datasource: strings.TrimSpace(row["FILESPEC"]),
		Encoding:   strings.TrimSpace(row["XML_ENCODING"]),
	}
	if settings.Format == "Delimited" {
		settings.Delimiter = row["DELIMITER"]
	}
	for column, path := range map[string]string{
		"FILETYPE":     "data_file.file_type",
		"FILEFORMAT":   "data_file.format",
		"FILESPEC":     "data_file.datasource",
		"XML_ENCODING": "data_file.encoding",
	} {
		if !columns[column] {
			settings.Unavailable = append(settings.Unavailable, DataFileFieldUnavailable{
				Path: path, Reason: "EX_DATAFILE has no " + column + " column in this repository schema",
			})
		}
	}
	if settings.Format == "Delimited" && !columns["DELIMITER"] {
		settings.Unavailable = append(settings.Unavailable, DataFileFieldUnavailable{
			Path: "data_file.delimiter", Reason: "EX_DATAFILE has no DELIMITER column in this repository schema",
		})
	}
	return settings
}

func (s Store) dataFileSettingsAux(ctx context.Context, pending []int64,
	wanted map[DataFileVersion]bool, settings map[DataFileVersion]DataFileSettings) error {
	exists, err := s.tableExists(ctx, "EX_DATAFILE_AUX")
	if err != nil {
		return err
	}
	if !exists {
		for key, value := range settings {
			value.Unavailable = append(value.Unavailable,
				DataFileFieldUnavailable{Path: "data_file.source_path", Reason: "EX_DATAFILE_AUX is not present, so no source-path column was available"},
				DataFileFieldUnavailable{Path: "data_file.datamap_path", Reason: "EX_DATAFILE_AUX is not present, so no datamap-path column was available"})
			settings[key] = value
		}
		return nil
	}
	columns, err := s.tableColumnSet(ctx, "EX_DATAFILE_AUX")
	if err != nil {
		return err
	}
	if !columns["OWNER_OI"] || !columns["OWNER_VERSION"] {
		for key, value := range settings {
			value.Unavailable = append(value.Unavailable,
				DataFileFieldUnavailable{Path: "data_file.source_path", Reason: "EX_DATAFILE_AUX has no owner columns for the data-file version"},
				DataFileFieldUnavailable{Path: "data_file.datamap_path", Reason: "EX_DATAFILE_AUX has no owner columns for the data-file version"})
			settings[key] = value
		}
		return nil
	}
	selects := columnsPresent(columns, []string{"LOCALFILE", "SAMPLEFILE", "SEQ_NUM"})
	order := []string{"OWNER_OI", "OWNER_VERSION"}
	if columns["SEQ_NUM"] {
		order = append(order, "SEQ_NUM")
	}
	rows, err := s.dataFileOwnerRows(ctx, "EX_DATAFILE_AUX", "OWNER_OI", "OWNER_VERSION",
		selects, order, pending)
	if err != nil {
		return err
	}
	seen := map[DataFileVersion]bool{}
	for _, row := range rows {
		key := DataFileVersion{OI: parseInt(row["OWNER_OI"]), Version: parseInt(row["OWNER_VERSION"])}
		if !wanted[key] || seen[key] {
			continue
		}
		seen[key] = true
		value := settings[key]
		if columns["LOCALFILE"] {
			value.SourcePath = strings.TrimSpace(row["LOCALFILE"])
			if value.SourcePath == "" {
				// Repositories can use FILESPEC as both the datasource and the source path when
				// no local override is stored. This is the same fallback the existing data-file
				// reader uses.
				value.SourcePath = value.Datasource
			}
		} else {
			value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
				Path: "data_file.source_path", Reason: "EX_DATAFILE_AUX has no LOCALFILE column in this repository schema",
			})
		}
		if columns["SAMPLEFILE"] {
			value.DatamapPath = strings.TrimSpace(row["SAMPLEFILE"])
		} else {
			value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
				Path: "data_file.datamap_path", Reason: "EX_DATAFILE_AUX has no SAMPLEFILE column in this repository schema",
			})
		}
		settings[key] = value
	}
	for key, value := range settings {
		if !seen[key] {
			// A missing AUX row is different from an empty path, but the table
			// and columns were available. The base row still supplies the
			// datasource, while these two paths remain unread.
			value.Unavailable = append(value.Unavailable,
				DataFileFieldUnavailable{Path: "data_file.source_path", Reason: "no EX_DATAFILE_AUX row was returned for this data-file version"},
				DataFileFieldUnavailable{Path: "data_file.datamap_path", Reason: "no EX_DATAFILE_AUX row was returned for this data-file version"})
			settings[key] = value
		}
	}
	return nil
}

func (s Store) dataFileMappingRows(ctx context.Context, table string, columns, order []string,
	pending []int64) ([]map[string]string, map[string]bool, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, nil, err
	}
	columnSet, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return nil, nil, err
	}
	if !columnSet["OWNER_OI"] || !columnSet["OWNER_VERSION"] {
		return nil, columnSet, nil
	}
	for _, column := range order[2:] {
		if !columnSet[column] {
			return nil, columnSet, nil
		}
	}
	selects := columnsPresent(columnSet, columns)
	rows, err := s.dataFileOwnerRows(ctx, table, "OWNER_OI", "OWNER_VERSION",
		selects, order, pending)
	return rows, columnSet, err
}

func (s Store) dataFileOwnerRows(ctx context.Context, table, ownerOI, ownerVersion string,
	columns, order []string, pending []int64) ([]map[string]string, error) {
	fields := append([]string{ownerOI, ownerVersion}, columns...)
	var terms []rowstore.OrderTerm
	for _, field := range order {
		parts := strings.Fields(field)
		terms = append(terms, rowstore.OrderTerm{Column: parts[0], Descending: len(parts) > 1 && parts[1] == "desc"})
	}
	var result []map[string]string
	for start := 0; start < len(pending); start += s.batchSize() {
		rows, err := s.dataFileRows(ctx, table, rowstore.DataFileRead{Fields: fields, OwnerColumn: ownerOI, Owners: pending[start:min(start+s.batchSize(), len(pending))], Order: terms, Raw: true})
		if err != nil {
			return result, err
		}
		for _, facts := range rows {
			row := map[string]string{}
			for _, field := range fields {
				row[field] = facts.Text(field)
			}
			result = append(result, row)
		}
	}
	return result, nil
}

func columnsPresent(columnSet map[string]bool, columns []string) []string {
	result := make([]string, 0, len(columns))
	for _, column := range columns {
		if columnSet[column] {
			result = append(result, column)
		}
	}
	return result
}

func (s Store) applyRecordDataFileMappings(settings map[DataFileVersion]DataFileSettings,
	wanted map[DataFileVersion]bool, areaRows []map[string]string, areaColumns map[string]bool) {
	if areaRows == nil {
		for key, value := range settings {
			if dataFileIsRecord(value.Format) {
				value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
					Path: "data_file.mappings", Reason: "DATAAREA or its owner columns are not available in this repository schema",
				})
				settings[key] = value
			}
		}
		return
	}

	byKey := map[DataFileVersion][]map[string]string{}
	columnar := map[DataFileVersion]bool{}
	for _, row := range areaRows {
		key := DataFileVersion{OI: parseInt(row["OWNER_OI"]), Version: parseInt(row["OWNER_VERSION"])}
		if !wanted[key] || parseInt(row["VARIABLE_OI"]) == 0 {
			continue
		}
		if strings.TrimSpace(row["LENGTH"]) != "" && parseInt(row["LENGTH"]) != 0 {
			columnar[key] = true
		}
		byKey[key] = append(byKey[key], row)
	}
	for key, rows := range byKey {
		value := settings[key]
		isColumnar := value.Format == "Columnar" || columnar[key]
		if isColumnar && (!areaColumns["OFFSETCOLUMN"] || !areaColumns["LENGTH"]) {
			if !areaColumns["OFFSETCOLUMN"] {
				value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
					Path: "data_file.mappings[].begin", Reason: "DATAAREA has no OFFSETCOLUMN column for this columnar data file",
				})
			}
			if !areaColumns["LENGTH"] {
				value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
					Path: "data_file.mappings[].length", Reason: "DATAAREA has no LENGTH column for this columnar data file",
				})
			}
		}
		for ordinal, row := range rows {
			record := parseInt(row["RECORD_NUM"])
			path := strconv.Itoa(ordinal + 1)
			mapping := DataFileMapping{Path: path, VariableOI: parseInt(row["VARIABLE_OI"])}
			if record != 0 {
				mapping.Layout = int64Ptr(record)
			}
			if isColumnar {
				if begin, ok := dataFileCount(row["OFFSETCOLUMN"], areaColumns["OFFSETCOLUMN"]); ok {
					mapping.Begin = &begin
				}
				if length, ok := dataFileCount(row["LENGTH"], areaColumns["LENGTH"]); ok {
					mapping.Length = &length
				}
			}
			value.Mappings = append(value.Mappings, mapping)
		}
		settings[key] = value
	}
}

// dataFileElement addresses one element of an XML layout.
type dataFileElement struct {
	file DataFileVersion
	tag  int64
}

// dataFileAttributeNames lists the attributes of each element in stored order.
// It reads nothing when no mapping reads an attribute.
func (s Store) dataFileAttributeNames(ctx context.Context, areaRows []map[string]string,
	pending []int64) (map[dataFileElement][]string, error) {
	names := map[dataFileElement][]string{}
	if !slices.ContainsFunc(areaRows, func(row map[string]string) bool {
		part, ok := dataFileCount(row["WORDINDEX"], true)
		return ok && part >= 0
	}) {
		return names, nil
	}
	rows, _, err := s.dataFileMappingRows(ctx, "XMLATTRIB", []string{"TAG_NUM", "SEQ_NUM", "ATTNAME"},
		[]string{"OWNER_OI", "OWNER_VERSION", "TAG_NUM", "SEQ_NUM"}, pending)
	if err != nil {
		return names, err
	}
	for _, row := range rows {
		key := dataFileElement{DataFileVersion{OI: parseInt(row["OWNER_OI"]), Version: parseInt(row["OWNER_VERSION"])}, parseInt(row["TAG_NUM"])}
		names[key] = append(names[key], strings.TrimSpace(row["ATTNAME"]))
	}
	return names, nil
}

func (s Store) applyXMLDataFileMappings(settings map[DataFileVersion]DataFileSettings,
	wanted map[DataFileVersion]bool, areaRows, layoutRows []map[string]string,
	attributes map[dataFileElement][]string, areaColumns map[string]bool) {
	if areaRows == nil {
		for key, value := range settings {
			if dataFileIsXML(value.Format) {
				value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
					Path: "data_file.mappings", Reason: "XMLAREA or its owner columns are not available in this repository schema",
				})
				settings[key] = value
			}
		}
		return
	}

	nodes := map[DataFileVersion]map[int64]string{}
	for _, row := range layoutRows {
		key := DataFileVersion{OI: parseInt(row["OWNER_OI"]), Version: parseInt(row["OWNER_VERSION"])}
		if !wanted[key] {
			continue
		}
		if nodes[key] == nil {
			nodes[key] = map[int64]string{}
		}
		name := firstNonEmpty(strings.TrimSpace(row["TAGNAME255"]), strings.TrimSpace(row["TAGNAME"]))
		if name != "" {
			nodes[key][parseInt(row["SEQ_NUM"])] = joinDataFilePath(row["LEVELTEXT"], name)
		}
	}
	byKey := map[DataFileVersion][]DataFileMapping{}
	unnamed := map[DataFileVersion]*designstate.MappingAttributes{}
	for _, row := range areaRows {
		key := DataFileVersion{OI: parseInt(row["OWNER_OI"]), Version: parseInt(row["OWNER_VERSION"])}
		if !wanted[key] || parseInt(row["VARIABLE_OI"]) == 0 {
			continue
		}
		path := nodes[key][parseInt(row["RECORD_NUM"])]
		if path == "" && areaColumns["LOGICALPATH"] {
			path = strings.TrimSpace(row["LOGICALPATH"])
		}
		if path == "" {
			continue
		}
		mapping := DataFileMapping{Path: path, VariableOI: parseInt(row["VARIABLE_OI"])}
		if part, ok := dataFileCount(row["WORDINDEX"], areaColumns["WORDINDEX"]); ok {
			if unnamed[key] == nil {
				unnamed[key] = &designstate.MappingAttributes{}
			}
			mapping.Attribute = unnamed[key].Name(path, part, attributes[dataFileElement{key, parseInt(row["RECORD_NUM"])}])
		}
		byKey[key] = append(byKey[key], mapping)
	}
	for key, mappings := range byKey {
		sort.SliceStable(mappings, func(i, j int) bool {
			if mappings[i].Path != mappings[j].Path {
				return mappings[i].Path < mappings[j].Path
			}
			return mappings[i].VariableOI < mappings[j].VariableOI
		})
		value := settings[key]
		if root := nodes[key][2]; root != "" {
			value.RootPath = root
		}
		value.Mappings = append(value.Mappings, mappings...)
		if !areaColumns["WORDINDEX"] {
			value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
				Path:   designstate.PathDataFileMappingAttribute,
				Reason: "XMLAREA has no WORDINDEX column in this repository schema",
			})
		} else if named := unnamed[key]; named != nil && named.Unnamed() != "" {
			value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
				Path: designstate.PathDataFileMappingAttribute, Reason: named.Unnamed(), Partial: true,
			})
		}
		settings[key] = value
	}
	for key, value := range settings {
		if dataFileIsXML(value.Format) && len(areaRows) > 0 && len(value.Mappings) == 0 {
			value.Unavailable = append(value.Unavailable, DataFileFieldUnavailable{
				Path: "data_file.mappings[].path", Reason: "XMLAREA rows named no XMLLAYOUT or LOGICALPATH path for a mapped variable",
			})
			settings[key] = value
		}
	}
}

// dataFileMappingVariableNames resolves the variable names behind mapping OIs
// in one bounded E_VARIABLE read. Data-file variables are not necessarily in
// the application's normal inventory, so relying on the projection's name
// index would turn a real mapping into an unnamed reference.
func (s Store) dataFileMappingVariableNames(ctx context.Context,
	settings map[DataFileVersion]DataFileSettings) error {
	var ois []int64
	seen := map[int64]bool{}
	for _, value := range settings {
		for _, mapping := range value.Mappings {
			if mapping.VariableOI != 0 && !seen[mapping.VariableOI] {
				seen[mapping.VariableOI] = true
				ois = append(ois, mapping.VariableOI)
			}
		}
	}
	if len(ois) == 0 {
		return nil
	}
	exists, err := s.tableExists(ctx, "E_VARIABLE")
	if err != nil || !exists {
		return err
	}
	columns, err := s.tableColumnSet(ctx, "E_VARIABLE")
	if err != nil {
		return err
	}
	if !columns["OI"] || !columns["VERSION"] || !columns["NAME"] {
		return nil
	}
	names := map[int64]string{}
	for start := 0; start < len(ois); start += s.batchSize() {
		rows, err := s.dataFileOwnerRows(ctx, "E_VARIABLE", "OI", "VERSION", []string{"NAME"}, []string{"OI", "VERSION desc"}, ois[start:min(start+s.batchSize(), len(ois))])
		if err != nil {
			return err
		}
		for _, row := range rows {
			oi := parseInt(row["OI"])
			if _, already := names[oi]; !already {
				names[oi] = strings.TrimSpace(row["NAME"])
			}
		}
	}
	for key, value := range settings {
		for index := range value.Mappings {
			value.Mappings[index].VariableName = names[value.Mappings[index].VariableOI]
		}
		settings[key] = value
	}
	return nil
}

func dataFileCount(value string, columnPresent bool) (int64, bool) {
	if !columnPresent || strings.TrimSpace(value) == "" {
		return 0, false
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed, err == nil
}

func int64Ptr(value int64) *int64 { return &value }

func dataFileIsRecord(format string) bool {
	return format == "Columnar" || format == "Delimited"
}

func dataFileIsXML(format string) bool {
	switch format {
	case "Old XML", "XML", "JSON", "JSON Web Service (SOAP)", "JSON Web Service (RESTful)":
		return true
	default:
		return false
	}
}

func joinDataFilePath(parent, name string) string {
	parts := append(strings.Fields(parent), strings.TrimSpace(name))
	return strings.Join(parts, "/")
}

// dataFileDesignStateLabel is the package CLI's InputFile label table copied
// into the repository reader's source vocabulary. It intentionally returns no
// ordinal. The repository and package compact these values independently, so
// the stored number is evidence about neither shared label.
func dataFileDesignStateLabel(column, value string) string {
	labels := map[string]map[string]string{
		"FILETYPE": {
			"0": "Customer Driver", "1": "Initialization", "2": "Reference", "3": "Report",
			"4": "Sort Index", "5": "Post-Sort Initialization", "7": "Exstream Viewer",
			"8": "Post-Sort Report", "9": "Auxiliary Layout",
		},
		"FILEFORMAT": {
			"0": "Columnar", "1": "Delimited", "2": "Print Stream", "3": "Old XML",
			"4": "Metacode", "5": "AFP", "6": "ODBC", "7": "PDFForm", "8": "Interactive",
			"9": "Old Web Service (SOAP)", "10": "XML", "11": "Web Service (SOAP)",
			"12": "Web Service (RESTful)", "13": "Schema Model", "14": "JSON",
			"15": "JSON Web Service (SOAP)", "16": "JSON Web Service (RESTful)",
			"17": "Communications Designer",
		},
	}
	return labels[column][strings.TrimSpace(value)]
}
