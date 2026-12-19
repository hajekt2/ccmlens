package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.FunctionReader = (*Store)(nil)

func (store *Store) ReadFunctionProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	if table != "EFUNCTION" && table != "EFUNC_ARG" && table != "COMPONENT_X_FUNC" && !strings.HasPrefix(table, "EFUNC_X_") && !strings.HasSuffix(table, "_X_FUNC") {
		return nil, 0, fmt.Errorf("unsupported FUNCTION projection %s", table)
	}
	return store.readNullableMemoProjection(ctx, table, projection)
}

// readNullableMemoProjection scans Memo as nullable driver text.
func (store *Store) readNullableMemoProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	definition, err := store.table(table)
	if err != nil {
		return nil, 0, err
	}
	// These source projections scan Memo as nullable driver text and need no
	// SQLite typeof discriminator. NULL, empty and whitespace stay distinct.
	config := store.config
	if table == "LIBRARYRULE" {
		config.ReadText = ruleReadText
	}
	config.SelectExtraColumn = func(column catalog.Column) string {
		if column.Type.Kind == catalog.TypeMemo || store.config.SelectExtraColumn == nil {
			return ""
		}
		return store.config.SelectExtraColumn(column)
	}
	config.Decode = func(column catalog.Column, raw any) (rowstore.Value, error) {
		if column.Type.Kind != catalog.TypeMemo {
			return store.config.Decode(column, raw)
		}
		var text sql.NullString
		if err := text.Scan(raw); err != nil {
			return rowstore.Value{}, err
		}
		if !text.Valid {
			return rowstore.Null(catalog.TypeMemo), nil
		}
		return rowstore.MemoValue(text.String), nil
	}
	var textFields []string
	for _, field := range projection.TextFields {
		column, ok := definition.Column(field)
		if !ok || column.Type.Kind != catalog.TypeMemo {
			textFields = append(textFields, field)
		}
	}
	projection.TextFields = textFields
	reader := &Store{client: store.client, catalog: store.catalog, config: config}
	before := store.client.QueryCount()
	view := transaction{store: reader}
	rows, _, err := view.readFieldsWhereOn(ctx, table, projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

func (store *Store) ReadFunctionDescription(ctx context.Context, predicate rowstore.Predicate) (rowstore.PhysicalRow, uint64, error) {
	table, err := store.table("EFUNCTION")
	if err != nil {
		return nil, 0, err
	}
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("FUNCTION description requires a predicate")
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

func (store *Store) ReadFunctionSelectedVersions(ctx context.Context, predicate rowstore.Predicate) ([]rowstore.Row, uint64, error) {
	return store.ReadVersionSelection(ctx, rowstore.VersionSelectionRead{Table: "EFUNCTION", Predicate: predicate, HasVersion: true, Transport: rowstore.SelectionCatalogNumeric})
}

func (store *Store) ReadFunctionLastEdits(ctx context.Context, predicate rowstore.Predicate, versioned bool) ([]rowstore.PhysicalRow, uint64, error) {
	return store.readLastEdits(ctx, "EFUNCTION", "FUNCTION", predicate, versioned, true)
}

// Family edit metadata shares one catalog-checked projection and cursor reader.
func (store *Store) readLastEdits(ctx context.Context, name, label string, predicate rowstore.Predicate, versioned, quoteOrder bool) ([]rowstore.PhysicalRow, uint64, error) {
	table, err := store.table(name)
	if err != nil {
		return nil, 0, err
	}
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("%s last-edit read requires a predicate", label)
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhere(table, predicate)
	if err != nil {
		return nil, 0, err
	}
	fields := []string{"OI"}
	if versioned {
		fields = append(fields, "VERSION")
	}
	q := store.config.QuoteIdentifier
	selects, order := make([]string, len(fields)), make([]string, len(fields))
	for i, field := range fields {
		selects[i] = q(field)
		order[i] = field
		if quoteOrder {
			order[i] = q(field)
		}
	}
	selects = append(selects, q("EDIT_LASTEDITED"))
	rows, err := store.readFamilyPhysical(ctx, table.Name, "select "+strings.Join(selects, ",")+" from "+store.config.TableName(table.Name)+" where "+where+" order by "+strings.Join(order, ","), nil, args...)
	return rows, 1, err
}

// Close the cursor before model/projection enrichment, including on one-connection profiles.
// With fields the values bind by position, which is how a read keeps its field
// names when the SELECT list cannot carry an alias; with nil fields the driver's
// own column names are used.
func (store *Store) readFamilyPhysical(ctx context.Context, table, query string, fields []string, args ...any) ([]rowstore.PhysicalRow, error) {
	return store.readFamilyPhysicalRows(ctx, table, query, fields, false, nil, args...)
}

// readFamilyPhysicalRows scans a physical projection. table names the catalog
// table whose declared bool columns the read view publishes as booleans; an
// empty table, a join that mixes tables, or a computed column keeps the
// driver's own value.
func (store *Store) readFamilyPhysicalRows(ctx context.Context, table, query string, fields []string, first bool, physicalColumns *[]string, args ...any) ([]rowstore.PhysicalRow, error) {
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := fields
	if names == nil {
		columns, err := rows.Columns()
		if err != nil {
			return nil, err
		}
		names = columns
	}
	if physicalColumns != nil {
		*physicalColumns = append([]string(nil), names...)
	}
	var result []rowstore.PhysicalRow
	for rows.Next() {
		raw, targets := make([]any, len(names)), make([]any, len(names))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		row := rowstore.PhysicalRow{}
		for i, column := range names {
			if !first {
				column = strings.ToUpper(column)
			}
			row[column] = raw[i]
			// ContentBytes makes Access project the payload under this alias,
			// because LenB rounds an odd byte count up. Count its bytes here,
			// and report a NULL payload as zero bytes as BytesOrZero does.
			if strings.EqualFold(column, "CONTENT_BYTES") {
				switch body := raw[i].(type) {
				case []byte:
					row[column] = int64(len(body))
				case string:
					row[column] = int64(len(body))
				case nil:
					row[column] = int64(0)
				}
			}
		}
		result = append(result, store.bitReadRow(table, row))
		if first {
			break
		}
	}
	return result, rows.Err()
}
