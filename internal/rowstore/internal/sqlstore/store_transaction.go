package sqlstore

import (
	"context"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) Capabilities() rowstore.Capabilities {
	return rowstore.Capabilities{
		Backend: store.config.Backend, LOBComparison: store.config.LOBComparison, ReadBatchSize: store.config.ReadBatchSize,
		Isolation: store.config.Isolation,
	}
}

func (store *Store) Begin(ctx context.Context) (rowstore.Transaction, error) {
	dbtx, err := store.config.Begin(ctx, store.client)
	if err != nil {
		return nil, store.wrapDBError("begin", "", err)
	}
	return &transaction{store: store, dbtx: dbtx}, nil
}

func (tx *transaction) ReadByPrimaryKey(ctx context.Context, tableName string, key rowstore.Row) (rowstore.Row, error) {
	table, err := tx.store.table(tableName)
	if err != nil {
		return nil, err
	}
	if err := tx.validateKey(table, key); err != nil {
		return nil, err
	}
	where, args, err := tx.keyWhere(table, key)
	if err != nil {
		return nil, err
	}
	rows, err := tx.read(ctx, table, where, args, 2)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, storeErr(rowstore.ErrorNotFound, "read", table.Name, "primary key was not found")
	}
	if len(rows) != 1 {
		return nil, storeErr(rowstore.ErrorConstraint, "read", table.Name, "primary key selected multiple rows")
	}
	return rows[0], nil
}

func (tx *transaction) ReadWhere(ctx context.Context, tableName string, predicate rowstore.Predicate, limit int) ([]rowstore.Row, bool, error) {
	table, err := tx.store.table(tableName)
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit == math.MaxInt {
		return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "row limit must be positive and leave room for a truncation probe")
	}
	where, args, err := tx.predicateWhere(table, predicate)
	if err != nil {
		return nil, false, err
	}
	query := tx.selectQuery(table, where, limit+1, true)
	rows, err := tx.queryRows(ctx, table, query, args)
	if err != nil {
		return nil, false, err
	}
	truncated := len(rows) > limit
	if truncated {
		rows = rows[:limit]
	}
	return rows, truncated, nil
}
