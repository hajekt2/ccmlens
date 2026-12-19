package sqlstore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadMessageLastEdits(ctx context.Context, predicate rowstore.Predicate, versioned bool) ([]rowstore.PhysicalRow, uint64, error) {
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("MESSAGE last-edit read requires a predicate")
	}
	return store.readLastEdits(ctx, "MESSAGE", "MESSAGE", predicate, versioned, false)
}

func (store *Store) ReadMessageOwnerFields(ctx context.Context, fields []string, owners []rowstore.Predicate) ([]rowstore.Row, uint64, error) {
	if len(owners) == 0 {
		return nil, 0, nil
	}
	table, err := store.table("MESSAGE")
	if err != nil {
		return nil, 0, err
	}
	var selects []string
	for _, field := range fields {
		column, ok := table.Column(field)
		if !ok || column.Type.Kind != catalog.TypeInt32 {
			return nil, 0, fmt.Errorf("invalid MESSAGE owner reference field %s", field)
		}
		selects = append(selects, "d."+store.config.QuoteIdentifier(field))
	}
	if len(selects) == 0 {
		return nil, 0, fmt.Errorf("MESSAGE owner fields must not be empty")
	}
	view := transaction{store: store}
	where, args, err := view.projectionWhere(table, rowstore.Projection{Any: owners}, 0)
	if err != nil {
		return nil, 0, err
	}
	rows, err := store.readMessageTransport(ctx, "MESSAGE", "select "+strings.Join(selects, ",")+" from "+store.config.TableName("MESSAGE")+" d where "+where, fields, args...)
	return rows, 1, err
}

func (store *Store) ReadMessageRelationProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	if table != "SECTION_X_PARA" && !strings.HasPrefix(table, "MESSAGE_X_") && !strings.HasSuffix(table, "_X_MESSAGE") {
		return nil, 0, fmt.Errorf("unsupported MESSAGE relation %s", table)
	}
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, table, projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

func (store *Store) ReadMessageDescription(ctx context.Context, predicate rowstore.Predicate) (rowstore.PhysicalRow, uint64, error) {
	table, err := store.table("MESSAGE")
	if err != nil {
		return nil, 0, err
	}
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("MESSAGE description requires a predicate")
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhere(table, predicate)
	if err != nil {
		return nil, 0, err
	}
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName("MESSAGE") + " where " + where + " order by " + store.config.QuoteIdentifier("VERSION") + " desc," + store.config.QuoteIdentifier("OI") + store.config.LimitSuffix(1)
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, 1, err
	}
	if !rows.Next() {
		return nil, 1, rows.Err()
	}
	values := make([]any, len(columns))
	targets := make([]any, len(columns))
	for i := range values {
		targets[i] = &values[i]
	}
	if err := rows.Scan(targets...); err != nil {
		return nil, 1, err
	}
	result := make(rowstore.PhysicalRow, len(columns))
	for i, name := range columns {
		result[name] = values[i]
	}
	return store.bitReadRow("MESSAGE", result), 1, rows.Err()
}

func (store *Store) ReadMessageProjection(ctx context.Context, projection rowstore.Projection, summary bool) ([]rowstore.Row, uint64, error) {
	if !summary {
		before := store.client.QueryCount()
		view := transaction{store: store}
		rows, _, err := view.readFieldsWhereOn(ctx, "MESSAGE", projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
		return rows, store.client.QueryCount() - before, err
	}
	// Summary projections transport scalar spelling.
	table, err := store.table("MESSAGE")
	if err != nil {
		return nil, 0, err
	}
	if projection.Limit < 0 || (projection.Limit == 0 && len(projection.Predicate) == 0 && len(projection.Any) == 0 && projection.Greatest == nil) {
		return nil, 0, fmt.Errorf("MESSAGE summary requires fields and a bound or predicate")
	}
	quote := store.config.QuoteIdentifier
	var selects []string
	seen := map[string]bool{}
	for _, name := range projection.Fields {
		column, ok := table.Column(name)
		if !ok || seen[name] || column.Type.Kind == catalog.TypeBlob || column.Type.Kind == catalog.TypeUnknown {
			return nil, 0, fmt.Errorf("invalid MESSAGE summary field %s", name)
		}
		seen[name] = true
		selects = append(selects, "d."+quote(name))
	}
	content := "d." + quote("CONTENT")
	present := store.dialect.Present(content)
	size, sizePayload := store.dialect.ContentBytes(content)
	supported := store.dialect.IsAccess() || store.dialect.IsSQLServer() || store.dialect.IsSQLite()
	if !supported {
		return nil, 0, fmt.Errorf("unsupported MESSAGE summary backend %s", config.NormalizeDialect(store.client.Driver(), store.config.Backend))
	}
	selects = append(selects, present, size)
	view := transaction{store: store}
	where, args, err := view.predicateWhereQualified(table, projection.Predicate, 0, "d.")
	if err != nil {
		return nil, 0, err
	}
	extra, values, err := view.projectionWhere(table, projection, len(args))
	if err != nil {
		return nil, 0, err
	}
	if extra != "" {
		if where != "" {
			where += " and "
		}
		where += extra
	}
	args = append(args, values...)
	distinct := ""
	if projection.Distinct {
		distinct = "distinct "
	}
	query := "select " + distinct + store.config.TopClause(projection.Limit) + strings.Join(selects, ",") + " from " + store.config.TableName("MESSAGE") + " d"
	if where != "" {
		query += " where " + where
	}
	var order []string
	ordered := map[string]bool{}
	for _, term := range projection.Order {
		if _, ok := table.Column(term.Column); !ok || ordered[term.Column] {
			return nil, 0, fmt.Errorf("invalid MESSAGE order column %s", term.Column)
		}
		ordered[term.Column] = true
		text := "d." + quote(term.Column)
		if term.Descending {
			text += " desc"
		}
		order = append(order, text)
	}
	if len(order) > 0 {
		query += " order by " + strings.Join(order, ",")
	}
	query += store.config.LimitSuffix(projection.Limit)
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []rowstore.Row
	fields := append(append([]string(nil), projection.Fields...), rowstore.MessageContentPresent, rowstore.MessageContentBytes)
	for rows.Next() {
		raw := make([]any, len(fields))
		targets := make([]any, len(fields))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, 1, err
		}
		row := make(rowstore.Row, len(fields))
		for i, name := range fields {
			text, valid, err := ColumnText(raw[i])
			if err != nil {
				return nil, 1, err
			}
			value := rowstore.Null(catalog.TypeText)
			switch {
			case sizePayload && name == rowstore.MessageContentBytes:
				// ContentBytes projects the payload when the backend cannot
				// report its byte count. Count its bytes here, and report a
				// NULL payload as zero bytes as BytesOrZero does.
				size := "0"
				if valid {
					size = strconv.Itoa(len(text))
				}
				value = rowstore.TextValue(size)
			case valid:
				value = rowstore.TextValue(text)
			}
			row[name] = value
		}
		// A page projection spells a catalog bit like a typed page read does.
		result = append(result, store.bitReadTextRow("MESSAGE", row))
	}
	return result, 1, rows.Err()
}
