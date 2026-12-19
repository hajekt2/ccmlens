package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ComponentVariableReference retains the six stored relation scalars. The
// relation has no owner version or table number. Nil means SQL NULL; these
// projected facts are a partial read projection.
type ComponentVariableReference struct {
	OI, Seq, OwnerOI, VariableOI, Length, Offset *int64
}

// ComponentVariableReferences loads owner batches or relation OIs. Nullable
// reads retain the single-lookup contract: use only its first row and allow
// NULL scalars. Batch reads require all six integers, including length/offset.
func (model *Model) ComponentVariableReferences(ctx context.Context, column string, ids []int64, nullable bool) ([]ComponentVariableReference, LoadStats, error) {
	if column != "OI" && column != "OWNER_OI" {
		return nil, LoadStats{}, fmt.Errorf("unsupported component variable key %s", column)
	}
	if nullable && (column != "OI" || len(ids) != 1) {
		return nil, LoadStats{}, fmt.Errorf("nullable component variable lookup requires one relation OI")
	}
	var values []rowstore.Value
	seen := map[int64]bool{}
	for _, id := range ids {
		if variableReadLong(id) && !seen[id] {
			seen[id] = true
			values = append(values, rowstore.Int32Value(int32(id)))
		}
	}
	fields := []string{"OI", "SEQ_NUM", "OWNER_OI", "VARIABLE_OI", "LENGTH", "OFFSET"}
	order := []rowstore.OrderTerm{{Column: "OI"}, {Column: "SEQ_NUM"}}
	if column == "OWNER_OI" {
		order = []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "SEQ_NUM"}, {Column: "OI"}}
	}
	var result []ComponentVariableReference
	var stats LoadStats
	for start := 0; start < len(values); start += model.referenceBatchSize() {
		projection := rowstore.Projection{Fields: fields, TextFields: fields, Predicate: rowstore.Predicate{{Column: column, Values: values[start:min(start+model.referenceBatchSize(), len(values))]}}, Order: order}
		if nullable {
			projection.Order = nil
		}
		rows, count, err := model.store.ReadComponentVariableProjection(ctx, projection, nullable)
		stats.Batches++
		stats.Statements += count
		stats.RowsRead += len(rows)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			var item ComponentVariableReference
			targets := []**int64{&item.OI, &item.Seq, &item.OwnerOI, &item.VariableOI, &item.Length, &item.Offset}
			for i, field := range fields {
				if row[field].IsNull() {
					// The adapter scans required integers before returning rows.
					continue
				}
				value, err := RelationLong(row[field])
				if err != nil {
					return nil, stats, err
				}
				*targets[i] = &value
			}
			result = append(result, item)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}
