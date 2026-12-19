package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// MessageOwnedRow retains relation identity independently of selected owner
// visibility. Frame and component rows are limited to OWNER_TN 21 by the
// adapter predicate; owner OI and VERSION remain the exact stored values,
// including NULL.
type MessageOwnedRow struct {
	fields  rowstore.Row
	ownerTN int32
}

func (row MessageOwnedRow) StoredFields() rowstore.Row          { return cloneRow(row.fields) }
func (row MessageOwnedRow) Stored(column string) rowstore.Value { return row.fields[column] }
func (row MessageOwnedRow) Text(column string) string           { return scalarReadText(row.Stored(column)) }
func (row MessageOwnedRow) Integer(column string, required bool) (int64, error) {
	if row.Stored(column).IsNull() {
		if required {
			return 0, fmt.Errorf("MESSAGE relation %s must not be NULL", column)
		}
		return 0, nil
	}
	return strconv.ParseInt(row.Text(column), 10, 64)
}

// ReadBool applies the read flag interpretation. Unknown codes and NULL are
// false in presentation, not a stored false.
func (row MessageOwnedRow) ReadBool(column string) bool {
	text := strings.ToLower(strings.TrimSpace(row.Text(column)))
	return text == "1" || text == "-1" || text == "true" || text == "yes"
}

func (model *Model) MessageFrames(ctx context.Context, owners []RelationOwner) ([]MessageOwnedRow, bool, LoadStats, error) {
	if len(owners) == 0 {
		return nil, false, LoadStats{}, nil
	}
	var pairs []rowstore.Predicate
	for _, owner := range owners {
		if owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
			continue
		}
		pairs = append(pairs, rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(owner.OI))}}, {Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(owner.Version))}}})
	}
	rows, joined, statements, err := model.store.ReadMessageFrames(ctx, pairs)
	return messageOwnedRows(rows), joined, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}
func (model *Model) MessageLanguages(ctx context.Context, oi, version int64) ([]MessageOwnedRow, bool, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version < math.MinInt32 || version > math.MaxInt32 {
		return nil, false, LoadStats{}, nil
	}
	rows, joined, statements, err := model.store.ReadMessageLanguages(ctx, int32(oi), int32(version))
	return messageOwnedRows(rows), joined, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}
func messageOwnedRows(rows []rowstore.Row) []MessageOwnedRow {
	result := make([]MessageOwnedRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, MessageOwnedRow{fields: cloneRow(row), ownerTN: 21})
	}
	return result
}
