package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) DescribePhysicalTable(ctx context.Context, table string) ([]string, uint64, error) {
	if table == "" {
		return nil, 0, fmt.Errorf("physical table name is empty")
	}
	columns, statements, err := database.InspectPhysicalColumns(ctx, store.client, store.dialect, table)
	if err != nil {
		return nil, statements, store.wrapDBError("inspect", table, err)
	}
	return columns, statements, nil
}

func (store *Store) CountPhysicalRows(ctx context.Context, table string) (int64, uint64, error) {
	if table == "" {
		return 0, 0, fmt.Errorf("physical table name is empty")
	}
	rows, err := store.client.QueryRows(ctx, "select count(*) from "+store.config.TableName(table))
	if err != nil {
		return 0, 1, store.wrapDBError("count", table, err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, 1, err
		}
		return 0, 1, fmt.Errorf("physical row count returned no row")
	}
	var count int64
	if err := rows.Scan(&count); err != nil {
		return 0, 1, err
	}
	if rows.Next() {
		return 0, 1, fmt.Errorf("physical row count returned multiple rows")
	}
	if err := rows.Err(); err != nil {
		return 0, 1, err
	}
	return count, 1, rows.Close()
}

func (store *Store) ReadPhysicalRows(ctx context.Context, table string, fields []string, limit int) ([]rowstore.PhysicalRow, uint64, error) {
	if table == "" || limit < 0 {
		return nil, 0, fmt.Errorf("physical projection requires a table and a non-negative limit")
	}
	projection := "*"
	from := store.config.TableName(table)
	if len(fields) > 0 {
		// Qualified identifiers cannot become SQLite double-quoted string
		// literals when a requested physical column is missing.
		alias := store.config.QuoteIdentifier("physical")
		from += " AS " + alias
		quoted := make([]string, len(fields))
		for index, field := range fields {
			if field == "" {
				return nil, 0, fmt.Errorf("physical projection field is empty")
			}
			quoted[index] = alias + "." + store.config.QuoteIdentifier(field)
		}
		projection = strings.Join(quoted, ",")
	}
	query := "select " + store.config.TopClause(limit) + projection + " from " + from + store.config.LimitSuffix(limit)
	rows, err := store.client.QueryRows(ctx, query)
	if err != nil {
		return nil, 1, store.wrapDBError("read", table, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, 1, err
	}
	var result []rowstore.PhysicalRow
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for index := range values {
			targets[index] = &values[index]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, 1, err
		}
		row := make(rowstore.PhysicalRow, len(columns))
		for index, column := range columns {
			row[column] = values[index]
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	return result, 1, rows.Close()
}

var _ rowstore.PhysicalReader = (*Store)(nil)
