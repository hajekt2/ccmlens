package sqlserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

// storeConfig is the one adapter configuration.
func storeConfig(client *database.Client, schema *catalog.Catalog, exactDateTime bool) sqlstore.Config {
	serverSchema := strings.TrimSpace(client.Schema())
	if strings.TrimSpace(serverSchema) == "" {
		serverSchema = "dbo"
	}
	dialect := client.SQLDialect()
	quoteIdentifier := dialect.QuoteIdent
	binder := valueBinder{transport: client.Driver()}
	return sqlstore.Config{
		Backend: "sqlserver",
		ListPhysicalTables: func(ctx context.Context) ([]database.TableInfo, error) {
			tables, err := client.Tables(ctx)
			if err != nil {
				return nil, err
			}
			selected := make([]database.TableInfo, 0, len(tables))
			for _, table := range tables {
				if strings.EqualFold(table.Schema, serverSchema) {
					selected = append(selected, table)
				}
			}
			return selected, nil
		},
		// Table enumeration runs on the transaction's own connection. A SQL
		// Server profile pins one connection in total, and a pool read would
		// wait for the one the transaction already holds.
		ListPhysicalTablesOn: func(ctx context.Context, query sqlstore.SchemaQuerier) ([]database.TableInfo, error) {
			statement, err := database.TablesQueryForDialect(dialect)
			if err != nil {
				return nil, err
			}
			rows, err := query.QueryRows(ctx, statement)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			selected := make([]database.TableInfo, 0, 264)
			for rows.Next() {
				var item database.TableInfo
				if err := rows.Scan(&item.Schema, &item.Name, &item.Type); err != nil {
					return nil, err
				}
				if strings.EqualFold(item.Schema, serverSchema) {
					selected = append(selected, item)
				}
			}
			return selected, rows.Err()
		},
		MaxParameters:   parameterLimit,
		LOBComparison:   false,
		Isolation:       rowstore.IsolationDriverDefault,
		ReadBatchSize:   parameterLimit,
		QuoteIdentifier: dialect.QuoteIdent,
		OrderColumn: func(column catalog.Column, expression string) string {
			if column.Type.Kind == catalog.TypeText {
				// BIN2 equals SQLite BINARY order for BMP characters only.
				// Supplementary characters can differ (UTF-16 versus UTF-8).
				return expression + " COLLATE Latin1_General_BIN2"
			}
			return expression
		},
		SelectColumn: func(column catalog.Column) string {
			name := quoteIdentifier(column.Name)
			if exactDateTime && column.Type.Kind == catalog.TypeDateTime {
				// Raw projected readers retain driver spelling at every compatibility level.
				// At compatibility level 130+, this conversion preserves DATETIME's
				// 1/300-second tick instead of accepting the driver's rounded time.Time.
				return "CONVERT(datetime2(7), " + name + ") AS " + name
			}
			return name
		},
		CatalogRowGuard: func(column catalog.Column, limit int64) (string, error) {
			name := quoteIdentifier(column.Name)
			switch column.Type.Kind {
			case catalog.TypeDateTime:
				// A selected date value column resolves through the
				// compatibility- checked exact projection below. A date in a
				// primary key reaches this guard instead, and its key
				// comparison would need a DATETIME parameter binding, which
				// this read does not support, so it is refused.
				return "", fmt.Errorf("exact catalog date transport is unavailable")
			case catalog.TypeText, catalog.TypeMemo:
				// UTF-16 can expand in UTF-8; twice DATALENGTH is conservative.
				return fmt.Sprintf("(%s IS NULL OR DATALENGTH(%s) <= %d)", name, name, limit/2), nil
			case catalog.TypeBlob:
				return fmt.Sprintf("(%s IS NULL OR DATALENGTH(%s) <= %d)", name, name, limit), nil
			default:
				return "", nil
			}
		},
		// Refuse unsupported calendars even on empty tables. The validity marker
		// below also proves compatibility in each actual fetching statement,
		// covering changes after this check and between value batches.
		CatalogRowCalendarProjection: func(ctx context.Context, columns []catalog.Column) (map[string]string, error) {
			level, err := datetimeCompatibilityLevel(ctx, client)
			if err != nil {
				// The driver's text is not a trusted diagnostic on this path, and
				// the exact-row read publishes whatever this error says.
				return nil, fmt.Errorf("SQL Server calendar compatibility could not be established")
			}
			if level < exactCalendarMinimumCompatibility {
				return nil, fmt.Errorf("SQL Server database compatibility level %d cannot preserve DATETIME precision; exact calendar reads require level %d or newer", level, exactCalendarMinimumCompatibility)
			}
			expressions := make(map[string]string, len(columns))
			for _, column := range columns {
				name := quoteIdentifier(column.Name)
				expressions[column.Name] = "CONVERT(datetime2(7), " + name + ") AS " + name
			}
			return expressions, nil
		},
		CatalogRowCalendarValidity: fmt.Sprintf("CASE WHEN (select compatibility_level from sys.databases where name = DB_NAME()) >= %d THEN 1 ELSE 0 END", exactCalendarMinimumCompatibility),
		// SQL Server TIMESTAMP is rowversion, not a calendar type. Accept only
		// the fixed-size, offset-free source family this conversion preserves.
		CatalogRowCalendarSourceTypes: []string{"DATETIME", "DATETIME2", "SMALLDATETIME", "DATE"},
		TableName:                     dialect.Table,
		Parameter:                     dialect.Param,
		TopClause:                     dialect.TopClause,
		LimitSuffix:                   dialect.LimitSuffix,
		TextMatch:                     sqlstore.ContainsMatch("upper", true, true),
		ExactMatch:                    sqlstore.ExactMatch("upper"),
		Begin: func(ctx context.Context, client *database.Client) (*database.Tx, error) {
			return client.BeginTx(ctx, nil)
		},
		Encode: encode,
		// Filter operands bind a DATETIME natively; reads keep Encode.
		EncodePredicate: binder.encodePredicate,
		Decode:          decode,
		Classify:        classifyError,
		AllowNullBool:   true,
	}
}
