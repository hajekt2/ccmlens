package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ListTables(ctx context.Context) ([]rowstore.TableSchema, uint64, error) {
	tables, err := store.listPhysicalTables(ctx, store.client)
	if err != nil {
		return nil, 1, err
	}
	result := make([]rowstore.TableSchema, 0, len(tables))
	for _, table := range tables {
		result = append(result, rowstore.TableSchema{Name: strings.ToUpper(table.Name), Type: strings.ToUpper(table.Type)})
	}
	return result, 1, nil
}

func (store *Store) InspectTable(ctx context.Context, name string) (rowstore.TableSchema, uint64, error) {
	table, err := store.table(name)
	if err != nil {
		return rowstore.TableSchema{}, 0, err
	}
	columns, statements, err := database.InspectPhysicalColumns(ctx, store.client, store.dialect, table.Name)
	if err != nil {
		return rowstore.TableSchema{}, statements, err
	}

	for index := range columns {
		columns[index] = strings.ToUpper(columns[index])
	}
	return rowstore.TableSchema{Name: table.Name, Type: "TABLE", Columns: columns}, statements, nil
}

func (store *Store) listPhysicalTables(ctx context.Context, query SchemaQuerier) ([]database.TableInfo, error) {
	if store.config.ListPhysicalTablesOn != nil {
		return store.config.ListPhysicalTablesOn(ctx, query)
	}
	if store.config.ListPhysicalTables == nil {
		return nil, fmt.Errorf("adapter cannot enumerate physical relations")
	}
	return store.config.ListPhysicalTables(ctx)
}
