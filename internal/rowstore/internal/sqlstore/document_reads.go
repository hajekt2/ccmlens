package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadDocumentProjection(ctx context.Context, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, "DOCUMENT", projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

func (store *Store) ReadDocumentApplicationPlacements(ctx context.Context, oi int32) ([]rowstore.Row, uint64, error) {
	fields := []string{"SEQ_NUM", "OWNER_OI", "OWNER_VERSION"}
	projection := rowstore.Projection{Fields: fields, TextFields: fields, Predicate: rowstore.Predicate{{Column: "REF_OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}}}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}}
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, "APPL_X_DOCUMENT", fields, projection.Predicate, nil, 0, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

func documentPlacementFields(table string) ([]string, error) {
	switch table {
	case "DOCUMENT_X_SECTION":
		return []string{"SEQ_NUM", "REF_OI"}, nil
	case "DOCUMENT_X_MESSAGE":
		return []string{"SEQ_NUM", "REF_OI", "PAGEPOSITION", "PAGENUMBER", "MAXCOPIES"}, nil
	default:
		return nil, fmt.Errorf("unsupported DOCUMENT child array %s", table)
	}
}

func (store *Store) ReadDocumentPlacements(ctx context.Context, table string, oi, version int32) ([]rowstore.Row, uint64, error) {
	fields, err := documentPlacementFields(table)
	if err != nil {
		return nil, 0, err
	}
	projection := rowstore.Projection{Fields: fields, TextFields: fields, Predicate: rowstore.Predicate{
		{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}},
		{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(version)}},
	}, Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}}}
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, table, fields, projection.Predicate, nil, 0, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

// ReadDocumentPlacementsForOwners answers the placement rows of many document
// histories in one statement per batch, ordered so the caller can regroup them
// by owner and keep each owner's stored child order.
//
// A per-owner read costs one round trip per document, and the same count again
// for the second child array; on a networked SQL Server those round trips
// dominate the command's time.
func (store *Store) ReadDocumentPlacementsForOwners(ctx context.Context, table string, owners []rowstore.DocumentOwner) ([]rowstore.Row, uint64, error) {
	if _, err := documentPlacementFields(table); err != nil {
		return nil, 0, err
	}
	fields := documentPlacementBatchFields(table)
	// One owner binds two parameters, so the batch is the adapter's stride,
	// capped by its parameter limit. Access allows 255 parameters in one
	// statement, which its stride already respects.
	ownersPerStatement := store.config.ReadBatchSize
	if ownersPerStatement <= 0 {
		ownersPerStatement = 200
	}
	if max := store.config.MaxParameters; max > 0 && ownersPerStatement*2 > max {
		ownersPerStatement = max / 2
	}
	if ownersPerStatement < 1 {
		ownersPerStatement = 1
	}
	before := store.client.QueryCount()
	view := transaction{store: store}
	var result []rowstore.Row
	for start := 0; start < len(owners); start += ownersPerStatement {
		end := min(start+ownersPerStatement, len(owners))
		alternatives := make([]rowstore.Predicate, 0, end-start)
		for _, owner := range owners[start:end] {
			alternatives = append(alternatives, rowstore.Predicate{
				{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(owner.OI)}},
				{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(owner.Version)}},
			})
		}
		projection := rowstore.Projection{Fields: fields, TextFields: fields, Any: alternatives,
			Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}}
		rows, _, err := view.readFieldsWhereOn(ctx, table, fields, nil, nil, 0, projection.Order, &projection, false, store.client)
		if err != nil {
			return result, store.client.QueryCount() - before, err
		}
		result = append(result, rows...)
	}
	return result, store.client.QueryCount() - before, nil
}

// documentPlacementBatchFields adds the owner columns a per-owner read does not
// need, so a batch answer can be regrouped by the document it belongs to.
func documentPlacementBatchFields(table string) []string {
	fields, _ := documentPlacementFields(table)
	return append([]string{"OWNER_OI", "OWNER_VERSION"}, fields...)
}

func (store *Store) CountDocumentPlacements(ctx context.Context, table string, oi, version int32) (int64, uint64, error) {
	if _, err := documentPlacementFields(table); err != nil {
		return 0, 0, err
	}
	query := fmt.Sprintf("select count(*) from %s where OWNER_OI = %s and OWNER_VERSION = %s", store.config.TableName(table), store.config.Parameter(1), store.config.Parameter(2))
	rows, err := store.client.QueryRows(ctx, query, oi, version)
	if err != nil {
		return 0, 1, err
	}
	defer rows.Close()
	var count int64
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return 0, 1, err
		}
	}
	return count, 1, rows.Err()
}
