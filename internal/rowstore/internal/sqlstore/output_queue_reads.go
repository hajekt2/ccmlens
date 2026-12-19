package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.OutputQueueReader = (*Store)(nil)

func (store *Store) ReadOutputQueueProjection(ctx context.Context, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	return store.readNullableMemoProjection(ctx, "OUTPUT_QUEUE", projection)
}

func (store *Store) ReadOutputQueueDescription(ctx context.Context, predicate rowstore.Predicate) (rowstore.PhysicalRow, uint64, error) {
	table, err := store.table("OUTPUT_QUEUE")
	if err != nil {
		return nil, 0, err
	}
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("OUTPUT_QUEUE description requires a predicate")
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhere(table, predicate)
	if err != nil {
		return nil, 0, err
	}
	q := store.config.QuoteIdentifier
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName(table.Name) + " where " + where + " order by " + q("VERSION") + " desc," + q("OI") + store.config.LimitSuffix(1)
	rows, err := store.readFamilyPhysical(ctx, table.Name, query, nil, args...)
	if err != nil || len(rows) == 0 {
		return nil, 1, err
	}
	return rows[0], 1, nil
}

func (store *Store) ReadOutputQueueSelectedVersions(ctx context.Context, predicate rowstore.Predicate) ([]rowstore.Row, uint64, error) {
	return store.ReadVersionSelection(ctx, rowstore.VersionSelectionRead{Table: "OUTPUT_QUEUE", Predicate: predicate, HasVersion: true, Transport: rowstore.SelectionCatalogNumeric})
}

func (store *Store) ReadOutputQueueLastEdits(ctx context.Context, predicate rowstore.Predicate, versioned bool) ([]rowstore.PhysicalRow, uint64, error) {

	return store.readLastEdits(ctx, "OUTPUT_QUEUE", "OUTPUT_QUEUE", predicate, versioned, true)
}
