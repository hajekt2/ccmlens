package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadVersionSelection(ctx context.Context, spec rowstore.VersionSelectionRead) ([]rowstore.Row, uint64, error) {
	table, err := store.table(spec.Table)
	if err != nil {
		return nil, 0, err
	}
	if len(spec.OIs) == 0 && len(spec.Predicate) == 0 {
		return nil, 0, fmt.Errorf("version selection requires a bounded predicate")
	}
	fields := []string{"OI"}
	if spec.HasVersion {
		fields = append(fields, "VERSION")
	}
	for _, field := range fields {
		if _, ok := table.Column(field); !ok {
			return nil, 0, fmt.Errorf("%s has no %s selection column", table.Name, field)
		}
	}
	switch spec.Transport {
	case rowstore.SelectionInteger64, rowstore.SelectionCatalogNumeric, rowstore.SelectionScalarText:
	default:
		return nil, 0, fmt.Errorf("invalid selection transport %q", spec.Transport)
	}
	if spec.ExcludeNullVersion && !spec.HasVersion {
		return nil, 0, fmt.Errorf("versionless selection cannot exclude NULL versions")
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhereQualified(table, spec.Predicate, 0, "d.")
	if err != nil {
		return nil, 0, err
	}
	quote := store.config.QuoteIdentifier
	if len(spec.OIs) > 0 {
		params := make([]string, len(spec.OIs))
		for i, oi := range spec.OIs {
			params[i] = store.config.Parameter(len(args) + 1)
			args = append(args, oi)
		}
		if where != "" {
			where += " and "
		}
		where += "d." + quote("OI") + " in (" + strings.Join(params, ",") + ")"
	}
	if store.config.MaxParameters > 0 && len(args) > store.config.MaxParameters {
		return nil, 0, fmt.Errorf("version selection exceeds the adapter parameter bound")
	}
	// A qualified input and unaliased aggregate avoid Access's circular-reference
	// error. Consumers read stable result positions, never the provider's label.
	query := "select d." + quote("OI")
	if spec.HasVersion {
		query += ",max(d." + quote("VERSION") + ")"
	}
	query += " from " + store.config.TableName(table.Name) + " d where " + where + " group by d." + quote("OI")
	if spec.ExcludeNullVersion {
		query += " having max(d." + quote("VERSION") + ") is not null"
	}
	query += " order by d." + quote("OI")
	physical, err := store.readFamilyPhysical(ctx, table.Name, query, fields, args...)
	if err != nil {
		return nil, 1, err
	}
	var result []rowstore.Row
	for _, raw := range physical {
		row := rowstore.Row{}
		for _, field := range fields {
			value, err := store.selectionValue(table, field, raw[field], spec.Transport)
			if err != nil {
				return nil, 1, err
			}
			row[field] = value
		}
		result = append(result, row)
	}
	return result, 1, nil
}

func (store *Store) selectionValue(table catalog.Table, field string, raw any, transport rowstore.SelectionTransport) (rowstore.Value, error) {
	switch transport {
	case rowstore.SelectionCatalogNumeric:
		column, _ := table.Column(field)
		return store.config.Decode(column, raw)
	case rowstore.SelectionScalarText:
		value := sql.NullString{}
		if err := value.Scan(raw); err != nil {
			return rowstore.Value{}, err
		}
		if value.Valid {
			return rowstore.TextValue(value.String), nil
		}
	case rowstore.SelectionInteger64:
		value := sql.NullInt64{}
		if err := value.Scan(raw); err != nil {
			return rowstore.Value{}, err
		}
		if value.Valid {
			return rowstore.TextValue(strconv.FormatInt(value.Int64, 10)), nil
		}
	}
	return rowstore.Null(catalog.TypeText), nil
}

func (store *Store) ReadVersionNameCandidates(ctx context.Context, tableName string, names []string) ([]int64, uint64, error) {
	if len(names) == 0 {
		return nil, 0, nil
	}
	table, err := store.table(tableName)
	if err != nil {
		return nil, 0, err
	}
	for _, field := range []string{"OI", "NAME"} {
		if _, ok := table.Column(field); !ok {
			return nil, 0, fmt.Errorf("%s has no %s candidate column", table.Name, field)
		}
	}
	if store.config.MaxParameters > 0 && len(names) > store.config.MaxParameters {
		return nil, 0, fmt.Errorf("version candidates exceed the adapter parameter bound")
	}
	params, args := make([]string, len(names)), make([]any, len(names))
	for i, name := range names {
		params[i] = store.config.Parameter(i + 1)
		args[i] = name
	}
	q := store.config.QuoteIdentifier
	query := "select distinct d." + q("OI") + " from " + store.config.TableName(table.Name) + " d where d." + q("NAME") + " in (" + strings.Join(params, ",") + ") order by d." + q("OI")
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []int64
	for rows.Next() {
		var oi int64
		if err := rows.Scan(&oi); err != nil {
			return nil, 1, err
		}
		result = append(result, oi)
	}
	return result, 1, rows.Err()
}

// ReadCurrentHeaders retains the tree's nullable Int64/name transport and
// drains every history before the model chooses the first version per OI.
func (store *Store) ReadCurrentHeaders(ctx context.Context, table string, ids []int64, predicate rowstore.Predicate) ([]rowstore.CurrentHeader, uint64, error) {
	definition, err := store.table(table)
	if err != nil || len(ids) == 0 {
		return nil, 0, err
	}
	view := transaction{store: store}
	filter, args, err := view.predicateWhereQualified(definition, predicate, 0, "d.")
	if err != nil {
		return nil, 0, err
	}
	params := make([]string, len(ids))
	for i, oi := range ids {
		params[i] = store.config.Parameter(len(args) + 1)
		args = append(args, oi)
	}
	q := store.config.QuoteIdentifier
	where := "d." + q("OI") + " in (" + strings.Join(params, ", ") + ")"
	if filter != "" {
		where = filter + " and " + where
	}
	query := "select d." + q("OI") + ", d." + q("VERSION") + ", d." + q("NAME") + " from " + store.config.TableName(table) + " d where " + where + " order by d." + q("OI") + ", d." + q("VERSION") + " desc"
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []rowstore.CurrentHeader
	for rows.Next() {
		var oi, version sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&oi, &version, &name); err != nil {
			return nil, 1, err
		}
		result = append(result, rowstore.CurrentHeader{OI: oi.Int64, Version: version.Int64, Name: name.String})
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	return result, 1, rows.Close()
}
