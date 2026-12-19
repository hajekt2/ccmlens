package pub

import "github.com/hajekt2/ccmlens/internal/payload"

// A Rule has no separate identity record: its catalog pointer targets its
// usage-rule record. The shared payload declaration reads its fields; the
// package reader then locates the compiled body in the serialized tail.
const (
	ruleVersion         uint32 = 0x6C
	ruleBodyBlockFirst  uint32 = 0x6A
	ruleBodyBlockSecond uint32 = 0x6B
	// maxRuleBodySpan caps how far past the name the record tail is looked for.
	// Only the marker position is bounded, so a large body is unaffected.
	maxRuleBodySpan = 1 << 21
)

// ruleRecord is the part of a Rule's object record this package reads.
type ruleRecord struct {
	// body is the compiled code from the record tail. Empty for a rule built with
	// the condition editor rather than typed as logic.
	body       string
	bodyOffset int
	// plainStart and plainEnd bound the plain field region after the name, which is
	// where the stored Design source sits.
	plainStart int
	plainEnd   int
}

// readRuleRecord walks a Rule's object record from its catalog row.
func readRuleRecord(data []byte, row catalogRow, bound int) (ruleRecord, bool) {
	base, ok := objectRecordBase(data, row)
	if !ok || u32(data, base) != ruleVersion {
		return ruleRecord{}, false
	}
	cursor := payload.NewWithWidth(data[base:], payload.NarrowChars)
	_, nameEnd, hasNameEnd := payload.ReadComponentRuleNamePrefix(cursor)
	if !hasNameEnd {
		return ruleRecord{}, false
	}
	afterName := base + nameEnd
	limit := afterName + maxRuleBodySpan
	if bound > afterName && bound < limit {
		limit = bound
	}
	tail, ok := findTrailingString(data, afterName, limit, ruleBodyBlockFirst, ruleBodyBlockSecond)
	if !ok {
		return ruleRecord{}, false
	}
	return ruleRecord{
		body: tail.text, bodyOffset: tail.offset,
		plainStart: afterName, plainEnd: tail.markerAt,
	}, true
}

// readRuleRecords resolves every Rule row in the catalog. A row that does not
// resolve is absent from the result rather than approximated.
func readRuleRecords(data []byte, catalog *packageCatalog) map[uint32]ruleRecord {
	records := map[uint32]ruleRecord{}
	for _, row := range catalog.rows {
		if row.typeCode != ruleTypeCode {
			continue
		}
		if record, ok := readRuleRecord(data, row, catalog.recordBounds(row)); ok {
			records[row.localID] = record
		}
	}
	return records
}
