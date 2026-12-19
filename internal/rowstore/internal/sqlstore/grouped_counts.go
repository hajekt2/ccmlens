package sqlstore

import (
	"context"
	"database/sql"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) CountGroups(ctx context.Context, tableName, field string) ([]rowstore.ScalarCount, uint64, error) {
	table, err := store.table(tableName)
	if err != nil {
		return nil, 0, err
	}
	column, ok := table.Column(field)
	if !ok || column.Type.Kind == catalog.TypeBlob || column.Type.Kind == catalog.TypeMemo || column.Type.Kind == catalog.TypeUnknown {
		return nil, 0, storeErr(rowstore.ErrorUnsupported, "group count", table.Name, "registered scalar field required: %s", field)
	}
	// Qualification prevents SQLite from treating an absent double-quoted
	// identifier as a string literal. Group/order the stored value, not its
	// transport text, so numeric tie ordering and NULL groups stay unchanged.
	alias := store.config.QuoteIdentifier("grouped")
	expression := alias + "." + store.config.QuoteIdentifier(column.Name)
	query := "select " + expression + ", count(*) from " + store.config.TableName(table.Name) + " AS " + alias +
		" group by " + expression + " order by count(*) desc, " + expression
	rows, err := store.client.QueryRows(ctx, query)
	if err != nil {
		return nil, 1, store.wrapDBError("group count", table.Name, err)
	}
	defer rows.Close()
	var result []rowstore.ScalarCount
	for rows.Next() {
		var text sql.NullString
		var count int64
		if err := rows.Scan(&text, &count); err != nil {
			return nil, 1, store.wrapDBError("group count", table.Name, err)
		}
		value := rowstore.Null(catalog.TypeText)
		if text.Valid {
			value = rowstore.TextValue(text.String)
		}
		result = append(result, rowstore.ScalarCount{Value: value.WithReadText(text.String), Rows: count})
	}
	if err := rows.Err(); err != nil {
		return nil, 1, store.wrapDBError("group count", table.Name, err)
	}
	return result, 1, rows.Close()
}

var _ rowstore.GroupedCounter = (*Store)(nil)
