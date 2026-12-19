package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// TreeResourceRow retains NULL and transport spelling independently of the
// caller's permissive text-to-OI interpretation. It is not a complete stored
// row.
type TreeResourceRow struct{ stored rowstore.Row }

func (row TreeResourceRow) Stored(field string) rowstore.Value { return row.stored[field] }
func (row TreeResourceRow) Text(field string) string           { return scalarReadText(row.Stored(field)) }

// TreeResources leaves traversal, batch order and target resolution to callers.
func (model *Model) TreeResources(ctx context.Context, spec rowstore.TreeResourceRead) ([]TreeResourceRow, LoadStats, error) {
	rows, n, err := model.store.ReadTreeResources(ctx, spec)
	var result []TreeResourceRow
	for _, row := range rows {
		result = append(result, TreeResourceRow{stored: row})
	}
	return result, LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}
