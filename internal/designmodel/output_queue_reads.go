package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (model *Model) OutputQueueDescription(ctx context.Context, name string, mode VersionMode) (rowstore.PhysicalRow, LoadStats, error) {
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		if oi < math.MinInt32 || oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported output queue mode %q", mode)
	}
	predicate = append(predicate, policy.approvalPredicate("OUTPUT_QUEUE", true, true)...)
	row, n, err := model.store.ReadOutputQueueDescription(ctx, predicate)
	count := 0
	if row != nil {
		count = 1
		identity := rowstore.Row{}
		for _, field := range []string{"OI", "VERSION"} {
			value := row[field]
			if value == nil {
				identity[field] = rowstore.Null("text")
			} else {
				if bytes, ok := value.([]byte); ok {
					value = string(bytes)
				}
				identity[field] = rowstore.TextValue(fmt.Sprint(value))
			}
		}
		if validation := InterpretOutputQueue(identity).ValidateIdentity(); err == nil {
			err = validation
		}
	}
	return row, LoadStats{Batches: 1, RowsRead: count, RowsReturned: count, Statements: n}, err
}

func (model *Model) OutputQueueRows(ctx context.Context, projection rowstore.Projection) ([]OutputQueueScalars, LoadStats, error) {
	rows, n, err := model.store.ReadOutputQueueProjection(ctx, projection)
	return outputQueueFacts(rows, n, err)
}
func outputQueueFacts(rows []rowstore.Row, n uint64, err error) ([]OutputQueueScalars, LoadStats, error) {
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}
	if err != nil {
		return nil, stats, err
	}
	result := make([]OutputQueueScalars, 0, len(rows))
	for _, row := range rows {
		queue := InterpretOutputQueue(row)
		if err := queue.ValidateIdentity(); err != nil {
			return nil, stats, err
		}
		result = append(result, queue)
	}
	return result, stats, nil
}
func (model *Model) OutputQueueLastEdits(ctx context.Context, ois []int64, versioned bool) ([]rowstore.PhysicalRow, LoadStats, error) {
	values := libraryRuleIDs(ois)
	if len(values) == 0 {
		return nil, LoadStats{}, nil
	}
	rows, n, err := model.store.ReadOutputQueueLastEdits(ctx, rowstore.Predicate{{Column: "OI", Values: values}}, versioned)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
