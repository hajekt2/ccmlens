package pub

// A Variable is stored as two consecutive object records: the identity record every
// design object opens with, then the variable record.
//
// The variable record declares type 0x7b, writes the literal version 0x8d, then
// its plain fields, then blocks 0x7d..0x8d. Block 0x89 holds exactly one
// length-prefixed string: the compiled formula, empty for a variable that has
// none.
//
// The plain field region between the two records is not self-describing, so the
// first block header is located by a bounded search and confirmed by the run:
// seventeen contiguous levels whose declared lengths tile onto the object
// terminator, ending on the version the record declares.
const (
	variableVersion      uint32 = 0x8D
	variableFirstBlock   uint32 = 0x7D
	variableFormulaBlock uint32 = 0x89

	// maxVariablePlainSpan caps how far past the identity record the first block
	// header is looked for. The plain region carries the compiled code's constant
	// pool, so it grows with the formula's literals; only the header position is
	// bounded, so a large formula body is unaffected.
	maxVariablePlainSpan = 1 << 20
)

// variableRecord is the part of a Variable's object record this package reads.
type variableRecord struct {
	// formula is the compiled body from block 0x89. Empty when the variable
	// stores none, which is the normal case for a data variable.
	formula string
	// formulaOffset is where that body starts in the file.
	formulaOffset int
	// plainStart and plainEnd bound the variable record's plain field region,
	// which is where the stored Design source sits.
	plainStart int
	plainEnd   int
}

// variablePlainStart returns where the variable record's plain field region
// begins: past the identity record, past the version word the record declares.
func variablePlainStart(data []byte, row catalogRow) (int, bool) {
	identityEnd, ok := readIdentityRecord(data, row)
	if !ok {
		return 0, false
	}
	if identityEnd+4 > len(data) || u32(data, identityEnd) != variableVersion {
		return 0, false
	}
	return identityEnd + 4, true
}

// readVariableRecord walks a Variable's two object records from its catalog row.
func readVariableRecord(data []byte, row catalogRow, bound int) (variableRecord, bool) {
	plainStart, ok := variablePlainStart(data, row)
	if !ok {
		return variableRecord{}, false
	}
	limit := plainStart + maxVariablePlainSpan
	if bound > plainStart && bound < limit {
		limit = bound
	}
	run, ok := findObjectRun(data, plainStart, limit, variableFirstBlock, variableVersion)
	if !ok {
		return variableRecord{}, false
	}
	formula, offset, ok := run.blockString(data, variableFormulaBlock)
	if !ok {
		return variableRecord{}, false
	}
	return variableRecord{
		formula: formula, formulaOffset: offset,
		plainStart: plainStart, plainEnd: run.first,
	}, true
}

// readVariableRecords resolves every Variable row in the catalog. A row that does
// not resolve is absent from the result rather than approximated.
func readVariableRecords(data []byte, catalog *packageCatalog) map[uint32]variableRecord {
	records := map[uint32]variableRecord{}
	for _, row := range catalog.rows {
		if row.typeCode != variableTypeCode {
			continue
		}
		if record, ok := readVariableRecord(data, row, catalog.recordBounds(row)); ok {
			records[row.localID] = record
		}
	}
	return records
}
