package sqlstore

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// catalogRowScalarAllowance is the fixed byte allowance charged to a cell whose
// stored form is bounded by its catalog type rather than by row data. It keeps
// the page bound meaningful for wide scalar rows without pretending to measure
// a driver's wire format.
const catalogRowScalarAllowance = 32

// ReadCatalogRows implements the bounded exact-row read port. It reuses the
// catalog's key, type and projection mechanics and the adapter's quoting,
// parameter and row-limit grammar; it accepts no caller SQL.
//
// The read runs as independent statements: a read-only physical closure check,
// one key probe that selects only the primary key with limit+1, then bounded
// key batches that fetch the selected columns. SQL-side guards bound both the
// probe and value projections in the fetching statement, including concurrent
// updates. Unguarded scalar expressions require compatible fixed-size physical
// types from each fetching cursor before Next. Unknown transport refuses.
func (store *Store) ReadCatalogRows(ctx context.Context, read rowstore.CatalogRowRead) (page rowstore.CatalogRowPage, resultErr error) {
	defer func() {
		if err := ctx.Err(); err != nil {
			page, resultErr = rowstore.CatalogRowPage{}, err
		}
	}()
	if err := ctx.Err(); err != nil {
		return page, err
	}
	table, err := store.table(read.Table)
	if err != nil {
		return page, err
	}
	if read.Limit <= 0 || read.Limit == math.MaxInt {
		return page, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "row limit must be positive and leave room for a truncation probe")
	}
	if read.MaxCellBytes <= 0 || read.MaxPageBytes <= 0 {
		return page, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "cell and page byte bounds are required")
	}
	columns, err := store.catalogRowProjection(table, read.Columns)
	if err != nil {
		return page, err
	}
	// A selected calendar column needs the backend's exact projection before
	// any row statement runs, so a backend that cannot preserve the stored
	// value refuses instead of fetching a driver-rounded one. A read that
	// selects no date never asks the backend about compatibility.
	calendar, statements, err := store.catalogRowCalendarExpressions(ctx, table, columns)
	if err != nil {
		return page, err
	}
	// Refuse unsupported projections even on an empty relation, before any
	// data query. A successful empty page must not imply unsupported fidelity.
	for _, column := range columns {
		if _, resolved := calendar[column.Name]; resolved {
			continue
		}
		if _, err := store.catalogRowGuard(column, read.MaxCellBytes); err != nil {
			return page, err
		}
	}
	if rowstore.CatalogRowPageOverhead(table) > read.MaxPageBytes {
		return page, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "page structure exceeds the encoded byte bound")
	}
	view := transaction{store: store}
	if err := store.catalogRowSelectorKey(table, view, read); err != nil {
		return page, catalogRowProviderError(table.Name, err)
	}
	if len(read.AfterKey) > 0 {
		if err := view.validateKey(table, read.AfterKey); err != nil {
			return page, catalogRowProviderError(table.Name, err)
		}
	}

	physical, closureStatements, err := store.catalogRowPhysicalColumns(ctx, table, calendar)
	statements += closureStatements
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return page, ctxErr
		}
		return page, err
	}
	if err := catalogRowSchemaClosure(table, physical); err != nil {
		return page, storeErr(rowstore.ErrorUnsupported, "schema", table.Name, "%s", err.Error())
	}

	where, args, err := store.catalogRowWhere(table, view, read)
	if err != nil {
		return page, catalogRowProviderError(table.Name, err)
	}
	if len(read.AfterKey) > 0 {
		cursor, cursorArgs, err := keysetAfterWhere(table, view, read.AfterKey, args)
		if err != nil {
			return page, catalogRowProviderError(table.Name, err)
		}
		args = cursorArgs
		where = combineWhere(where, cursor)
	}
	if limit := store.config.MaxParameters; limit > 0 && len(args) > limit {
		return page, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "query needs %d parameters; backend limit is %d", len(args), limit)
	}

	keys, hasMore, probeStatements, err := store.catalogRowProbe(ctx, table, view, where, args, read)
	statements += probeStatements
	if err != nil {
		return page, err
	}
	if len(keys) == 0 {
		page.HasMore, page.Statements = hasMore, statements
		return page, nil
	}

	rows, valueStatements, err := store.catalogRowValues(ctx, table, view, columns, calendar, keys, read)
	statements += valueStatements
	if err != nil {
		return page, err
	}
	page.Rows = rows
	page.HasMore = hasMore
	last := rows[len(rows)-1]
	next := make(rowstore.Row, len(table.PrimaryKey))
	for _, name := range table.PrimaryKey {
		next[name] = last[name]
	}
	page.NextAfterKey = next
	page.Statements = statements
	return page, nil
}

// catalogRowProjection validates the adapter-facing column list against the
// catalog. The model owns exclusion and redaction decisions; the adapter only
// proves the columns are catalog columns, are not duplicated, and cover the
// complete primary key the keyset cursor compares.
func (store *Store) catalogRowProjection(table catalog.Table, fields []string) ([]catalog.Column, error) {
	if len(fields) == 0 {
		return nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "at least one column is required")
	}
	result := make([]catalog.Column, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, name := range fields {
		column, ok := table.Column(name)
		if !ok {
			return nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "column %q is absent from the catalog", name)
		}
		if seen[name] {
			return nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "duplicate selected column %s", name)
		}
		if column.Type.Kind == catalog.TypeUnknown {
			return nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "column %s has an unknown catalog type", name)
		}
		seen[name] = true
		result = append(result, column)
	}
	for _, name := range table.PrimaryKey {
		if !seen[name] {
			return nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "selected columns must include primary key %s", name)
		}
	}
	return result, nil
}

// catalogRowCalendarExpressions is the exact-row read's calendar seam. When the
// backend installs the hook, it asks once per read, before any row statement
// can materialize a value, for the expressions that keep each selected calendar
// column's stored precision. A backend that refuses, or that omits a selected
// column, produces a named refusal here; the resolved expression then replaces
// the bare column in the value projection, and the fetching cursor still has to
// prove its physical type. A backend with no hook keeps bounding dates through
// its CatalogRowGuard, so it returns no expressions and asks nothing.
func (store *Store) catalogRowCalendarExpressions(ctx context.Context, table catalog.Table, columns []catalog.Column) (map[string]string, uint64, error) {
	if store.config.CatalogRowCalendarProjection == nil {
		return nil, 0, nil
	}
	var selected []catalog.Column
	for _, column := range columns {
		if column.Type.Kind == catalog.TypeDateTime {
			selected = append(selected, column)
		}
	}
	if len(selected) == 0 {
		return nil, 0, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	expressions, err := store.config.CatalogRowCalendarProjection(ctx, selected)
	statements := uint64(1)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, statements, ctxErr
	}
	if err != nil {
		return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "%s", err.Error())
	}
	for _, column := range selected {
		if expressions[column.Name] == "" {
			return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name,
				"%s has no exact calendar transport", column.Name)
		}
	}
	return expressions, statements, nil
}

// catalogRowSelectorKey validates the selector's key cells before any SQL.
func (store *Store) catalogRowSelectorKey(table catalog.Table, view transaction, read rowstore.CatalogRowRead) error {
	switch read.Selector {
	case rowstore.CatalogRowSelectKey:
		return view.validateKey(table, read.Key)
	case rowstore.CatalogRowSelectHistory:
		if len(table.PrimaryKey) != 2 || table.PrimaryKey[0] != "OI" || table.PrimaryKey[1] != "VERSION" {
			return storeErr(rowstore.ErrorUnsupported, "history", table.Name, "history selection requires a catalog primary key of exactly (OI, VERSION)")
		}
		if len(read.Key) != 1 {
			return storeErr(rowstore.ErrorUnsupported, "history", table.Name, "history selection requires exactly the OI key cell")
		}
		value, ok := read.Key["OI"]
		if !ok {
			return storeErr(rowstore.ErrorUnsupported, "history", table.Name, "history selection is missing OI")
		}
		if value.IsNull() {
			return storeErr(rowstore.ErrorConstraint, "history", table.Name, "history OI cannot be NULL")
		}
		column, _ := table.Column("OI")
		if value.Kind() != column.Type.Kind {
			return storeErr(rowstore.ErrorUnsupported, "history", table.Name, "OI expects %s, got %s", column.Type.Kind, value.Kind())
		}
		return view.validateValues(table, read.Key)
	case rowstore.CatalogRowSelectPage:
		if len(read.Key) != 0 {
			return storeErr(rowstore.ErrorUnsupported, "page", table.Name, "page selection accepts no key cells")
		}
		return nil
	default:
		return storeErr(rowstore.ErrorUnsupported, "read", table.Name, "unknown catalog row selector %q", read.Selector)
	}
}

func (store *Store) catalogRowWhere(table catalog.Table, view transaction, read rowstore.CatalogRowRead) (string, []any, error) {
	switch read.Selector {
	case rowstore.CatalogRowSelectKey:
		where, args, err := view.keyWhere(table, read.Key)
		if err != nil {
			return "", nil, err
		}
		return where, args, nil
	case rowstore.CatalogRowSelectHistory:
		encoded, err := store.config.Encode(mustColumn(table, "OI"), read.Key["OI"])
		if err != nil {
			return "", nil, catalogRowProviderError(table.Name, err)
		}
		return store.config.QuoteIdentifier("OI") + " = " + store.config.Parameter(1), []any{encoded}, nil
	default:
		return "", nil, nil
	}
}

// catalogRowPhysicalColumns reads the selected relation's physical column names
// through the read-only metadata seam. It never loads row values.
func (store *Store) catalogRowPhysicalColumns(ctx context.Context, table catalog.Table, calendar map[string]string) ([]string, uint64, error) {
	rows, err := store.client.QueryRows(ctx, "select * from "+store.config.TableName(table.Name)+" where 1=0")
	if err != nil {
		return nil, 1, catalogRowProviderError(table.Name, err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, 1, catalogRowProviderError(table.Name, err)
	}
	// Prove original source types before authorizing a calendar conversion.
	// The unconverted value-cursor companions repeat this proof after inspection.
	if len(store.config.CatalogRowCalendarSourceTypes) > 0 {
		var sources []catalogRowScalarProjection
		for index, name := range columns {
			if _, selected := calendar[strings.ToUpper(name)]; selected {
				sources = append(sources, catalogRowScalarProjection{column: mustColumn(table, strings.ToUpper(name)), position: index, physicalTypes: store.config.CatalogRowCalendarSourceTypes})
			}
		}
		if err := catalogRowScalarTransport(table.Name, rows, sources); err != nil {
			return nil, 1, err
		}
	}
	if rows.Next() {
		return nil, 1, storeErr(rowstore.ErrorUnsupported, "schema", table.Name, "physical column inspection unexpectedly returned a row")
	}
	if err := rows.Err(); err != nil {
		return nil, 1, catalogRowProviderError(table.Name, err)
	}
	result := make([]string, len(columns))
	for index, name := range columns {
		result[index] = strings.ToUpper(name)
	}
	if err := rows.Close(); err != nil {
		return nil, 1, catalogRowProviderError(table.Name, err)
	}
	return result, 1, nil
}

// catalogRowSchemaClosure compares the complete physical name set with the
// catalog's. An extra physical column refuses before any data fetch rather than
// silently omitting it; a missing one refuses as a named schema absence rather
// than returning a NULL or empty cell.
func catalogRowSchemaClosure(table catalog.Table, physical []string) error {
	present := make(map[string]bool, len(physical))
	for _, name := range physical {
		present[name] = true
	}
	for _, column := range table.Columns {
		if !present[column.Name] {
			return fmt.Errorf("physical table %s is missing catalog column %s", table.Name, column.Name)
		}
	}
	catalogNames := make(map[string]bool, len(table.Columns))
	for _, column := range table.Columns {
		catalogNames[column.Name] = true
	}
	for _, name := range physical {
		if !catalogNames[name] {
			return fmt.Errorf("physical table %s carries unregistered column %s", table.Name, name)
		}
	}
	return nil
}

// keysetAfterWhere builds the lexicographic keyset cursor for a complete
// primary key. It uses the backend's own key comparison and collation through
// bound parameters, never Go string ordering, and never OFFSET.
func keysetAfterWhere(table catalog.Table, view transaction, after rowstore.Row, args []any) (string, []any, error) {
	var alternatives []string
	for index, name := range table.PrimaryKey {
		var terms []string
		for prefix := 0; prefix < index; prefix++ {
			keyName := table.PrimaryKey[prefix]
			value, exists := after[keyName]
			if !exists || value.IsNull() {
				return "", nil, storeErr(rowstore.ErrorUnsupported, "read page key", table.Name, "page key is missing %s or has NULL", keyName)
			}
			column, _ := table.Column(keyName)
			if err := view.validateValues(table, rowstore.Row{keyName: value}); err != nil {
				return "", nil, err
			}
			encoded, err := view.store.config.Encode(column, value)
			if err != nil {
				return "", nil, view.store.wrap(rowstore.ErrorUnsupported, "read page key", table.Name, err)
			}
			args = append(args, encoded)
			terms = append(terms, view.store.config.QuoteIdentifier(keyName)+" = "+view.store.config.Parameter(len(args)))
		}
		value, exists := after[name]
		if !exists || value.IsNull() {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "read page key", table.Name, "page key is missing %s or has NULL", name)
		}
		column, _ := table.Column(name)
		if err := view.validateValues(table, rowstore.Row{name: value}); err != nil {
			return "", nil, err
		}
		encoded, err := view.store.config.Encode(column, value)
		if err != nil {
			return "", nil, view.store.wrap(rowstore.ErrorUnsupported, "read page key", table.Name, err)
		}
		args = append(args, encoded)
		terms = append(terms, view.store.config.QuoteIdentifier(name)+" > "+view.store.config.Parameter(len(args)))
		alternatives = append(alternatives, "("+strings.Join(terms, " and ")+")")
	}
	return "(" + strings.Join(alternatives, " or ") + ")", args, nil
}

func combineWhere(where, extra string) string {
	if where == "" {
		return extra
	}
	return "(" + where + ") and " + extra
}

func (store *Store) primaryKeyOrder(table catalog.Table) string {
	order := make([]string, len(table.PrimaryKey))
	for index, name := range table.PrimaryKey {
		order[index] = store.config.QuoteIdentifier(name)
	}
	return strings.Join(order, ",")
}

// catalogRowProbe selects only the primary key with limit+1 rows, so the
// truncation probe never fetches an extra LOB row.
func (store *Store) catalogRowProbe(ctx context.Context, table catalog.Table, view transaction, where string, args []any, read rowstore.CatalogRowRead) ([]rowstore.Row, bool, uint64, error) {
	limit := read.Limit
	selects := make([]string, len(table.PrimaryKey))
	var scalars []catalogRowScalarProjection
	for index, name := range table.PrimaryKey {
		column := mustColumn(table, name)
		guard, err := store.catalogRowGuard(column, read.MaxCellBytes)
		if err != nil {
			return nil, false, 0, err
		}
		selects[index] = guardedCatalogRowExpression(store.config.QuoteIdentifier(name), guard)
		if guard == "" {
			scalars = append(scalars, catalogRowScalarProjection{column: column, position: index})
		}
	}
	query := "select " + store.config.TopClause(limit+1) + strings.Join(selects, ",") + " from " + store.config.TableName(table.Name)
	if where != "" {
		query += " where " + where
	}
	query += " order by " + store.primaryKeyOrder(table) + store.config.LimitSuffix(limit+1)
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, false, 1, catalogRowProviderError(table.Name, err)
	}
	defer rows.Close()
	if err := catalogRowScalarTransport(table.Name, rows, scalars); err != nil {
		return nil, false, 1, err
	}
	result := make([]rowstore.Row, 0, limit+1)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, false, 1, err
		}
		raw := make([]any, len(table.PrimaryKey))
		targets := make([]any, len(table.PrimaryKey))
		for index := range raw {
			targets[index] = &raw[index]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, false, 1, catalogRowProviderError(table.Name, err)
		}
		key := make(rowstore.Row, len(table.PrimaryKey))
		for index, name := range table.PrimaryKey {
			if raw[index] == nil {
				return nil, false, 1, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "%s is NULL or exceeds the cell bound", name)
			}
			value, err := store.config.Decode(mustColumn(table, name), raw[index])
			if err != nil {
				return nil, false, 1, catalogRowProviderError(table.Name, err)
			}
			if err := rowstore.ValidateCatalogRowValue(value); err != nil {
				return nil, false, 1, storeErr(rowstore.ErrorUnsupported, "decode key", table.Name, "%s has invalid transport", name)
			}
			if value.IsNull() || catalogRowCellBytes(mustColumn(table, name), value) > read.MaxCellBytes {
				return nil, false, 1, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "%s is NULL or exceeds the cell bound", name)
			}
			key[name] = value
		}
		result = append(result, key)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 1, catalogRowProviderError(table.Name, err)
	}
	if err := rows.Close(); err != nil {
		return nil, false, 1, catalogRowProviderError(table.Name, err)
	}
	truncated := len(result) > limit
	if truncated {
		result = result[:limit]
	}
	return result, truncated, 1, nil
}

// catalogRowValues fetches the selected columns for the probed keys in bounded
// batches. Composite keys stay paired inside a batch, and a batch never
// advances past a probed row the page must return.
func (store *Store) catalogRowValues(ctx context.Context, table catalog.Table, view transaction, columns []catalog.Column, calendar map[string]string, keys []rowstore.Row, read rowstore.CatalogRowRead) ([]rowstore.Row, uint64, error) {
	stride := store.config.ReadBatchSize
	maxParameters := store.config.MaxParameters
	if maxParameters <= 0 {
		maxParameters = 2000
	}
	if perKey := maxParameters / len(table.PrimaryKey); perKey < stride {
		stride = perKey
	}
	if stride < 1 {
		return nil, 0, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "primary key needs more parameters than the backend limit")
	}
	selects := make([]string, 0, len(columns)*2)
	var guards []string
	var scalars []catalogRowScalarProjection
	// positions maps a selected column to its raw scan slot, because an adapter
	// that supplies a storage discriminator interleaves it after its column.
	positions := make([]int, len(columns))
	extra := make([]bool, len(columns))
	for index, column := range columns {
		positions[index] = len(selects)
		expression := store.config.QuoteIdentifier(column.Name)
		if store.config.SelectColumn != nil {
			expression = store.config.SelectColumn(column)
		}
		// A resolved calendar projection is a backend-built fixed-size
		// expression, so it carries no byte guard and still proves its
		// physical transport on the fetching cursor.
		exact, resolved := calendar[column.Name]
		if resolved {
			expression = exact
		}
		var guard string
		if !resolved {
			var err error
			if guard, err = store.catalogRowGuard(column, read.MaxCellBytes); err != nil {
				return nil, 0, err
			}
		}
		if guard != "" {
			guards = append(guards, guard)
		} else {
			scalars = append(scalars, catalogRowScalarProjection{column: column, position: positions[index]})
		}
		selects = append(selects, guardedCatalogRowExpression(expression, guard))
		if store.config.SelectExtraColumn != nil {
			if additional := store.config.SelectExtraColumn(column); additional != "" {
				selects = append(selects, guardedCatalogRowExpression(additional, guard))
				extra[index] = true
			}
		}
		if resolved && len(store.config.CatalogRowCalendarSourceTypes) > 0 {
			// Inspect the bare source on this exact cursor, before Next. Never
			// decode this companion: its driver calendar may already be rounded.
			scalars = append(scalars, catalogRowScalarProjection{column: column, position: len(selects), physicalTypes: store.config.CatalogRowCalendarSourceTypes})
			selects = append(selects, store.config.QuoteIdentifier(column.Name)+" AS "+store.config.QuoteIdentifier("__catalog_source_"+column.Name))
		}
	}
	validityPosition := -1
	if len(calendar) > 0 && store.config.CatalogRowCalendarValidity != "" {
		validityPosition = len(selects)
		selects = append(selects, store.config.CatalogRowCalendarValidity+" AS "+store.config.QuoteIdentifier("__catalog_calendar_valid"))
		scalars = append(scalars, catalogRowScalarProjection{column: catalog.Column{Name: "calendar compatibility", Type: catalog.LogicalType{Kind: catalog.TypeInt32}}, position: validityPosition})
	}
	projection := strings.Join(selects, ",")
	found := make(map[string]rowstore.Row, len(keys))
	order := make([]string, 0, len(keys))
	statements := uint64(0)
	pageBytes := rowstore.CatalogRowPageOverhead(table)
	if pageBytes > read.MaxPageBytes {
		return nil, 0, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "page structure exceeds the encoded byte bound")
	}
	for start := 0; start < len(keys); start += stride {
		end := min(start+stride, len(keys))
		batch := keys[start:end]
		var clauses []string
		var args []any
		if len(table.PrimaryKey) == 1 {
			name := table.PrimaryKey[0]
			column := mustColumn(table, name)
			placeholders := make([]string, len(batch))
			for index, key := range batch {
				encoded, err := store.config.Encode(column, key[name])
				if err != nil {
					return nil, statements, catalogRowProviderError(table.Name, err)
				}
				args = append(args, encoded)
				placeholders[index] = store.config.Parameter(len(args))
			}
			clauses = append(clauses, store.config.QuoteIdentifier(name)+" in ("+strings.Join(placeholders, ",")+")")
		} else {
			for _, key := range batch {
				where, keyArgs, err := view.keyWhereAt(table, key, len(args))
				if err != nil {
					return nil, statements, catalogRowProviderError(table.Name, err)
				}
				args = append(args, keyArgs...)
				clauses = append(clauses, "("+where+")")
			}
		}
		if limit := store.config.MaxParameters; limit > 0 && len(args) > limit {
			return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "query needs %d parameters; backend limit is %d", len(args), limit)
		}
		where := joinOr(clauses)
		if len(guards) > 0 {
			where = combineWhere(where, strings.Join(guards, " and "))
		}
		query := "select " + store.config.TopClause(len(batch)) + projection + " from " + store.config.TableName(table.Name) +
			" where " + where + " order by " + store.primaryKeyOrder(table) + store.config.LimitSuffix(len(batch))
		rows, err := store.client.QueryRows(ctx, query, args...)
		statements++
		if err != nil {
			return nil, statements, catalogRowProviderError(table.Name, err)
		}
		if err := catalogRowScalarTransport(table.Name, rows, scalars); err != nil {
			_ = rows.Close()
			return nil, statements, err
		}
		for rows.Next() {
			if err := ctx.Err(); err != nil {
				_ = rows.Close()
				return nil, statements, err
			}
			raw := make([]any, len(selects))
			targets := make([]any, len(selects))
			for index := range raw {
				targets[index] = &raw[index]
			}
			if err := rows.Scan(targets...); err != nil {
				_ = rows.Close()
				return nil, statements, catalogRowProviderError(table.Name, err)
			}
			if validityPosition >= 0 {
				if valid, ok := raw[validityPosition].(int64); !ok || valid != 1 {
					_ = rows.Close()
					return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "calendar compatibility is not confirmed for the fetching statement")
				}
			}
			row := make(rowstore.Row, len(columns))
			for index, column := range columns {
				selected := raw[positions[index]]
				if extra[index] {
					selected = SelectedValue{Value: raw[positions[index]], Extra: raw[positions[index]+1]}
				}
				value, err := store.config.Decode(column, selected)
				if err != nil {
					_ = rows.Close()
					return nil, statements, catalogRowProviderError(table.Name, err)
				}
				if value.Kind() != column.Type.Kind {
					_ = rows.Close()
					return nil, statements, storeErr(rowstore.ErrorUnsupported, "decode", table.Name, "%s decoded as %s, want %s", column.Name, value.Kind(), column.Type.Kind)
				}
				if err := rowstore.ValidateCatalogRowValue(value); err != nil {
					_ = rows.Close()
					return nil, statements, storeErr(rowstore.ErrorUnsupported, "decode", table.Name, "%s has invalid transport", column.Name)
				}
				cellBytes := catalogRowCellBytes(column, value)
				if cellBytes > read.MaxCellBytes {
					_ = rows.Close()
					return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name,
						"%s exceeds the cell bound; ask for a larger explicit byte bound", column.Name)
				}
				pageBytes += rowstore.CatalogRowEncodedCellBytes(column.Name, value)
				if pageBytes > read.MaxPageBytes {
					_ = rows.Close()
					return nil, statements, storeErr(rowstore.ErrorUnsupported, "read", table.Name,
						"page exceeds the %d byte bound before %s; ask for a smaller row limit or a larger explicit byte bound", read.MaxPageBytes, column.Name)
				}
				row[column.Name] = value
			}
			token, err := primaryKeyToken(table, row)
			if err != nil {
				_ = rows.Close()
				return nil, statements, catalogRowProviderError(table.Name, err)
			}
			if _, duplicate := found[token]; duplicate {
				_ = rows.Close()
				return nil, statements, storeErr(rowstore.ErrorConstraint, "read", table.Name, "the selected key set matched a duplicate row")
			}
			found[token] = row
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, statements, catalogRowProviderError(table.Name, err)
		}
		if err := rows.Close(); err != nil {
			return nil, statements, catalogRowProviderError(table.Name, err)
		}
		for _, key := range batch {
			token, err := primaryKeyToken(table, key)
			if err != nil {
				return nil, statements, catalogRowProviderError(table.Name, err)
			}
			order = append(order, token)
		}
	}
	result := make([]rowstore.Row, 0, len(order))
	for _, token := range order {
		row, ok := found[token]
		if !ok {
			return nil, statements, storeErr(rowstore.ErrorTransient, "read", table.Name,
				"a selected key disappeared or a selected cell exceeds the byte bound (%s); retry with a smaller page or a larger explicit bound", strings.Join(read.Columns, ","))
		}
		result = append(result, row)
	}
	return result, statements, nil
}

// catalogRowCellBytes measures raw cell payload, not JSON encoding. Text and
// Memo count UTF-8 bytes, Blob counts raw bytes, and retained calendar spelling
// counts its own text on top of the scalar allowance.
func catalogRowCellBytes(column catalog.Column, value rowstore.Value) int64 {
	if value.IsNull() {
		return 0
	}
	switch column.Type.Kind {
	case catalog.TypeText:
		text, _ := value.Text()
		return int64(len(text))
	case catalog.TypeMemo:
		text, _ := value.Memo()
		return int64(len(text))
	case catalog.TypeBlob:
		data, _ := value.Blob()
		return int64(len(data))
	case catalog.TypeDateTime:
		if text, ok := value.OriginalDateTimeStorageText(); ok {
			return catalogRowScalarAllowance + int64(len(text))
		}
		return catalogRowScalarAllowance
	default:
		return catalogRowScalarAllowance
	}
}

// SQLiteCatalogRowGuard bounds even dynamically typed scalar storage. The CASE
// projection, not a separate length probe, prevents a concurrent update from
// sending an oversized value to database/sql. SQLite may read it internally;
// this bounds client materialization, not database-engine memory.
func SQLiteCatalogRowGuard(quote func(string) string) func(catalog.Column, int64) (string, error) {
	return func(column catalog.Column, limit int64) (string, error) {
		name := quote(column.Name)
		return fmt.Sprintf("(%s IS NULL OR length(cast(%s as blob)) <= %d)", name, name, limit), nil
	}
}

func (store *Store) catalogRowGuard(column catalog.Column, limit int64) (string, error) {
	if store.config.CatalogRowGuard != nil {
		guard, err := store.config.CatalogRowGuard(column, limit)
		if err != nil {
			return "", storeErr(rowstore.ErrorUnsupported, "read", "", "%s has no bounded exact transport", column.Name)
		}
		return guard, nil
	}
	switch column.Type.Kind {
	case catalog.TypeText, catalog.TypeMemo, catalog.TypeBlob:
		return "", storeErr(rowstore.ErrorUnsupported, "read", "", "%s has no bounded transport", column.Name)
	default:
		// This is only a candidate scalar fast path. The fetching cursor must
		// independently prove compatible fixed-size physical transport.
		return "", nil
	}
}

func guardedCatalogRowExpression(expression, guard string) string {
	if guard == "" {
		return expression
	}
	return "CASE WHEN " + guard + " THEN " + expression + " ELSE NULL END"
}

// Never wrap provider errors here: their messages and unwrap chains can carry
// row values. Preserve cancellation identity, but replace all other details.
func catalogRowProviderError(table string, err error) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	class := rowstore.ErrorUnsupported
	var typed *rowstore.StoreError
	if errors.As(err, &typed) {
		class = typed.Class
	}
	return storeErr(class, "read", table, "catalog row transport refused")
}

var _ rowstore.CatalogRowReader = (*Store)(nil)
