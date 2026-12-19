package pub

import (
	"bytes"
	"encoding/binary"
)

// A File is stored as the identity record followed by the input-file record. It
// declares record type 0x89, writes the literal version 0xa3, then unconditionally:
//
//	String delimiter;  // empty when the file is not delimited
//	u32    _;
//	String datasource;
//	String path;       // prefixed with a base directory by the format
//	                   // when it begins with a single backslash
//	String _;
//	String _;
//	u32 _, _, format, fileType, _, _;
//
// After those scalars the layout varies with the archive's output character
// width and with nested object lists, so the rest of the record is reached
// through its framing instead: blocks 0x8b..0x9b are contiguous, and two fields
// sit at fixed distances back from the first block header.
const (
	inputFileVersion      uint32 = 0xA3
	inputFileFirstBlock   uint32 = 0x8B
	inputFileLastBlock    uint32 = 0x9B
	inputFileDatamapBlock uint32 = 0x92

	// inputFileScalarFormat and inputFileScalarType index the six u32 scalars that
	// follow the record's four strings.
	inputFileScalarFormat = 2
	inputFileScalarType   = 3

	// inputFileDatamapPrefix is the two words, two strings and two words that
	// precede the datamap path inside block 0x92.
	inputFileDatamapWords = 8

	// encodingEndBeforeBlocks is the fixed distance from the end of the encoding
	// string to the first block header.
	encodingEndBeforeBlocks  = 127
	maxEncodingNameLength    = 63
	maxInputFileRecordLength = 1 << 24
)

// fileFormatLabels maps stored format codes to their labels. Values absent from
// this table report unknown rather than the catch-all string, because the
// catch-all is a display fallback rather than a decoded value.
var fileFormatLabels = map[uint32]string{
	0: "Columnar", 1: "Delimited", 2: "Print Stream", 3: "Old XML", 4: "Metacode",
	5: "AFP", 6: "ODBC", 7: "PDFForm", 8: "Interactive", 9: "Old Web Service (SOAP)",
	10: "XML", 11: "Web Service (SOAP)", 12: "Web Service (RESTful)",
	13: "Schema Model", 14: "JSON", 15: "JSON Web Service (SOAP)",
	16: "JSON Web Service (RESTful)", 17: "Communications Designer",
}

// fileTypeLabels maps stored file-type codes to their labels.
var fileTypeLabels = map[uint32]string{
	0: "Customer Driver", 1: "Initialization", 2: "Reference", 3: "Report",
	4: "Sort Index", 5: "Post-Sort Initialization", 7: "Exstream Viewer",
	8: "Post-Sort Report", 9: "Auxiliary Layout",
}

// delimitedFormat is the one format for which the delimiter word applies. The word
// is reported only where the format says a delimiter is meaningful, not for files
// that have no delimiter concept.
const delimitedFormat uint32 = 1

// inputFileRecord is the part of a File's object record this package reads.
type inputFileRecord struct {
	datasource  string
	sourcePath  string
	datamapPath string
	format      *string
	fileType    *string
	encoding    string
	delimiter   *string
	// nodeStart bounds the datamap node list, which lies before the block run.
	nodeStart int
	nodeEnd   int
}

// readInputFileRecord walks a File's two object records from its catalog row.
func readInputFileRecord(data []byte, row catalogRow, bound int) (inputFileRecord, bool) {
	identityEnd, ok := readIdentityRecord(data, row)
	if !ok {
		return inputFileRecord{}, false
	}
	if identityEnd+4 > len(data) || u32(data, identityEnd) != inputFileVersion {
		return inputFileRecord{}, false
	}
	offset := identityEnd + 4
	delimiter, next, ok := readEncodedString(data, offset)
	if ok && next+4 <= len(data) {
		// This first string is a delimiter: real packages store it as a space,
		// a semicolon, or a control character; the following word is the separate
		// field stored next.
		offset = next + 4
	} else {
		return inputFileRecord{}, false
	}
	fields := make([]string, 0, 4)
	for i := 0; i < 4; i++ {
		text, next, ok := readEncodedString(data, offset)
		if !ok {
			return inputFileRecord{}, false
		}
		fields = append(fields, text)
		offset = next
	}
	if offset+6*4 > len(data) {
		return inputFileRecord{}, false
	}
	record := inputFileRecord{
		datasource: fields[0],
		sourcePath: fields[1],
		format:     enumLabel(fileFormatLabels, u32(data, offset+4*inputFileScalarFormat)),
		fileType:   enumLabel(fileTypeLabels, u32(data, offset+4*inputFileScalarType)),
	}
	formatValue := u32(data, offset+4*inputFileScalarFormat)

	// The record ends where the next object begins, which the catalog declares, so
	// the search cannot reach into a neighbour and find its block run. Several
	// positions per file satisfy the seventeen-level tiling rule on their own; the
	// bound is what makes the nearest one this record's.
	limit := min(len(data), identityEnd+maxInputFileRecordLength)
	if bound > offset && bound < limit {
		limit = bound
	}
	run, ok := findInputFileBlocks(data, offset, limit)
	if !ok {
		return inputFileRecord{}, false
	}
	record.nodeStart, record.nodeEnd = offset, run.first
	if span, ok := run.blocks[inputFileDatamapBlock]; ok {
		record.datamapPath = readDatamapPath(data, span)
	}
	record.encoding = readFileEncoding(data, run.first)
	if formatValue == delimitedFormat && delimiter != "" {
		record.delimiter = stringPtr(delimiter)
	}
	return record, true
}

// enumLabel maps an enum value through a format label table. A value the table does
// not name reports unknown rather than a guess.
func enumLabel(labels map[uint32]string, value uint32) *string {
	if label, ok := labels[value]; ok {
		return stringPtr(label)
	}
	return nil
}

// findInputFileBlocks locates the record's contiguous block run 0x8b..0x9b.
//
// Searching for the first block level alone is not enough: a plain field holding the
// value 0x8b sits early in every File record, followed by a nested datamap node. The
// seventeen-block run is what distinguishes them.
func findInputFileBlocks(data []byte, low, high int) (objectRun, bool) {
	if high > len(data) {
		high = len(data)
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], inputFileFirstBlock)
	for at := low; at >= 0 && at < high; {
		relative := bytes.Index(data[at:high], header[:])
		if relative < 0 {
			return objectRun{}, false
		}
		at += relative
		if run, ok := readPartialObjectRun(data, at, inputFileFirstBlock, inputFileLastBlock); ok {
			return run, true
		}
		at++
	}
	return objectRun{}, false
}

// readDatamapPath reads block 0x92, whose payload is two words, two strings, two
// words, and then the datamap path.
func readDatamapPath(data []byte, span blockSpan) string {
	offset := span.payload + inputFileDatamapWords
	for i := 0; i < 2; i++ {
		_, next, ok := readEncodedString(data, offset)
		if !ok {
			return ""
		}
		offset = next
	}
	path, next, ok := readEncodedString(data, offset+8)
	if !ok || next > span.payload+span.length {
		return ""
	}
	return path
}

// readFileEncoding reads the encoding name, whose last character sits a fixed
// distance before the record's first block header. Its length prefix is found by
// requiring the byte to account exactly for the distance to that end, so a wrong
// position is rejected rather than producing a plausible-looking name.
func readFileEncoding(data []byte, firstBlock int) string {
	end := firstBlock - encodingEndBeforeBlocks
	if end <= 0 || end > len(data) {
		return ""
	}
	for at := end - 1; at >= 0 && at >= end-1-maxEncodingNameLength*2; at-- {
		name, next, ok := readEncodedString(data, at)
		if ok && next == end {
			return name
		}
	}
	return ""
}
