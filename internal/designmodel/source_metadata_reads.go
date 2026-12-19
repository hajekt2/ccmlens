package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SourceMetadataScalars are projected stored facts, never complete stored rows.
// Text retains driver spelling, including malformed numeric text and
// whitespace. A missing column and a stored NULL remain distinct through
// Stored/Present.
type SourceMetadataScalars struct{ stored rowstore.Row }

func (row SourceMetadataScalars) Stored(field string) rowstore.Value { return row.stored[field] }
func (row SourceMetadataScalars) Text(field string) string           { return scalarReadText(row.Stored(field)) }

func (model *Model) SourceMetadataRows(ctx context.Context, table string, projection rowstore.Projection) ([]SourceMetadataScalars, LoadStats, error) {
	return model.sourceMetadataRows(ctx, table, projection, false)
}
func (model *Model) CodeReferenceRows(ctx context.Context, table string, projection rowstore.Projection) ([]SourceMetadataScalars, LoadStats, error) {
	return model.sourceMetadataRows(ctx, table, projection, true)
}
func (model *Model) sourceMetadataRows(ctx context.Context, table string, projection rowstore.Projection, references bool) ([]SourceMetadataScalars, LoadStats, error) {
	read := model.store.ReadSourceMetadataProjection
	if references {
		read = model.store.ReadCodeReferenceProjection
	}
	rows, statements, err := read(ctx, table, projection)
	result := make([]SourceMetadataScalars, len(rows))
	for i, row := range rows {
		result[i] = SourceMetadataScalars{stored: cloneRow(row)}
	}
	return result, LoadStats{Batches: 1, Statements: statements, RowsRead: len(rows), RowsReturned: len(rows)}, err
}
