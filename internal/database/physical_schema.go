package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SchemaClient binds inspection to one query connection. A transaction must
// create its own PhysicalSchema; it must never borrow the pool's cache.
type SchemaClient interface {
	QueryRows(context.Context, string, ...any) (*sql.Rows, error)
	Describe(context.Context, string) ([]ColumnInfo, error)
}

// PhysicalSchema binds the shared cache to connection probes.
type PhysicalSchema struct {
	*rowstore.PhysicalSchema
	client  SchemaClient
	dialect Dialect
}

func NewPhysicalSchema(client SchemaClient, dialect Dialect) *PhysicalSchema {
	s := &PhysicalSchema{client: client, dialect: dialect}
	s.PhysicalSchema = rowstore.NewPhysicalSchemaInventory(s.tableNames, func(ctx context.Context, table string) ([]string, uint64, error) {
		columns, err := client.Describe(ctx, table)
		names := make([]string, len(columns))
		for i, column := range columns {
			names[i] = column.Name
		}
		return names, 1, err
	}, func(table string) string { return strings.ToUpper(strings.TrimSpace(table)) })
	if dialect.IsAccess() {
		s.Probe = s.accessPresence
	}
	return s
}

func (s *PhysicalSchema) accessPresence(ctx context.Context, table string) (bool, uint64, error) {
	rows, err := s.client.QueryRows(ctx, "select "+s.dialect.TopClause(1)+"* from "+s.dialect.Table(table))
	if err != nil {
		return false, 1, nil
	} // On Access a failed probe reads as an absent table.
	return true, 1, rows.Close()
}

func (s *PhysicalSchema) tableNames(ctx context.Context) ([]rowstore.TableSchema, uint64, error) {
	query := `select name from sqlite_master where type in ('table','view')`
	var args []any
	if s.dialect.IsSQLServer() {
		query = fmt.Sprintf("select TABLE_NAME from INFORMATION_SCHEMA.TABLES where %s = '' or TABLE_SCHEMA = %s", s.dialect.Param(1), s.dialect.Param(2))
		args = []any{s.dialect.Schema(), s.dialect.Schema()}
	}
	rows, err := s.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var tables []rowstore.TableSchema
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, 1, err
		}
		tables = append(tables, rowstore.TableSchema{Name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	return tables, 1, nil
}

// InspectPhysicalColumns is uncached for diagnostic and transaction callers.
func InspectPhysicalColumns(ctx context.Context, client interface {
	QueryRows(context.Context, string, ...any) (*sql.Rows, error)
}, dialect Dialect, table string) ([]string, uint64, error) {
	rows, err := client.QueryRows(ctx, "select * from "+dialect.Table(table)+" where 1=0")
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, 1, err
	}
	if rows.Next() {
		return nil, 1, fmt.Errorf("physical column inspection unexpectedly returned a row")
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	if err := rows.Close(); err != nil {
		return nil, 1, err
	}
	return columns, 1, nil
}

func (s *PhysicalSchema) CountColumns(ctx context.Context, table string) (int, error) {
	if s.dialect.IsAccess() {
		rows, err := s.client.QueryRows(ctx, "select "+s.dialect.TopClause(1)+"* from "+s.dialect.Table(table))
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		columns, err := rows.Columns()
		return len(columns), err
	}
	query := `select count(*) from pragma_table_info(?)`
	args := []any{table}
	if s.dialect.IsSQLServer() {
		query = fmt.Sprintf("select count(*) from INFORMATION_SCHEMA.COLUMNS where TABLE_NAME = %s and (%s = '' or TABLE_SCHEMA = %s)", s.dialect.Param(1), s.dialect.Param(2), s.dialect.Param(3))
		args = append(args, s.dialect.Schema(), s.dialect.Schema())
	}
	rows, err := s.client.QueryRows(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return 0, err
		}
	}
	return count, rows.Err()
}
