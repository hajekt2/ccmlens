// Package sqlstore holds the SQL mechanics shared by the Access and SQLite
// adapters. Backend syntax and value encoding are supplied by those adapters.
package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SchemaQuerier lets the same adapter inspection use a build-time client or
// the active transaction without borrowing another connection.
type SchemaQuerier interface {
	QueryRows(context.Context, string, ...any) (*sql.Rows, error)
}

type Config struct {
	Backend               string
	BatchPredicateCounts  bool
	TargetDescriptor      func() (rowstore.TargetDescriptor, error)
	CheckPhysicalSchema   func(context.Context, SchemaQuerier, []string) (uint64, error)
	ListPhysicalTables    func(context.Context) ([]database.TableInfo, error)
	InspectPhysicalSchema func(context.Context, SchemaQuerier) ([]rowstore.TableSchema, uint64, error)
	// LOBComparison admits a non-NULL memo or blob value in an equality
	// predicate, compared with the backend's ordinary equality grammar.
	LOBComparison     bool
	Isolation         rowstore.Isolation
	ReadBatchSize     int
	MaxParameters     int
	QuoteIdentifier   func(string) string
	SelectColumn      func(catalog.Column) string
	SelectExtraColumn func(catalog.Column) string
	TableName         func(string) string
	Parameter         func(int) string
	TopClause         func(int) string
	LimitSuffix       func(int) string
	TextMatch         func(string, string, string, bool) (string, string)
	// ExactMatch compares a whole folded value, which is how a name selects one
	// object. A backend without it cannot answer an exact-name projection.
	ExactMatch func(string, string, string, bool) (string, string)
	Begin      func(context.Context, *database.Client) (*database.Tx, error)
	Encode     func(catalog.Column, rowstore.Value) (any, error)
	// EncodePredicate optionally binds a filter operand with the backend's own
	// value encoding, so a column a backend stores by an exact parameter type is
	// filtered by that same parameter instead of the read encoding. Nil keeps
	// Encode. A backend that installs it owns every cause its predicate operand
	// can be refused for; the filter path adds no refusal of its own.
	EncodePredicate func(catalog.Column, rowstore.Value) (any, error)
	ExpectedColumn  func(catalog.Column, string) string
	// OrderColumn optionally decorates a validated, quoted ORDER BY expression.
	OrderColumn func(catalog.Column, string) string
	Decode      func(catalog.Column, any) (rowstore.Value, error)
	// ReadText is installed only on a projected reader.
	ReadText                   func(catalog.Column, any) (string, error)
	Literal                    func(catalog.Column, rowstore.Value) (string, bool)
	Classify                   func(error) rowstore.ErrorClass
	ValidateValue              func(catalog.Column, rowstore.Value) error
	AllowNullBool              bool
	DateTimePredicateSpellings bool
	// ListPhysicalTablesOn routes native metadata to the inspection connection.
	ListPhysicalTablesOn func(context.Context, SchemaQuerier) ([]database.TableInfo, error)
	// CatalogRowGuard is a SQL-side bound evaluated in the same statement as
	// the value projection. Empty requests the scalar fast path, which must
	// prove compatible fixed-size physical types on each fetching cursor.
	// Unsupported variable-size transports must return an error.
	CatalogRowGuard func(catalog.Column, int64) (string, error)
	// CatalogRowCalendarProjection supplies the SQL expressions that fetch the
	// selected calendar columns with their stored precision, and must refuse
	// when the backend cannot prove that precision. It receives every selected
	// calendar column at once, so a backend may ask the server once per read,
	// and it receives the caller context because it may query server state.
	// Its error text becomes the published refusal diagnostic, so the adapter
	// must keep it free of provider diagnostics and row values. A backend that
	// installs it owns the calendar projection: the guard is not consulted for
	// those columns, and each resolved expression still has to prove its
	// physical transport on the fetching cursor. A backend that instead bounds
	// dates through CatalogRowGuard leaves this nil.
	CatalogRowCalendarProjection func(context.Context, []catalog.Column) (map[string]string, error)
	// CatalogRowCalendarValidity is an adapter-owned SQL expression returning
	// integer 1 only when this fetching statement can preserve calendar values.
	// A failed or unknown marker refuses the entire page, including prior batches.
	CatalogRowCalendarValidity string
	// CatalogRowCalendarSourceTypes requires these physical types on both the
	// schema cursor and an unconverted companion column on every value cursor.
	// Converted-result metadata alone cannot authorize a source conversion.
	CatalogRowCalendarSourceTypes []string
	configState
}

// SelectedValue carries a column's ordinary value and an optional SQL-side
// discriminator needed to preserve storage distinctions such as empty BLOB
// versus NULL.
type SelectedValue struct {
	Value any
	Extra any
}

type Store struct {
	client  *database.Client
	catalog *catalog.Catalog
	config  Config
	dialect database.Dialect
	storeState
}

var _ rowstore.ReadStore = (*Store)(nil)

func New(client *database.Client, schema *catalog.Catalog, config Config) (*Store, error) {
	if client == nil || schema == nil {
		return nil, fmt.Errorf("SQL rowstore requires a database client and catalog")
	}
	if config.Backend == "" || config.ReadBatchSize <= 0 || config.QuoteIdentifier == nil ||
		config.TableName == nil || config.Parameter == nil || config.TopClause == nil ||
		config.LimitSuffix == nil || config.Begin == nil || config.Encode == nil ||
		config.Decode == nil || config.Classify == nil {
		return nil, fmt.Errorf("SQL rowstore adapter configuration is incomplete")
	}
	return &Store{client: client, catalog: schema, config: config,
		dialect: database.NewDialect(client.Driver(), config.Backend, client.Schema()),
	}, nil
}

type transaction struct {
	store *Store
	dbtx  *database.Tx
	done  bool
	imageState
	metadataStatements uint64
}

func (tx *transaction) Counters() rowstore.Counters {
	count := tx.dbtx.QueryCount() + tx.metadataStatements
	return rowstore.Counters{Statements: count}
}

func (tx *transaction) ReadFieldsWhere(ctx context.Context, tableName string, fields []string, predicate rowstore.Predicate, limit int, ordering ...rowstore.OrderTerm) ([]rowstore.Row, bool, error) {
	return tx.readFieldsWhere(ctx, tableName, fields, predicate, nil, limit, ordering, nil, false)
}

func (tx *transaction) ReadProjection(ctx context.Context, tableName string, projection rowstore.Projection) ([]rowstore.Row, error) {
	rows, _, err := tx.readFieldsWhere(ctx, tableName, projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false)
	return rows, err
}

func (tx *transaction) ReadScalarColumns(ctx context.Context, tableName string, fields, textFields []string) ([]rowstore.Row, error) {
	projection := rowstore.Projection{Fields: fields, TextFields: textFields}
	rows, _, err := tx.readFieldsWhere(ctx, tableName, fields, nil, nil, 0, nil, &projection, true)
	return rows, err
}

func (tx *transaction) ScanScalarColumns(ctx context.Context, tableName string, fields, textFields []string, visit func(rowstore.Row) (bool, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if visit == nil {
		return storeErr(rowstore.ErrorUnsupported, "read", tableName, "scalar scan requires a visitor")
	}
	projection := rowstore.Projection{Fields: fields, TextFields: textFields}
	_, _, err := tx.readFieldsWhereOn(ctx, tableName, fields, nil, nil, 0, nil, &projection, true, tx.dbtx, visit)
	return err
}

func (tx *transaction) readFieldsWhere(ctx context.Context, tableName string, fields []string, predicate rowstore.Predicate, after rowstore.Row, limit int, ordering []rowstore.OrderTerm, projection *rowstore.Projection, allScalars bool) ([]rowstore.Row, bool, error) {
	return tx.readFieldsWhereOn(ctx, tableName, fields, predicate, after, limit, ordering, projection, allScalars, tx.dbtx)
}

// Projected pooled reads reuse the catalog validation/SQL/transport path but do
// not introduce a transaction into a single-statement read.
func (tx *transaction) readFieldsWhereOn(ctx context.Context, tableName string, fields []string, predicate rowstore.Predicate, after rowstore.Row, limit int, ordering []rowstore.OrderTerm, projection *rowstore.Projection, allScalars bool, reader SchemaQuerier, visitors ...func(rowstore.Row) (bool, error)) ([]rowstore.Row, bool, error) {
	table, err := tx.store.table(tableName)
	if err != nil {
		return nil, false, err
	}
	filtered := len(predicate) > 0 || (projection != nil && (len(projection.Any) > 0 || projection.Greatest != nil))
	if limit < 0 || limit == math.MaxInt || (!allScalars && limit == 0 && !filtered) {
		return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "row limit must be positive, or zero for a filtered history")
	}
	fetchLimit := 0
	if limit > 0 {
		fetchLimit = limit + 1
		if projection != nil {
			// A projection caller owns its own page probe: object discovery asks
			// for one row past the page and variable search asks for one identity
			// past the page. Fetch exactly what they asked for.
			fetchLimit = limit
		}
	}
	if len(fields) == 0 {
		return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "at least one field is required")
	}
	// Transport text is not a complete stored row. Do not fetch an adapter's
	// extra type discriminator when this projection bypasses Decode.
	transportFields := map[string]bool{}
	if projection != nil {
		for _, name := range projection.TextFields {
			transportFields[name] = true
		}
	}
	columns := make([]catalog.Column, len(fields))
	selects := make([]string, 0, len(fields)*2)
	seen := map[string]bool{}
	for i, name := range fields {
		column, ok := table.Column(name)
		if !ok || seen[name] {
			return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "unknown or duplicate field %s", name)
		}
		if allScalars && (column.Type.Kind == catalog.TypeBlob || column.Type.Kind == catalog.TypeMemo || column.Type.Kind == catalog.TypeUnknown) {
			return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "scalar inventory cannot read %s", name)
		}
		seen[name], columns[i] = true, column
		expression := tx.store.config.QuoteIdentifier(name)
		if allScalars {
			expression = "d." + expression
		} else if tx.store.config.Backend == "sqlite" {
			// Missing quoted columns must fail, not become SQLite text literals.
			qualifier := tx.store.config.TableName(table.Name) + "."
			if projection != nil {
				qualifier = "d."
			}
			expression = qualifier + expression
		}
		if tx.store.config.SelectColumn != nil {
			expression = tx.store.config.SelectColumn(column)
		}
		selects = append(selects, expression)
		if !transportFields[column.Name] && tx.store.config.SelectExtraColumn != nil {
			if extra := tx.store.config.SelectExtraColumn(column); extra != "" {
				selects = append(selects, extra)
			}
		}
	}
	textFields := map[string]bool{}
	if projection != nil {
		for _, name := range projection.TextFields {
			column, ok := table.Column(name)
			if !ok || !seen[name] || textFields[name] || column.Type.Kind == catalog.TypeBlob || column.Type.Kind == catalog.TypeUnknown {
				return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "invalid transport text field %s", name)
			}
			textFields[name] = true
		}
	}
	qualifier := ""
	if projection != nil && (len(projection.Any) > 0 || len(projection.NonNull) > 0) {
		qualifier = "d."
	}
	where, args, err := tx.predicateWhereQualified(table, predicate, 0, qualifier)
	if err != nil {
		return nil, false, err
	}
	if projection != nil {
		extra, extraArgs, err := tx.projectionWhere(table, *projection, len(args))
		if err != nil {
			return nil, false, err
		}
		if extra != "" {
			if where != "" {
				where += " and "
			}
			where += extra
		}
		args = append(args, extraArgs...)
	}
	if len(after) > 0 {
		if len(after) != len(table.PrimaryKey) {
			return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "page key must contain every primary-key column")
		}
		var alternatives []string
		for index, name := range table.PrimaryKey {
			var terms []string
			for prefix := 0; prefix < index; prefix++ {
				keyName := table.PrimaryKey[prefix]
				value, exists := after[keyName]
				if !exists || value.IsNull() {
					return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "page key is missing %s or has NULL", keyName)
				}
				column, _ := table.Column(keyName)
				if err := tx.validateValues(table, rowstore.Row{keyName: value}); err != nil {
					return nil, false, err
				}
				encoded, err := tx.store.config.Encode(column, value)
				if err != nil {
					return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "read page key", table.Name, err)
				}
				args = append(args, encoded)
				terms = append(terms, tx.store.config.QuoteIdentifier(keyName)+" = "+tx.store.config.Parameter(len(args)))
			}
			value, exists := after[name]
			if !exists || value.IsNull() {
				return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "page key is missing %s or has NULL", name)
			}
			column, _ := table.Column(name)
			if err := tx.validateValues(table, rowstore.Row{name: value}); err != nil {
				return nil, false, err
			}
			encoded, err := tx.store.config.Encode(column, value)
			if err != nil {
				return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "read page key", table.Name, err)
			}
			args = append(args, encoded)
			terms = append(terms, tx.store.config.QuoteIdentifier(name)+" > "+tx.store.config.Parameter(len(args)))
			alternatives = append(alternatives, "("+strings.Join(terms, " and ")+")")
		}
		cursor := "(" + strings.Join(alternatives, " or ") + ")"
		if where == "" {
			where = cursor
		} else {
			where = "(" + where + ") and " + cursor
		}
	}
	distinct := ""
	if projection != nil && projection.Distinct {
		distinct = "distinct "
	}
	query := "select " + distinct + tx.store.config.TopClause(fetchLimit) + strings.Join(selects, ",") + " from " + tx.store.config.TableName(table.Name)
	if projection != nil {
		query += " d"
	}
	if where != "" {
		query += " where " + where
	}
	if len(ordering) == 0 {
		for _, name := range table.PrimaryKey {
			ordering = append(ordering, rowstore.OrderTerm{Column: name})
		}
	}
	order := make([]string, len(ordering))
	ordered := map[string]bool{}
	for i, term := range ordering {
		column, exists := table.Column(term.Column)
		if !exists || ordered[term.Column] {
			return nil, false, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "unknown or duplicate order column %s", term.Column)
		}
		ordered[term.Column] = true
		order[i] = tx.store.config.QuoteIdentifier(term.Column)
		if tx.store.config.OrderColumn != nil {
			order[i] = tx.store.config.OrderColumn(column, order[i])
		}
		if term.Descending {
			order[i] += " desc"
		}
	}
	query += " order by " + strings.Join(order, ",") + tx.store.config.LimitSuffix(fetchLimit)
	if err := tx.ensureOpen("query"); err != nil {
		return nil, false, err
	}
	rows, err := reader.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, false, tx.store.wrapDBError("query", table.Name, err)
	}
	defer rows.Close()
	selectedCount := len(columns)
	if tx.store.config.SelectExtraColumn != nil {
		for _, column := range columns {
			if !transportFields[column.Name] && tx.store.config.SelectExtraColumn(column) != "" {
				selectedCount++
			}
		}
	}
	result := make([]rowstore.Row, 0)
	truncated := false
	for rows.Next() {
		if limit > 0 && len(result) == limit {
			// The extra row proves truncation, not part of the selected view.
			// Do not let a malformed unselected duplicate hide a valid header.
			truncated = true
			continue
		}
		raw, targets := make([]any, selectedCount), make([]any, selectedCount)
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, err)
		}
		row := make(rowstore.Row, len(fields))
		selectedIndex := 0
		for _, column := range columns {
			selected := raw[selectedIndex]
			selectedIndex++
			if !transportFields[column.Name] && tx.store.config.SelectExtraColumn != nil && tx.store.config.SelectExtraColumn(column) != "" {
				selected = SelectedValue{Value: selected, Extra: raw[selectedIndex]}
				selectedIndex++
			}
			var value rowstore.Value
			var err error
			if textFields[column.Name] {
				source := selected
				if pair, ok := source.(SelectedValue); ok {
					source = pair.Value
				}
				text, valid, scanErr := ColumnText(source)
				err = scanErr
				value = rowstore.Null(catalog.TypeText)
				if valid {
					value = rowstore.TextValue(text)
				}
			} else {
				value, err = tx.store.config.Decode(column, selected)
			}
			if err != nil {
				return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, fmt.Errorf("%s: %w", column.Name, err))
			}
			if column.Type.Kind == catalog.TypeDateTime && !value.IsNull() {
				source := selected
				if pair, ok := selected.(SelectedValue); ok {
					source = pair.Value
				}
				var text sql.NullString
				if err := text.Scan(source); err != nil {
					return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, err)
				}
				value = value.WithDateTimeText(text.String)
			}
			presentation := selected
			if pair, ok := selected.(SelectedValue); ok {
				presentation = pair.Value
			}
			text := projectedReadText(presentation)
			if tx.store.config.ReadText != nil {
				text, err = tx.store.config.ReadText(column, presentation)
				if err != nil {
					return nil, false, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, err)
				}
			}
			if column.Type.Kind == catalog.TypeBool {
				// A catalog bit publishes its logical boolean, so the read view does
				// not depend on the driver that stored it. A text-transported bit
				// carries the published spelling as its text too, so no reader can
				// reach the driver's code through Value.Text.
				text = bitPublishedText(value, text)
				if _, ok := value.Text(); ok {
					value = rowstore.TextValue(text)
				}
			}
			row[column.Name] = value.WithReadText(text)
		}
		if len(visitors) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			more, err := visitors[0](row)
			if err != nil {
				return nil, false, err
			}
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
			if !more {
				return nil, false, rows.Close()
			}
		} else {
			result = append(result, row)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, tx.store.wrapDBError("query", table.Name, err)
	}
	if len(visitors) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		return result, truncated, rows.Close()
	}
	// Other reads return here.
	return result, truncated, nil
}

// bitPublishedText decides the published spelling of a catalog bit. The decoded
// logical value wins; a projection that asked for text transport of the column
// states the driver's own code instead, and that code carries the same boolean.
// A value outside the bit domain keeps the driver's spelling for the caller to
// judge.
func bitPublishedText(value rowstore.Value, driverText string) string {
	if state, ok := value.Bool(); ok {
		return rowstore.BoolText(state)
	}
	if state, ok := rowstore.BitState(driverText); ok {
		return rowstore.BoolText(state)
	}
	return driverText
}

// projectedReadText keeps the object views' scalar spelling. In particular,
// Boolean codes retain driver spelling and native dates display wall-clock
// seconds, while text dates retain their stored spelling.
func projectedReadText(raw any) string {
	var text string
	switch value := raw.(type) {
	case nil:
	case []byte:
		text = string(value)
	case time.Time:
		text = value.Format("2006-01-02 15:04:05")
	default:
		text = fmt.Sprint(value)
	}
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

func (tx *transaction) CountWhere(ctx context.Context, tableName string, predicate rowstore.Predicate) (int64, error) {
	if err := tx.ensureOpen("count"); err != nil {
		return 0, err
	}
	table, err := tx.store.table(tableName)
	if err != nil {
		return 0, err
	}
	where, args, err := tx.predicateWhere(table, predicate)
	if err != nil {
		return 0, err
	}
	query := "select count(*) from " + tx.store.config.TableName(table.Name)
	if where != "" {
		query += " where " + where
	}
	rows, err := tx.dbtx.QueryRows(ctx, query, args...)
	if err != nil {
		return 0, tx.store.wrapDBError("count", table.Name, err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, tx.store.wrapDBError("count", table.Name, err)
		}
		return 0, storeErr(rowstore.ErrorUnclassified, "count", table.Name, "COUNT query returned no row")
	}
	var count int64
	if err := rows.Scan(&count); err != nil {
		return 0, tx.store.wrapDBError("count", table.Name, err)
	}
	if rows.Next() {
		return 0, storeErr(rowstore.ErrorConstraint, "count", table.Name, "COUNT query returned multiple rows")
	}
	if err := rows.Err(); err != nil {
		return 0, tx.store.wrapDBError("count", table.Name, err)
	}
	return count, nil
}

func (tx *transaction) Rollback() error {
	if err := tx.ensureOpen("rollback"); err != nil {
		return err
	}
	tx.done = true
	return tx.store.wrapDBError("rollback", "", tx.dbtx.Rollback())
}

func (tx *transaction) ensureOpen(op string) error {
	if tx.done {
		return storeErr(rowstore.ErrorUnsupported, op, "", "transaction is already complete")
	}
	return nil
}

func (tx *transaction) validateKey(table catalog.Table, key rowstore.Row) error {
	if len(key) != len(table.PrimaryKey) {
		return storeErr(rowstore.ErrorUnsupported, "key", table.Name, "primary key must contain exactly %d column(s)", len(table.PrimaryKey))
	}
	for _, name := range table.PrimaryKey {
		value, ok := key[name]
		if !ok {
			return storeErr(rowstore.ErrorUnsupported, "key", table.Name, "primary key column %s is missing", name)
		}
		if value.IsNull() {
			return storeErr(rowstore.ErrorConstraint, "key", table.Name, "primary key %s cannot be NULL", name)
		}
	}
	return tx.validateValues(table, key)
}

func (tx *transaction) validateValues(table catalog.Table, values rowstore.Row) error {
	for name, value := range values {
		column, ok := table.Column(name)
		if !ok {
			return storeErr(rowstore.ErrorUnsupported, "value", table.Name, "column %q is absent from the catalog", name)
		}
		if err := tx.validatePredicateValue(table, column, value); err != nil {
			return err
		}
		if text, ok := value.Text(); ok && column.Type.Length > 0 && len(utf16.Encode([]rune(text))) > column.Type.Length {
			return storeErr(rowstore.ErrorConstraint, "value", table.Name, "%s exceeds Text(%d)", name, column.Type.Length)
		}
	}
	return nil
}

// validatePredicateValue checks representation and binding safety, not storage
// width. An equality/IN operand may be longer than any stored column value.
// Keep backend type/NULL policies identical to stored values, but never truncate
// the caller's text or require a comparison operand to fit Text(n).
func (tx *transaction) validatePredicateValue(table catalog.Table, column catalog.Column, value rowstore.Value) error {
	name := column.Name
	if value.Kind() != column.Type.Kind {
		return storeErr(rowstore.ErrorUnsupported, "value", table.Name, "%s expects %s, got %s", name, column.Type.Kind, value.Kind())
	}
	if err := validateIntegerRange(value); err != nil {
		return tx.store.wrap(rowstore.ErrorConstraint, "value", table.Name, fmt.Errorf("%s: %w", name, err))
	}
	if err := validateRepresentation(value, column); err != nil {
		class := rowstore.ErrorUnsupported
		if value.Kind() == catalog.TypeDateTime {
			class = rowstore.ErrorConstraint
		}
		return tx.store.wrap(class, "value", table.Name, fmt.Errorf("%s: %w", name, err))
	}
	if value.IsNull() {
		if column.Type.Kind == catalog.TypeBool {
			if tx.store.config.AllowNullBool {
				return nil
			}
			return storeErr(rowstore.ErrorConstraint, "value", table.Name, "%s does not allow NULL Bool values", name)
		}
		if column.AccessNullable != nil && !*column.AccessNullable {
			return storeErr(rowstore.ErrorConstraint, "value", table.Name, "%s does not allow NULL", name)
		}
		return nil
	}
	if tx.store.config.ValidateValue != nil {
		if err := tx.store.config.ValidateValue(column, value); err != nil {
			return tx.store.wrap(rowstore.ErrorConstraint, "value", table.Name, fmt.Errorf("%s: %w", name, err))
		}
	}
	if column.Type.Kind == catalog.TypeText || column.Type.Kind == catalog.TypeMemo {
		var text string
		if column.Type.Kind == catalog.TypeText {
			text, _ = value.Text()
		} else {
			text, _ = value.Memo()
		}
		if !utf8.ValidString(text) {
			return storeErr(rowstore.ErrorConstraint, "value", table.Name, "%s is not valid UTF-8 text", name)
		}
	}
	if _, err := tx.store.config.Encode(column, value); err != nil {
		return tx.store.wrap(rowstore.ErrorUnsupported, "value", table.Name, fmt.Errorf("%s: %w", name, err))
	}
	return nil
}

func validateRepresentation(value rowstore.Value, column catalog.Column) error {
	if value.IsNull() {
		return nil
	}
	switch value.Kind() {
	case catalog.TypeBool:
		if _, ok := value.Bool(); !ok {
			return fmt.Errorf("invalid Bool value")
		}
	case catalog.TypeByte:
		if _, ok := value.Byte(); !ok {
			return fmt.Errorf("invalid Byte value")
		}
	case catalog.TypeInt16:
		if _, ok := value.Int16(); !ok {
			return fmt.Errorf("invalid Int16 value")
		}
	case catalog.TypeInt32:
		if _, ok := value.Int32(); !ok {
			return fmt.Errorf("invalid Int32 value")
		}
	case catalog.TypeReal:
		number, ok := value.Real()
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("invalid Real value")
		}
	case catalog.TypeDateTime:
		stamp, ok := value.DateTime()
		if !ok {
			return fmt.Errorf("invalid DateTime value")
		}
		return stamp.Validate()
	case catalog.TypeText:
		if _, ok := value.Text(); !ok {
			return fmt.Errorf("invalid Text value")
		}
	case catalog.TypeMemo:
		if _, ok := value.Memo(); !ok {
			return fmt.Errorf("invalid Memo value")
		}
	case catalog.TypeBlob:
		if _, ok := value.Blob(); !ok {
			return fmt.Errorf("invalid Blob value")
		}
	default:
		return fmt.Errorf("unsupported kind %q", column.Type.Kind)
	}
	return nil
}

func (tx *transaction) keyWhere(table catalog.Table, key rowstore.Row) (string, []any, error) {
	return tx.keyWhereAt(table, key, 0)
}

func (tx *transaction) keyWhereAt(table catalog.Table, key rowstore.Row, parameterOffset int) (string, []any, error) {
	parts := make([]string, 0, len(table.PrimaryKey))
	args := make([]any, 0, len(table.PrimaryKey))
	for _, name := range table.PrimaryKey {
		value := key[name]
		if value.IsNull() {
			return "", nil, storeErr(rowstore.ErrorConstraint, "key", table.Name, "primary key %s cannot be NULL", name)
		}
		column, _ := table.Column(name)
		encoded, err := tx.store.config.Encode(column, value)
		if err != nil {
			return "", nil, tx.store.wrap(rowstore.ErrorUnsupported, "key", table.Name, err)
		}
		if literal, ok := tx.literal(column, value); ok {
			parts = append(parts, tx.store.config.QuoteIdentifier(name)+" = "+literal)
		} else {
			args = append(args, encoded)
			parts = append(parts, tx.store.config.QuoteIdentifier(name)+" = "+tx.store.config.Parameter(parameterOffset+len(args)))
		}
	}
	return strings.Join(parts, " and "), args, nil
}

func joinOr(clauses []string) string {
	if len(clauses) == 0 {
		return ""
	}
	if len(clauses) == 1 {
		return clauses[0]
	}
	middle := len(clauses) / 2
	return "(" + joinOr(clauses[:middle]) + " or " + joinOr(clauses[middle:]) + ")"
}

func (tx *transaction) predicateWhere(table catalog.Table, predicate rowstore.Predicate) (string, []any, error) {
	where, args, err := tx.predicateWhereFrom(table, predicate, 0)
	if err != nil {
		return "", nil, err
	}
	if limit := tx.store.config.MaxParameters; limit > 0 && len(args) > limit {
		return "", nil, storeErr(rowstore.ErrorUnsupported, "predicate", table.Name,
			"query needs %d parameters; backend limit is %d", len(args), limit)
	}
	return where, args, nil
}

func (tx *transaction) predicateWhereFrom(table catalog.Table, predicate rowstore.Predicate, parameterOffset int) (string, []any, error) {
	return tx.predicateWhereQualified(table, predicate, parameterOffset, "")
}

// Projection aliases prevent SQLite's quoted-missing-column string fallback.
// Other predicates keep the unqualified grammar.
func (tx *transaction) predicateWhereQualified(table catalog.Table, predicate rowstore.Predicate, parameterOffset int, qualifier string) (string, []any, error) {
	parts := make([]string, 0, len(predicate))
	args := make([]any, 0)
	encode := tx.store.config.EncodePredicate
	if encode == nil {
		encode = tx.store.config.Encode
	}
	for _, term := range predicate {
		column, ok := table.Column(term.Column)
		if !ok {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "column %q is absent from the catalog", term.Column)
		}
		if len(term.Values) == 0 {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "IN list for %s is empty", term.Column)
		}
		name := qualifier + tx.store.config.QuoteIdentifier(term.Column)
		var placeholders []string
		containsNull := false
		for _, value := range term.Values {
			if err := tx.validatePredicateValue(table, column, value); err != nil {
				return "", nil, err
			}
			if value.IsNull() {
				containsNull = true
				continue
			}
			if !tx.store.config.LOBComparison &&
				(column.Type.Kind == catalog.TypeMemo || column.Type.Kind == catalog.TypeBlob) {
				return "", nil, storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "%s cannot be compared by this backend", term.Column)
			}
			encoded, err := encode(column, value)
			if err != nil {
				return "", nil, tx.store.wrap(rowstore.ErrorUnsupported, "predicate", table.Name, err)
			}
			encodings := []any{encoded}
			if tx.store.config.DateTimePredicateSpellings && column.Type.Kind == catalog.TypeDateTime {
				stamp, _ := value.DateTime()
				legacy := strings.Replace(stamp.String(), "T", " ", 1)
				if legacy != encoded {
					encodings = append(encodings, legacy)
				}
			}
			for _, encodedValue := range encodings {
				if literal, ok := tx.literal(column, value); ok {
					placeholders = append(placeholders, literal)
				} else {
					args = append(args, encodedValue)
					placeholders = append(placeholders, tx.store.config.Parameter(parameterOffset+len(args)))
				}
			}
		}
		expression, err := tx.termExpression(table, name, term, placeholders, containsNull)
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, expression)
	}
	return strings.Join(parts, " and "), args, nil
}

// termExpression renders one term's comparison. An equality list that names NULL
// keeps the `is null` alternative that makes a stored NULL a member of the list; a
// not-equal or at-least term states one comparison and refuses a NULL value, since
// neither `<> null` nor `>= null` is a value a caller can name.
func (tx *transaction) termExpression(table catalog.Table, name string, term rowstore.Term, placeholders []string, containsNull bool) (string, error) {
	switch term.Comparison {
	case rowstore.MatchEqual:
		var expression string
		switch len(placeholders) {
		case 0:
			expression = name + " is null"
		case 1:
			expression = name + " = " + placeholders[0]
		default:
			expression = name + " in (" + strings.Join(placeholders, ",") + ")"
		}
		if containsNull && len(placeholders) > 0 {
			expression = "(" + expression + " or " + name + " is null)"
		}
		return expression, nil
	case rowstore.MatchAtLeast:
		if len(placeholders) != 1 || containsNull {
			return "", storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "%s at_least term needs one comparable value", term.Column)
		}
		return name + " >= " + placeholders[0], nil
	case rowstore.MatchNotEqual:
		if containsNull {
			return "", storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "%s not_equal term names a NULL value", term.Column)
		}
		if len(placeholders) == 1 {
			return "(" + name + " is null or " + name + " <> " + placeholders[0] + ")", nil
		}
		return "(" + name + " is null or " + name + " not in (" + strings.Join(placeholders, ",") + "))", nil
	}
	return "", storeErr(rowstore.ErrorUnsupported, "predicate", table.Name, "comparison %q of %s is not one this port states", term.Comparison, term.Column)
}

func validateIntegerRange(value rowstore.Value) error {
	if value.IsNull() {
		return nil
	}
	switch value.Kind() {
	case catalog.TypeByte:
		if _, ok := value.Byte(); !ok {
			return fmt.Errorf("Byte value is outside 0..255")
		}
	case catalog.TypeInt16:
		if _, ok := value.Int16(); !ok {
			return fmt.Errorf("Int16 value is outside the signed 16-bit range")
		}
	case catalog.TypeInt32:
		if _, ok := value.Int32(); !ok {
			return fmt.Errorf("Int32 value is outside the signed 32-bit range")
		}
	}
	return nil
}

func (tx *transaction) literal(column catalog.Column, value rowstore.Value) (string, bool) {
	if tx.store.config.Literal == nil {
		return "", false
	}
	return tx.store.config.Literal(column, value)
}

func (tx *transaction) read(ctx context.Context, table catalog.Table, where string, args []any, limit int) ([]rowstore.Row, error) {
	query := tx.selectQuery(table, where, limit, false)
	return tx.queryRows(ctx, table, query, args)
}

func (tx *transaction) selectQuery(table catalog.Table, where string, limit int, orderByPrimaryKey bool) string {
	query := "select " + tx.store.config.TopClause(limit) + selectColumns(tx.store, table) +
		" from " + tx.store.config.TableName(table.Name)
	if where != "" {
		query += " where " + where
	}
	if orderByPrimaryKey {
		order := make([]string, len(table.PrimaryKey))
		for i, name := range table.PrimaryKey {
			order[i] = tx.store.config.QuoteIdentifier(name)
		}
		query += " order by " + strings.Join(order, ",")
	}
	return query + tx.store.config.LimitSuffix(limit)
}

func (tx *transaction) queryRows(ctx context.Context, table catalog.Table, query string, args []any) ([]rowstore.Row, error) {
	if err := tx.ensureOpen("query"); err != nil {
		return nil, err
	}
	rows, err := tx.dbtx.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, tx.store.wrapDBError("query", table.Name, err)
	}
	selectedCount := len(table.Columns)
	if tx.store.config.SelectExtraColumn != nil {
		for _, column := range table.Columns {
			if tx.store.config.SelectExtraColumn(column) != "" {
				selectedCount++
			}
		}
	}
	result := make([]rowstore.Row, 0)
	for rows.Next() {
		raw := make([]any, selectedCount)
		targets := make([]any, len(raw))
		for i := range raw {
			targets[i] = &raw[i]
		}
		if err := rows.Scan(targets...); err != nil {
			_ = rows.Close()
			return nil, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, err)
		}
		row := make(rowstore.Row, len(table.Columns))
		selectedIndex := 0
		for _, column := range table.Columns {
			selected := raw[selectedIndex]
			selectedIndex++
			if tx.store.config.SelectExtraColumn != nil && tx.store.config.SelectExtraColumn(column) != "" {
				selected = SelectedValue{Value: selected, Extra: raw[selectedIndex]}
				selectedIndex++
			}
			value, err := tx.store.config.Decode(column, selected)
			if err != nil {
				_ = rows.Close()
				return nil, tx.store.wrap(rowstore.ErrorUnsupported, "decode", table.Name, fmt.Errorf("%s: %w", column.Name, err))
			}
			row[column.Name] = value
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, tx.store.wrapDBError("query", table.Name, err)
	}
	if err := rows.Close(); err != nil {
		return nil, tx.store.wrapDBError("query", table.Name, err)
	}
	return result, nil
}

func (store *Store) wrapDBError(op, table string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return store.wrap(rowstore.ErrorNotFound, op, table, err)
	}
	return store.wrap(store.config.Classify(err), op, table, err)
}

func (store *Store) wrap(class rowstore.ErrorClass, op, table string, err error) error {
	return &rowstore.StoreError{Class: class, Op: op, Table: table, Err: err}
}

func (store *Store) table(name string) (catalog.Table, error) {
	table, ok := store.catalog.Table(name)
	if !ok {
		return catalog.Table{}, storeErr(rowstore.ErrorUnsupported, "table", name, "table is absent from the catalog")
	}
	if len(table.PrimaryKey) == 0 {
		return catalog.Table{}, storeErr(rowstore.ErrorUnsupported, "table", name, "table has no catalog primary key")
	}
	for _, column := range table.Columns {
		if column.Type.Kind == catalog.TypeUnknown {
			return catalog.Table{}, storeErr(rowstore.ErrorUnsupported, "table", name, "column %s has unknown type: %s", column.Name, column.Type.Reason)
		}
	}
	return table, nil
}

func storeErr(class rowstore.ErrorClass, op, table, format string, args ...any) error {
	return &rowstore.StoreError{Class: class, Op: op, Table: table, Err: fmt.Errorf(format, args...)}
}

func selectColumns(store *Store, table catalog.Table) string {
	columns := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		if store.config.SelectColumn == nil {
			expression := store.config.QuoteIdentifier(column.Name)
			if store.config.Backend == "sqlite" {
				// Unqualified quoted names can become string literals on SQLite.
				expression = store.config.TableName(table.Name) + "." + expression
			}
			columns = append(columns, expression)
		} else {
			columns = append(columns, store.config.SelectColumn(column))
		}
		if store.config.SelectExtraColumn != nil {
			if extra := store.config.SelectExtraColumn(column); extra != "" {
				columns = append(columns, extra)
			}
		}
	}
	return strings.Join(columns, ",")
}

func primaryKeyToken(table catalog.Table, row rowstore.Row) (string, error) {
	values := make([]any, 0, len(table.PrimaryKey))
	for _, name := range table.PrimaryKey {
		column, _ := table.Column(name)
		value, ok := row[name]
		if !ok || value.IsNull() || value.Kind() != column.Type.Kind {
			return "", fmt.Errorf("invalid primary key value for %s", name)
		}
		var raw any
		switch column.Type.Kind {
		case catalog.TypeBool:
			raw, ok = value.Bool()
		case catalog.TypeByte:
			raw, ok = value.Byte()
		case catalog.TypeInt16:
			raw, ok = value.Int16()
		case catalog.TypeInt32:
			raw, ok = value.Int32()
		case catalog.TypeReal:
			raw, ok = value.Real()
		case catalog.TypeDateTime:
			raw, ok = value.DateTime()
		case catalog.TypeText:
			raw, ok = value.Text()
		case catalog.TypeMemo:
			raw, ok = value.Memo()
		case catalog.TypeBlob:
			raw, ok = value.Blob()
		default:
			return "", fmt.Errorf("unsupported primary key kind %q", column.Type.Kind)
		}
		if !ok {
			return "", fmt.Errorf("invalid primary key value for %s", name)
		}
		values = append(values, raw)
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func mustColumn(table catalog.Table, name string) catalog.Column {
	column, _ := table.Column(name)
	return column
}
