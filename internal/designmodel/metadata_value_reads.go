package designmodel

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// MetadataValueRow retains the polymorphic relation's stored facts, including
// unknown table numbers and NULL/empty values. It is not a complete stored row.
type MetadataValueRow struct{ fields rowstore.Row }

func (value MetadataValueRow) Text(column string) string { return scalarReadText(value.fields[column]) }
func (value MetadataValueRow) Integer(column string) (int64, error) {
	stored, ok := value.fields[column]
	if !ok || stored.IsNull() {
		return 0, nil
	}
	number, err := strconv.ParseInt(scalarReadText(stored), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid metadata integer %s: %w", column, err)
	}
	return number, nil
}

// MetadataValueRows filters exact owner approval before the request's row
// bound. It deliberately retains duplicate relation rows and does not reselect
// owners.
func (model *Model) MetadataValueRows(ctx context.Context, spec rowstore.MetadataValuesRead) ([]MetadataValueRow, LoadStats, error) {
	rows, statements, err := model.store.ReadMetadataValues(ctx, spec)
	if err != nil {
		return nil, LoadStats{Statements: statements}, err
	}
	present := map[string]bool{}
	for _, field := range spec.Fields {
		present[field] = true
	}
	result := make([]MetadataValueRow, 0, len(rows))
	for _, row := range rows {
		fields := cloneRow(row)
		for _, field := range []string{"VALUE_TEXT", "VALUE_VARIABLE_OI"} {
			if !present[field] {
				delete(fields, field)
			}
		}
		result = append(result, MetadataValueRow{fields: fields})
	}
	return result, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, nil
}
