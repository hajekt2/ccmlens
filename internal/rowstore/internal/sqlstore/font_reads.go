package sqlstore

import (
	"context"
	"database/sql"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadFontRunProjection(ctx context.Context, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if projection.Limit == 0 && len(projection.Predicate) == 0 && len(projection.Any) == 0 && projection.Greatest == nil {
		return nil, 0, storeErr(rowstore.ErrorUnsupported, "read", "FONT", "run projection requires a bound or filter")
	}
	// Reuse scalar validation, qualified column bindings and transport. Count
	// this call's dispatches locally, not a shared client's concurrent traffic.
	reader := projectionDispatchCounter{SchemaQuerier: store.client}
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, "FONT", projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, true, &reader)
	if err != nil {
		return nil, reader.statements, err
	}
	if err := ctx.Err(); err != nil {
		return nil, reader.statements, err
	}
	return rows, reader.statements, nil
}

type projectionDispatchCounter struct {
	SchemaQuerier
	statements uint64
}

func (reader *projectionDispatchCounter) QueryRows(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	reader.statements++
	return reader.SchemaQuerier.QueryRows(ctx, query, args...)
}
