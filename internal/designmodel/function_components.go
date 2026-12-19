package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ScalarReadRow retains nullable projected facts and raw scalar spelling. These
// read facts are not complete stored rows.
type ScalarReadRow struct{ fields rowstore.Row }

// ComponentScalarRow is the row the component readers return.
type ComponentScalarRow = ScalarReadRow

// FunctionComponentRow is the row the function readers return.
type FunctionComponentRow = ComponentScalarRow

func (row ScalarReadRow) StoredFields() rowstore.Row         { return cloneRow(row.fields) }
func (row ScalarReadRow) Stored(field string) rowstore.Value { return row.fields[field] }
func (row ScalarReadRow) Text(field string) string           { return scalarReadText(row.Stored(field)) }
func (row ScalarReadRow) Integer(field string, required bool) (int64, error) {
	if row.Stored(field).IsNull() {
		if required {
			return 0, fmt.Errorf("FUNCTION component %s must not be NULL", field)
		}
		return 0, nil
	}
	return RelationLong(row.Stored(field))
}
func componentScalarRows(rows []rowstore.Row) []FunctionComponentRow {
	result := make([]FunctionComponentRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, FunctionComponentRow{fields: cloneRow(row)})
	}
	return result
}
func (model *Model) FunctionComponentRows(ctx context.Context, projection rowstore.Projection) ([]FunctionComponentRow, LoadStats, error) {
	rows, stats, err := model.functionProjection(ctx, "COMPONENT_X_FUNC", projection)
	return componentScalarRows(rows), stats, err
}
func (model *Model) FunctionComponentPresence(ctx context.Context) (bool, LoadStats, error) {
	return componentPresenceStats(model.store.ReadFunctionComponentPresence(ctx))
}

// FunctionComponentUses reads the components that name one function. limit caps
// the rows the read returns and zero reads every row, so a caller that needs an
// answer that is not partial can ask for the whole set.
func (model *Model) FunctionComponentUses(ctx context.Context, oi int64, relation bool, tables map[string]string, mode VersionMode, limit int, content bool) ([]FunctionComponentRow, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	rows, n, err := model.store.ReadFunctionComponentUses(ctx, int32(oi), relation, tables, mode == ModeApproved, limit, content)
	return componentScalarRows(rows), LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
