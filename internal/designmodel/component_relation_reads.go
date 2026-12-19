package designmodel

import (
	"context"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ComponentRelationRows reads versionless owner edges, retaining duplicate
// rows, signed scalars and required-integer scan errors. These are read facts
// only. The caller retains batching and resolution order.
func (model *Model) ComponentRelationRows(ctx context.Context, table, target string, owners []int64) ([]ComponentScalarRow, LoadStats, error) {
	fields := []string{"OWNER_OI", "OI", "SEQ_NUM", target}
	values := functionIDs(owners)
	if table == "COMPONENT_X_FUNC" && len(values) == 0 {
		return nil, LoadStats{}, nil
	}
	projection := rowstore.Projection{Fields: fields, Predicate: rowstore.Predicate{{Column: "OWNER_OI", Values: values}}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "SEQ_NUM"}, {Column: "OI"}}}
	if table == "COMPONENT_X_FUNC" || table == "COMPONENT_X_RULE" {
		projection.TextFields = fields
	}
	if table == "COMPONENT_X_FUNC" {
		return model.FunctionComponentRows(ctx, projection)
	}
	if table == "COMPONENT_X_RULE" {
		rows, stats, err := model.libraryRuleProjection(ctx, table, projection)
		return componentScalarRows(rows), stats, err
	}
	rows, n, err := model.store.ReadComponentProjection(ctx, table, projection, true)
	return componentScalarRows(rows), LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}

// ComponentRelationPresence probes at most one row without loading scalars.
func (model *Model) ComponentRelationPresence(ctx context.Context, table string) (bool, LoadStats, error) {
	if table == "COMPONENT_X_FUNC" {
		return model.FunctionComponentPresence(ctx)
	}
	if table == "COMPONENT_X_RULE" {
		return model.LibraryRuleComponentPresence(ctx)
	}
	return componentPresenceStats(model.store.ReadComponentRelationPresence(ctx, table))
}

func componentPresenceStats(present bool, n uint64, err error) (bool, LoadStats, error) {
	count := 0
	if present {
		count = 1
	}
	return present, LoadStats{Batches: 1, Statements: n, RowsRead: count, RowsReturned: count}, err
}
