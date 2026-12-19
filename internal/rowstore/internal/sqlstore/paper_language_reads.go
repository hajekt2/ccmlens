package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.PaperLanguageReader = (*Store)(nil)

func (store *Store) ReadPaperLanguageDescription(ctx context.Context, table, field string, value any, approved bool) (rowstore.PhysicalRow, uint64, error) {
	if table != "E_PAPERTYPE" && table != "E_LANGUAGE" {
		return nil, 0, fmt.Errorf("unsupported paper/language table %s", table)
	}
	if field != "NAME" && field != "OI" {
		return nil, 0, fmt.Errorf("unsupported paper/language lookup field %s", field)
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	// Probe the physical columns first. Missing VERSION/STATUS columns do not
	// invent a visibility rule.
	columns, err := store.client.Describe(ctx, table)
	if err != nil {
		return nil, 1, err
	}
	present := map[string]bool{}
	for _, column := range columns {
		present[strings.ToUpper(column.Name)] = true
	}
	q := store.config.QuoteIdentifier
	where := q(field) + " = " + store.config.Parameter(1)
	if approved && present["VERSION_STATUS"] {
		where += " and " + q("VERSION_STATUS") + " = " + fmt.Sprint(rowstore.ApprovedVersionStatus)
	}
	order := q("NAME")
	if present["VERSION"] {
		order = q("VERSION") + " desc"
	}
	if present["OI"] {
		order += ", " + q("OI")
	}
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName(table) + " where " + where + " order by " + order + store.config.LimitSuffix(1)
	rows, err := store.readFamilyPhysical(ctx, table, query, nil, value)
	if err != nil || len(rows) == 0 {
		return nil, 2, err
	}
	return rows[0], 2, nil
}

// ReadLocaleName drains E_LANGUAGE to check cursor errors. REGIONAL_SETTINGS
// stops at its first row.
func (store *Store) ReadLocaleName(ctx context.Context, table string, oi int64) (result rowstore.PhysicalRow, count uint64, err error) {
	if table != "REGIONAL_SETTINGS" && table != "E_LANGUAGE" {
		return nil, 0, fmt.Errorf("unsupported locale table %s", table)
	}
	definition, _ := store.catalog.Table(table)
	if _, err := store.catalogRowProjection(definition, []string{"NAME", "OI", "VERSION"}); err != nil {
		return nil, 0, err
	}
	q := store.config.QuoteIdentifier
	if table == "REGIONAL_SETTINGS" {
		q = func(column string) string { return column } // Keep regional missing-column errors; SQLite can treat quoted NAME as text.
	}
	query := "select " + store.config.TopClause(1) + q("NAME") + " from " + store.config.TableName(table) + " where " + q("OI") + " = " + store.config.Parameter(1) + " order by " + q("VERSION") + " desc" + store.config.LimitSuffix(1)
	rows, err := store.client.QueryRows(ctx, query, oi)
	if err != nil {
		return nil, 1, err
	}
	defer func() {
		if closeErr := rows.Close(); err == nil {
			err = closeErr
		}
	}()
	if !rows.Next() {
		return nil, 1, rows.Err()
	}
	var name sql.NullString
	if err := rows.Scan(&name); err != nil {
		return nil, 1, err
	}
	for table == "E_LANGUAGE" && rows.Next() {
	}
	if err := rows.Err(); table == "E_LANGUAGE" && err != nil {
		return nil, 1, err
	}
	value, err := name.Value()
	return rowstore.PhysicalRow{"NAME": value}, 1, err
}
