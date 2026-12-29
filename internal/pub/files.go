package pub

import (
	"sort"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// File objects report their datasource, paths, format, encoding, delimiter and
// per-field datamap. Every one of those is read from the object record the catalog
// row points at; see inputfile.go for the record and datamap.go for the node list.
//
// A value the record does not carry is absent rather than inferred. That includes
// the two enums: a value the stored label table does not name reports nothing.

// attachFileInfo reads each File row's record. A row whose record does not resolve
// reports no file info at all rather than a partially guessed one.
func attachFileInfo(objects []PackageObject, data []byte, catalog *packageCatalog) {
	variables := map[uint32]string{}
	for _, object := range objects {
		if object.ObjectType == "Variable" && object.LocalID != nil {
			variables[*object.LocalID] = object.Name
		}
	}
	rows := map[uint32]catalogRow{}
	for _, row := range catalog.rows {
		if row.typeCode == fileTypeCode {
			rows[row.localID] = row
		}
	}
	for index := range objects {
		object := &objects[index]
		if object.ObjectType != "File" || object.LocalID == nil {
			continue
		}
		row, ok := rows[*object.LocalID]
		if !ok {
			continue
		}
		record, ok := readInputFileRecord(data, row, catalog.recordBounds(row))
		if !ok {
			continue
		}
		info, availability := buildFileInfo(data, record, variables)
		object.FileInfo = info
		object.Availability = append(object.Availability, availability...)
	}
}

// buildFileInfo describes one file, and declares the mappings whose attribute it
// cannot name.
func buildFileInfo(data []byte, record inputFileRecord, variables map[uint32]string) (*FileInfo, []PackageFieldAvailability) {
	info := &FileInfo{
		FileType:    record.fileType,
		Format:      record.format,
		Datasource:  optionalString(record.datasource),
		SourcePath:  optionalString(record.sourcePath),
		DatamapPath: optionalString(record.datamapPath),
		Encoding:    optionalString(record.encoding),
		Delimiter:   record.delimiter,
		Mappings:    []FileMapping{},
	}
	// XML and JSON files describe their fields with an XMLLayout node list;
	// delimited and columnar ones with a RecordLayout list. A file whose list does
	// not resolve reports no mappings rather than approximate ones.
	if fields, ok := findRecordLayouts(data, record.nodeStart, record.nodeEnd, variables); ok {
		// A columnar file positions its fields by column; a delimited one separates
		// them and stores zero for both, so the position is reported only where the
		// record actually carries one.
		columnar := false
		for _, field := range fields {
			if field.width != 0 {
				columnar = true
			}
		}
		for _, field := range fields {
			name, known := variables[field.variableLocalID]
			if !known {
				continue
			}
			mapping := FileMapping{
				Path:       field.path(),
				Variable:   stringPtr(name),
				VariableOI: uint32Ptr(field.variableLocalID),
				Layout:     uint32Ptr(uint32(field.layout)),
			}
			if columnar {
				mapping.Begin = uint32Ptr(field.begin)
				mapping.Length = uint32Ptr(field.width)
			}
			info.Mappings = append(info.Mappings, mapping)
		}
		return info, nil
	}
	nodes, ok := readDatamapNodes(data, record.nodeStart, record.nodeEnd)
	if !ok {
		return info, nil
	}
	// The root is the second node: the first is the document element and the second
	// the record element the datamap repeats over.
	if len(nodes) >= 2 {
		info.RootPath = stringPtr(nodes[1].path())
	}
	var attributes designstate.MappingAttributes
	unread := false
	for _, node := range nodes {
		for index, variableLocalID := range node.variableLocalIDs {
			name, ok := variables[variableLocalID]
			if !ok || variableLocalID == 0 {
				continue
			}
			part := int64(node.parts[index])
			unread = unread || part != designstate.ElementTextPart && node.attributes == nil
			info.Mappings = append(info.Mappings, FileMapping{
				Path: node.path(), Attribute: attributes.Name(node.path(), part, node.attributes),
				Variable: stringPtr(name), VariableOI: uint32Ptr(variableLocalID),
			})
		}
	}
	sort.SliceStable(info.Mappings, func(i, j int) bool {
		if info.Mappings[i].Path != info.Mappings[j].Path {
			return info.Mappings[i].Path < info.Mappings[j].Path
		}
		return pointerValue(info.Mappings[i].VariableOI) < pointerValue(info.Mappings[j].VariableOI)
	})
	if unread {
		// One unread list leaves its mappings looking like element text, so the
		// file reports no attribute at all.
		for index := range info.Mappings {
			info.Mappings[index].Attribute = ""
		}
		return info, []PackageFieldAvailability{{
			Path: designstate.PathDataFileMappingAttribute, State: string(designstate.NotDecoded),
			Reason: "the attribute list of an element does not read, so no mapping names the attribute it reads",
		}}
	}
	if reason := attributes.Unnamed(); reason != "" {
		return info, []PackageFieldAvailability{{
			Path: designstate.PathDataFileMappingAttribute, State: string(designstate.Partial), Reason: reason,
		}}
	}
	return info, nil
}

func uint32Ptr(value uint32) *uint32 { return &value }

func pointerValue(value *uint32) uint32 {
	if value == nil {
		return 0
	}
	return *value
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
