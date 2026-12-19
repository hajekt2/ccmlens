package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// LongRowsNamingAny reads the rows of one relation or owner table that name any
// of many reference OIs, grouped by the reference each names: the batched shape
// of a one-object read, one IN-list per chunk of the reference batch size. Every
// selected field must be a catalog Long, because grouping reads the reference
// column back as a number; the column orders first, so each reference's rows keep
// the order a one-object read returns them in.
func (model *Model) LongRowsNamingAny(ctx context.Context, table, column string, refs []int64, fields []string,
	order []rowstore.OrderTerm, filter rowstore.Predicate) (map[int64][]rowstore.Row, LoadStats, error) {
	stats := LoadStats{}
	validated := append([]string{column}, fields...)
	for _, term := range filter {
		validated = append(validated, term.Column)
	}
	if err := model.relationLongFields(table, validated); err != nil {
		return nil, stats, err
	}
	projected := []string{column}
	for _, field := range fields {
		if field != column {
			projected = append(projected, field)
		}
	}
	ordered := append([]rowstore.OrderTerm{{Column: column}}, order...)
	ids := referenceIDs(refs)
	result := map[int64][]rowstore.Row{}
	stride := model.referenceBatchSize()
	for start := 0; start < len(ids); start += stride {
		chunk := ids[start:min(start+stride, len(ids))]
		values := make([]rowstore.Value, len(chunk))
		for index, id := range chunk {
			values[index] = rowstore.Int32Value(int32(id))
		}
		predicate := append(rowstore.Predicate{{Column: column, Values: values}}, filter...)
		projection := rowstore.Projection{Fields: projected, TextFields: projected, Predicate: predicate, Order: ordered, Distinct: true}
		rows, read, err := model.readIdentityProjection(ctx, table, projection)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			ref, err := RelationLong(row[column])
			if err != nil {
				return nil, stats, err
			}
			if ref == 0 {
				continue
			}
			result[ref] = append(result[ref], row)
		}
	}
	stats.RowsReturned = 0
	for _, rows := range result {
		stats.RowsReturned += len(rows)
	}
	return result, stats, nil
}
