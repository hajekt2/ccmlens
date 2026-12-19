package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (model *Model) LibraryRuleDescription(ctx context.Context, name string, mode VersionMode) (rowstore.PhysicalRow, LoadStats, error) {
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		if oi < math.MinInt32 || oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported rule mode %q", mode)
	}
	// Descriptions use strict approval, unlike owner-approved reference/header
	// reads. Keep that caller distinction explicit.
	predicate = append(predicate, policy.approvalPredicate("LIBRARYRULE", true, true)...)
	row, n, err := model.store.ReadLibraryRuleDescription(ctx, predicate)
	count := 0
	if row != nil {
		count = 1
	}
	return row, LoadStats{Batches: 1, RowsRead: count, RowsReturned: count, Statements: n}, err
}

func (model *Model) LibraryRuleRows(ctx context.Context, projection rowstore.Projection) ([]LibraryRuleScalars, LoadStats, error) {
	rows, stats, err := model.libraryRuleProjection(ctx, "LIBRARYRULE", projection)
	result := make([]LibraryRuleScalars, 0, len(rows))
	for _, row := range rows {
		result = append(result, InterpretLibraryRule(row))
	}
	return result, stats, err
}
func (model *Model) libraryRuleProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, LoadStats, error) {
	rows, n, err := model.store.ReadLibraryRuleProjection(ctx, table, projection)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
func (model *Model) LibraryRuleLastEdits(ctx context.Context, ois []int64, versioned bool) ([]rowstore.PhysicalRow, LoadStats, error) {
	values := libraryRuleIDs(ois)
	if len(values) == 0 {
		return nil, LoadStats{}, nil
	}
	rows, n, err := model.store.ReadLibraryRuleLastEdits(ctx, rowstore.Predicate{{Column: "OI", Values: values}}, versioned)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
func libraryRuleIDs(ois []int64) []rowstore.Value {
	ids := referenceIDs(ois)
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	return values
}
