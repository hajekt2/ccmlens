package designmodel

import (
	"context"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FontRunFacts keeps the stored scalar projection separate from the effective
// values a text run can use. Incomplete rows stay incomplete; no read default
// fills them. FONT has no approval/version selection policy.
type FontRunFacts struct {
	OI, PointSizeTenths                 int64
	Family                              string
	Bold, Italic, Underline, StrikeThru bool
	Complete                            bool
	fields                              rowstore.Row
}

func (facts FontRunFacts) ReadFields() rowstore.Row { return cloneRow(facts.fields) }

// FontFlag is the FONT read interpretation of driver-spelled flags. Unknown and
// NULL values are not false. A label may omit an unknown style; a complete run
// font requires all four flags. Neither rule implies a stored value.
func FontFlag(value string) (bool, bool) {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "0", "false", "no":
		return false, true
	case "1", "-1", "true", "yes":
		return true, true
	default:
		return false, false
	}
}

// FontRunSettings projects only the seven scalar fields needed by run
// enrichment. CHARDATA and complete header rows are excluded. IDs are 32-bit
// identities; batches use the adapters' bounds.
func (model *Model) FontRunSettings(ctx context.Context, ois []int64) ([]FontRunFacts, LoadStats, error) {
	stats := LoadStats{}
	if err := ctx.Err(); err != nil {
		return nil, stats, err
	}
	ids := referenceIDs(ois)
	if len(ids) == 0 {
		return nil, stats, nil
	}
	fields := []string{"OI", "FACENAME", "POINTSIZE2X", "BOLD", "ITALIC", "UNDERLINE", "STRIKETHRU"}
	var result []FontRunFacts
	stride := model.referenceBatchSize()
	for start := 0; start < len(ids); start += stride {
		batch := ids[start:min(start+stride, len(ids))]
		values := make([]rowstore.Value, len(batch))
		for i, oi := range batch {
			values[i] = rowstore.Int32Value(int32(oi))
		}
		rows, statements, err := model.store.ReadFontRunProjection(ctx, rowstore.Projection{
			Fields: fields, TextFields: fields,
			Predicate: rowstore.Predicate{{Column: "OI", Values: values}},
			Order:     []rowstore.OrderTerm{{Column: "OI"}},
		})
		stats.Batches++
		stats.RowsRead += len(rows)
		stats.Statements += statements
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			result = append(result, fontRunFacts(row))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, stats, err
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func fontRunFacts(row rowstore.Row) FontRunFacts {
	integer := func(field string) int64 {
		value, _ := strconv.ParseInt(strings.TrimSpace(row[field].ReadText()), 10, 64)
		return value
	}
	facts := FontRunFacts{OI: integer("OI"), PointSizeTenths: integer("POINTSIZE2X"), Family: row["FACENAME"].ReadText(), fields: row}
	bold, boldOK := FontFlag(row["BOLD"].ReadText())
	italic, italicOK := FontFlag(row["ITALIC"].ReadText())
	underline, underlineOK := FontFlag(row["UNDERLINE"].ReadText())
	strike, strikeOK := FontFlag(row["STRIKETHRU"].ReadText())
	facts.Bold, facts.Italic, facts.Underline, facts.StrikeThru = bold, italic, underline, strike
	facts.Complete = facts.OI > 0 && strings.TrimSpace(facts.Family) != "" && facts.PointSizeTenths > 0 && boldOK && italicOK && underlineOK && strikeOK
	return facts
}
