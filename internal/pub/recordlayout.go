package pub

import (
	"bytes"
	"encoding/binary"
	"strconv"
)

// A delimited or columnar file describes its fields with a counted list of
// record-layout entries. XML and JSON files use the per-field datamap list
// instead; see datamap.go.
//
// Each layout entry is a versioned record with four leading scalars, strings, a
// field count and then framed field records:
//
//	u32 count
//	count x RecordLayout {
//	    u32 version = 0x6c
//	    u32 _, _, _, _
//	    String _
//	    String _
//	    String sample       // designer sample/template data
//	    u32 field_count
//	    field_count x Field
//	    ... further plain fields, then the record's own terminator ...
//	}
//
// A Field is a framed object record of its own:
//
//	u32 version = 0x70
//	u32 _, _
//	u32 variable_local_id     // +12
//	u32 column_start          // +16, zero on a delimited file
//	u32 column_width          // +20, zero on a delimited file
//	i32 part                  // +24, the part of an XML element, see datamap.go
//	... Block(0x69)..Block(0x70) ...
//	u32 0x42F00757
//
// Both a layout entry and a field are one or more consecutive object records,
// one per class, so neither has a fixed width. A field is stepped by its
// terminator, and the record that follows is found by stepping terminators
// until the next one is a version word.
//
// A list is accepted only when every field's variable resolves in the catalog.
// Without that check, a plausible run of bytes elsewhere in a File record walks
// and yields mappings for the wrong file.
const (
	recordLayoutVersion uint32 = 0x6C
	fieldLayoutVersion  uint32 = 0x70
	// recordLayoutScalars is the four u32 fields between the version and the
	// first string.
	recordLayoutScalars = 4
	// recordLayoutStringsBeforeSample is the two strings written before the
	// sample/template string.
	recordLayoutStringsBeforeSample = 2
	// fieldVariableOffset is where a Field stores the local id of the variable it
	// binds; fieldColumnOffset and fieldColumnWidth follow it and are zero unless
	// the file is columnar.
	fieldVariableOffset = 12
	fieldColumnOffset   = 16
	fieldColumnWidth    = 20
	fieldElementPart    = 24
	// maxRecordLayouts and maxLayoutFields bound declared counts so a misread word
	// cannot drive a long walk.
	maxRecordLayouts = 1 << 12
	maxLayoutFields  = 1 << 16
)

// layoutField is one mapped field of a delimited or columnar file.
type layoutField struct {
	// layout is the 1-based position of the record in the file's layout list, and
	// ordinal the field's 1-based position across the whole list. Together they
	// identify the field: a columnar field carries no name of its own, and the
	// record strings are designer sample/template data rather than field names,
	// so none can name it. Both are positions in a declared list, so they are
	// stable across a repackage in a way a file offset would not be.
	layout          int
	ordinal         int
	variableLocalID uint32
	// begin and width are the column position a columnar file stores. A delimited
	// file separates its fields by a delimiter and stores zero for both.
	begin uint32
	width uint32
	// part is the part of an XML element the field reads: a zero-based attribute
	// position, or designstate.ElementTextPart for its text.
	part int32
}

// path renders the field by its position in the file's complete declared field
// list. Record membership is carried separately by layout. The RecordLayout
// string is designer sample/template data on real delimited files, so it is
// not part of the path: including it would leak sample values and make a
// repackage change the identity of an otherwise unchanged mapping.
func (field layoutField) path() string { return strconv.Itoa(field.ordinal) }

// readLayoutField reads one Field record and returns the offset just past its
// terminator.
func readLayoutField(data []byte, offset, limit int) (layoutField, int, bool) {
	if offset+fieldElementPart+4 > limit || u32(data, offset) != fieldLayoutVersion {
		return layoutField{}, 0, false
	}
	field := layoutField{
		variableLocalID: u32(data, offset+fieldVariableOffset),
		begin:           u32(data, offset+fieldColumnOffset),
		width:           u32(data, offset+fieldColumnWidth),
		part:            int32(u32(data, offset+fieldElementPart)),
	}
	end, ok := afterTerminator(data, offset+4, limit)
	if !ok {
		return layoutField{}, 0, false
	}
	return field, end, true
}

// afterTerminator returns the offset just past the next object terminator.
func afterTerminator(data []byte, from, limit int) (int, bool) {
	if from < 0 || limit > len(data) || from >= limit {
		return 0, false
	}
	relative := bytes.Index(data[from:limit], marker)
	if relative < 0 {
		return 0, false
	}
	return from + relative + len(marker), true
}

// readRecordLayouts walks the list whose count sits at countAt.
//
// The walk either consumes the declared number of records and their declared
// fields, each naming a variable the catalog knows, or the whole list is
// rejected. Nothing is resynchronised and no record is accepted on its own.
func readRecordLayouts(data []byte, countAt, limit int, variables map[uint32]string) ([]layoutField, bool) {
	if countAt < 0 || countAt+4 > limit {
		return nil, false
	}
	count := int(u32(data, countAt))
	if count <= 0 || count > maxRecordLayouts {
		return nil, false
	}
	var fields []layoutField
	offset := countAt + 4
	ordinal := 0
	for index := 0; index < count; index++ {
		if offset+4 > limit || u32(data, offset) != recordLayoutVersion {
			return nil, false
		}
		cursor := offset + 4 + 4*recordLayoutScalars
		for i := 0; i < recordLayoutStringsBeforeSample; i++ {
			_, next, ok := readBoundedEncodedString(data, cursor, limit)
			if !ok {
				return nil, false
			}
			cursor = next
		}
		_, next, ok := readBoundedEncodedString(data, cursor, limit)
		if !ok {
			return nil, false
		}
		cursor = next
		if cursor+4 > limit {
			return nil, false
		}
		declared := int(u32(data, cursor))
		if declared < 0 || declared > maxLayoutFields {
			return nil, false
		}
		cursor += 4
		for i := 0; i < declared; i++ {
			field, next, ok := readLayoutField(data, cursor, limit)
			if !ok {
				return nil, false
			}
			if _, known := variables[field.variableLocalID]; !known {
				return nil, false
			}
			ordinal++
			field.layout, field.ordinal = index+1, ordinal
			fields = append(fields, field)
			cursor = next
		}
		if index == count-1 {
			break
		}
		next, ok = nextRecordLayout(data, cursor, limit)
		if !ok {
			return nil, false
		}
		offset = next
	}
	if len(fields) == 0 {
		return nil, false
	}
	return fields, true
}

// nextRecordLayout steps past the object records the class writes, stopping at
// the version word of the record that follows.
func nextRecordLayout(data []byte, from, limit int) (int, bool) {
	for at := from; at < limit; {
		next, ok := afterTerminator(data, at, limit)
		if !ok {
			return 0, false
		}
		if next+4 <= limit && u32(data, next) == recordLayoutVersion {
			return next, true
		}
		at = next
	}
	return 0, false
}

// findRecordLayouts returns the one list in [low, high) that walks.
//
// The version word is a four-byte signature, so it is searched for; what makes
// the result deterministic is that the count before it has to be right and every
// field has to name a known variable, which no other run of bytes in a File
// record manages.
func findRecordLayouts(data []byte, low, high int, variables map[uint32]string) ([]layoutField, bool) {
	if low < 0 {
		low = 0
	}
	if high > len(data) {
		high = len(data)
	}
	var signature [4]byte
	binary.LittleEndian.PutUint32(signature[:], recordLayoutVersion)
	for at := low; at < high; {
		relative := bytes.Index(data[at:high], signature[:])
		if relative < 0 {
			return nil, false
		}
		at += relative
		if at >= low+4 {
			if fields, ok := readRecordLayouts(data, at-4, high, variables); ok {
				return fields, true
			}
		}
		at++
	}
	return nil, false
}

func boundedEncodedStringDetails(data []byte, offset, limit int) (int, int, bool, bool) {
	if offset < 0 || offset >= limit || limit > len(data) {
		return 0, 0, false, false
	}
	start, length, wide, ok := encodedStringDetails(data[:limit], offset)
	if !ok || start+length > limit {
		return 0, 0, false, false
	}
	return start, length, wide, true
}

func readBoundedEncodedString(data []byte, offset, limit int) (string, int, bool) {
	start, length, wide, ok := boundedEncodedStringDetails(data, offset, limit)
	if !ok {
		return "", offset, false
	}
	if wide {
		return decodeWideText(data[start : start+length]), start + length, true
	}
	return decodeText(data[start : start+length]), start + length, true
}
