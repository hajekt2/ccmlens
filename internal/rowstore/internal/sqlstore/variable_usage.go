package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReadVariableLayout answers the row cap its caller supplied in spec.Limit, so a
// where-used read can take every mapping and a describe read can take its bound
// plus one probing row. A zero limit leaves the statement uncapped.
//
// Every mode names the one data-file version it selects, projected in the
// statement: the newest stored version of the file, or the approved version
// and, for a file that holds none, the newest stored version - the fallback
// every reference read applies. A mapping row belongs to the data-file version
// that stores it, so without the projection one variable would publish one
// entry per version it was ever mapped at, Archived and Trashcan ones included,
// and the row cap below could be spent on those before a current row was read.
func (store *Store) ReadVariableLayout(ctx context.Context, spec rowstore.VariableLayoutRead) ([]rowstore.Row, uint64, error) {
	if spec.Table != "DATAAREA" && spec.Table != "XMLAREA" {
		return nil, 0, fmt.Errorf("unsupported Variable layout table %s", spec.Table)
	}
	optional, err := store.variableOptionalFields(spec.Table, "area.", spec.Fields, []string{"USAGE", "FORMATTYPE", "OFFSETCOLUMN", "LENGTH", "LOGICALPATH"})
	if err != nil {
		return nil, 0, err
	}
	dataFile := store.config.TableName("EX_DATAFILE")
	newest := "select max(v.VERSION) from " + dataFile + " as v where v.OI = area.OWNER_OI"
	selected := "area.OWNER_VERSION = (" + newest + ")"
	if spec.Approved {
		status := fmt.Sprint(rowstore.ApprovedVersionStatus)
		selected = fmt.Sprintf("(area.OWNER_VERSION = (select max(v.VERSION) from %[1]s as v where v.OI = area.OWNER_OI and v.VERSION_STATUS = %[2]s) or (area.OWNER_VERSION = (%[3]s) and not exists (select 1 from %[1]s as a where a.OI = area.OWNER_OI and a.VERSION_STATUS = %[2]s)))", dataFile, status, newest)
	}
	filter := fmt.Sprintf(" and (df.OI is null or %s)", selected)
	variable := "area.VARIABLE_OI = " + store.config.Parameter(1)
	args := []any{spec.VariableOI}
	selects := "area.OWNER_OI, area.OWNER_VERSION, df.NAME, df.VERSION_STATUS, area.RECORD_NUM, area.SEQ_NUM"
	fields := []string{"OWNER_OI", "OWNER_VERSION", "NAME", "VERSION_STATUS", "RECORD_NUM", "SEQ_NUM"}
	order := "area.OWNER_OI, area.OWNER_VERSION, area.RECORD_NUM, area.SEQ_NUM"
	if len(spec.VariableOIs) > 0 {
		placeholders := make([]string, len(spec.VariableOIs))
		for index := range spec.VariableOIs {
			placeholders[index] = store.config.Parameter(index + 1)
		}
		variable = "area.VARIABLE_OI in (" + strings.Join(placeholders, ",") + ")"
		args = componentUseReferenceArgs(spec.VariableOIs)
		// A batch names many variables, so the row has to say which one it maps.
		// The one-object read already knows it, so it keeps its published columns.
		selects += ", area.VARIABLE_OI"
		fields = append(fields, "VARIABLE_OI")
		order = "area.VARIABLE_OI, " + order
	}
	// The mapping belongs to the variable even when its data-file header is
	// missing, so the presence of the joined owner is projected rather than
	// filtered: describe publishes the row, and a caller that names data files as
	// users needs to know the header is not there.
	selects += ", " + store.dialect.Present("df.OI")
	fields = append(fields, "OWNER_PRESENT")
	q := fmt.Sprintf(`select %s %s, %s
 from %s as area left join %s as df on df.OI = area.OWNER_OI and df.VERSION = area.OWNER_VERSION
 where %s%s
 order by %s%s`, store.config.TopClause(spec.Limit), selects, strings.Join(optional, ", "), store.config.TableName(spec.Table), store.config.TableName("EX_DATAFILE"), variable, filter, order, store.config.LimitSuffix(spec.Limit))
	fields = append(fields, "USAGE", "FORMATTYPE", "OFFSETCOLUMN", "LENGTH", "LOGICALPATH")
	return store.scanLegacyScalarRows(ctx, q, legacyScalarScan{fields: fields, text: fields}, args...)
}

// ReadVariableMetadata answers the row cap its caller supplied in spec.Limit for
// the same reason ReadVariableLayout does: the read feeds describe, which
// publishes a bounded list, and object where-used, which has to count every user.
func (store *Store) ReadVariableMetadata(ctx context.Context, spec rowstore.VariableMetadataRead) ([]rowstore.Row, uint64, error) {
	metaFields := []string{}
	valueFields := []string{}
	for _, field := range spec.Fields {
		switch field {
		case "NAME", "DESCRIPTION":
			metaFields = append(metaFields, field)
		case "VALUE_TEXT":
			valueFields = append(valueFields, field)
		default:
			return nil, 0, fmt.Errorf("unsupported Variable metadata field %s", field)
		}
	}
	meta, err := store.variableOptionalFields("METADATA", "m.", metaFields, []string{"NAME", "DESCRIPTION"})
	if err != nil {
		return nil, 0, err
	}
	value, err := store.variableOptionalFields("OBJECT_X_METADATA", "rel.", valueFields, []string{"VALUE_TEXT"})
	if err != nil {
		return nil, 0, err
	}
	filter, err := store.ownerApprovalFilter("rel.", spec.OwnerTables, spec.Approved)
	if err != nil {
		return nil, 0, err
	}
	q := fmt.Sprintf(`select %s rel.OWNER_TN, rel.OWNER_OI, rel.OWNER_VERSION, rel.SEQ_NUM, rel.REF_OI, %s, %s
 from %s as rel left join %s as m on m.OI = rel.REF_OI
 where rel.VALUE_VARIABLE_OI = %s%s
 order by rel.OWNER_TN, rel.OWNER_OI, rel.OWNER_VERSION, rel.SEQ_NUM, rel.REF_OI%s`, store.config.TopClause(spec.Limit), strings.Join(meta, ", "), value[0], store.config.TableName("OBJECT_X_METADATA"), store.config.TableName("METADATA"), store.config.Parameter(1), filter, store.config.LimitSuffix(spec.Limit))
	fields := []string{"OWNER_TN", "OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "NAME", "DESCRIPTION", "VALUE_TEXT"}
	return store.scanLegacyScalarRows(ctx, q, legacyScalarScan{fields: fields, text: fields}, spec.VariableOI)
}

func (store *Store) variableOptionalFields(table, alias string, fields, allowed []string) ([]string, error) {
	selected := map[string]bool{}
	schema, _ := store.catalog.Table(table)
	for _, field := range fields {
		valid := false
		for _, name := range allowed {
			if field == name {
				valid = true
			}
		}
		if _, ok := schema.Column(field); !ok || !valid || selected[field] {
			return nil, fmt.Errorf("unsupported or duplicate Variable usage field %s.%s", table, field)
		}
		selected[field] = true
	}
	expressions := make([]string, len(allowed))
	for i, field := range allowed {
		expressions[i] = "''"
		if selected[field] {
			expressions[i] = alias + store.config.QuoteIdentifier(field)
		}
	}
	return expressions, nil
}

// ReadComponentVariableProjection reads integer facts without a transaction or
// physical-schema probe.
func (store *Store) ReadComponentVariableProjection(ctx context.Context, projection rowstore.Projection, first bool) ([]rowstore.Row, uint64, error) {
	projection.TextFields = nil
	return store.readScalarProjection(ctx, "COMPONENT_X_VAR", projection, first, !first, nil, scalarProjectionScan{})
}

// ReadComponentProjection shares scalar conversion and pooled cursor handling.
func (store *Store) ReadComponentProjection(ctx context.Context, table string, projection rowstore.Projection, required bool) ([]rowstore.Row, uint64, error) {
	if table != "COMPONENT" && table != "LIBRARYCOMPONENT" && componentRelationTarget(table) == "" {
		return nil, 0, fmt.Errorf("unsupported component table %s", table)
	}
	return store.readScalarProjection(ctx, table, projection, false, required, nil, scalarProjectionScan{})
}

// ReadComponentInventory shares the payload projection's catalog checks, paired
// predicates and scan diagnostics. Current reads consume only the first row.
func (store *Store) ReadComponentInventory(ctx context.Context, owners []rowstore.ComponentInventoryOwner, current bool) ([]rowstore.Row, uint64, error) {
	projection := rowstore.Projection{Fields: []string{"0", "OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE", "STARTONLY", "RULE_OI", "MANYVAR_OI", "MANYRULE_OI", "LIBCOMP_OI", "MANYMESSAGE_OI", "DESIGNLAYER_OI", "NAMEDFLOW_OI", "MANYFUNC_OI", "MANYFIELD_OI", "MANYHYPER_OI", "MANYIROLE_OI", "CONTENT_PRESENT", "CONTENT_BYTES"}}
	projection.TextFields = append([]string{"OWNER_TN", "LANGUAGE_OI"}, projection.Fields[6:19]...)
	projection.Order = []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "OWNER_TN"}, {Column: "SEQ_NUM"}, {Column: "LANGUAGE_OI"}}
	if current {
		projection.Fields, projection.TextFields = []string{"OWNER_VERSION"}, nil
		projection.Limit = 1
		projection.Order = []rowstore.OrderTerm{{Column: "OWNER_VERSION", Descending: true}}
	}
	return store.readScalarProjection(ctx, "COMPONENT", projection, current, !current, owners, scalarProjectionScan{})
}

// Family scalar projections share catalog validation, binding and cursor
// handling. Raw fields keep driver spelling. Required and nullable integers
// reject invalid scalars. Datafile reads keep int64 keys
// and bare identifiers; source references quote OFFSET/LENGTH instead.
type scalarProjectionScan struct {
	rawFields, nullableFields []string
	metadata, quoteOffsets    bool
	dataFile                  *rowstore.DataFileRead
}

func (store *Store) readScalarProjection(ctx context.Context, name string, projection rowstore.Projection, first, required bool, owners []rowstore.ComponentInventoryOwner, scan scalarProjectionScan) ([]rowstore.Row, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if len(projection.Predicate) == 0 && len(projection.Any) == 0 && len(owners) == 0 && scan.dataFile == nil {
		return nil, 0, fmt.Errorf("component variable projection requires a key filter")
	}
	table, err := store.table(name)
	if err != nil {
		return nil, 0, err
	}
	if first && name == "COMPONENT_X_VAR" && (len(projection.Predicate) != 1 || projection.Predicate[0].Column != "OI" || len(projection.Predicate[0].Values) != 1 || len(projection.Order) != 0 || projection.Limit != 0) {
		return nil, 0, fmt.Errorf("first component variable read requires one unordered OI")
	}
	columns := make([]string, 0, len(projection.Fields))
	seen := map[string]bool{}
	contentBytesPayload := false
	for _, field := range projection.Fields {
		if owners != nil {
			expression := ""
			switch field {
			case "0":
				expression = "0"
			case "CONTENT_PRESENT":
				expression = store.dialect.Present("CONTENT")
			case "CONTENT_BYTES":
				expression, contentBytesPayload = store.dialect.ContentBytes("CONTENT")
			}
			if expression != "" {
				columns = append(columns, expression)
				continue
			}
		}
		column, known := table.Column(field)
		if !known || (!scan.metadata && column.Type.Kind != catalog.TypeInt32 && column.Type.Kind != catalog.TypeBlob && !(owners != nil && column.Type.Kind == catalog.TypeBool)) || seen[field] {
			return nil, 0, fmt.Errorf("invalid component variable scalar %s", field)
		}
		seen[field] = true
		// Bare identifiers make SQLite reject missing columns instead of
		// treating double-quoted names as strings.
		expression := field
		if scan.quoteOffsets && (field == "OFFSET" || field == "LENGTH") {
			expression = store.config.QuoteIdentifier(field)
		}
		columns = append(columns, expression)
	}
	if len(columns) == 0 {
		return nil, 0, fmt.Errorf("component variable read requires fields")
	}

	view := transaction{store: store}
	if scan.metadata {
		// Bare catalog-validated predicates keep missing-column errors on SQLite.
		config := store.config
		config.QuoteIdentifier = func(field string) string { return field }
		view.store = &Store{catalog: store.catalog, config: config}
	}
	where, args, err := view.predicateWhere(table, projection.Predicate)
	if err != nil {
		return nil, 0, err
	}
	extra, values, err := view.projectionWhere(table, projection, len(args), "")
	if extra != "" {
		if where != "" {
			where += " and "
		}
		where += extra
	}
	args = append(args, values...)
	if spec := scan.dataFile; spec != nil {
		if _, ok := table.Column(spec.OwnerColumn); !ok || len(spec.Owners) == 0 {
			return nil, 0, fmt.Errorf("invalid datafile owner key %s", spec.OwnerColumn)
		}
		params := make([]string, len(spec.Owners))
		for i, oi := range spec.Owners {
			params[i] = store.config.Parameter(i + 1)
			args = append(args, oi)
		}
		where = spec.OwnerColumn + " in (" + strings.Join(params, ", ") + ")"
		if spec.Version != nil {
			if _, ok := table.Column("OWNER_VERSION"); !ok || len(spec.Owners) != 1 {
				return nil, 0, fmt.Errorf("invalid datafile owner version")
			}
			where = spec.OwnerColumn + " = " + params[0] + " and OWNER_VERSION = " + store.config.Parameter(len(args)+1)
			args = append(args, *spec.Version)
		}
	}
	// Keep int64 keys and the stored TN spelling as string parameters.
	if owners != nil {
		var clauses []string
		for _, owner := range owners {
			clause := "OWNER_OI = " + store.config.Parameter(len(args)+1)
			args = append(args, owner.OI)
			if !first {
				clause += " and OWNER_VERSION = " + store.config.Parameter(len(args)+1)
				args = append(args, owner.Version)
			}
			clause += " and OWNER_TN = " + store.config.Parameter(len(args)+1)
			args = append(args, owner.TN)
			clauses = append(clauses, "("+clause+")")
		}
		where = strings.Join(clauses, " or ")
	}

	if store.config.MaxParameters > 0 && len(args) > store.config.MaxParameters {
		return nil, 0, fmt.Errorf("component read exceeds parameter limit")
	}
	if err != nil {
		return nil, 0, err
	}
	var order []string
	for _, term := range projection.Order {
		if _, known := table.Column(term.Column); !known {
			return nil, 0, fmt.Errorf("invalid component variable order %s", term.Column)
		}
		field := term.Column
		if term.Descending {
			field += " desc"
		}
		order = append(order, field)
	}
	const separator = ", "
	query := "select " + store.config.TopClause(projection.Limit) + strings.Join(columns, separator) + " from " + store.config.TableName(table.Name) + " where " + where
	if len(order) != 0 {
		query += " order by " + strings.Join(order, separator)
	}
	if !first || scan.metadata {
		query += store.config.LimitSuffix(projection.Limit)
	}
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: projection.Fields, text: projection.TextFields, raw: scan.rawFields, nullable: scan.nullableFields, first: first, required: required, ignoreClose: first && len(projection.Fields) == 1, contentBytesPayload: contentBytesPayload}, args...)
}

type legacyScalarScan struct {
	fields, text, raw, nullable, blobs         []string
	first, required, requiredText, ignoreClose bool
	// contentBytesPayload reads a projected payload in place of its byte count
	// and counts the bytes here; ContentBytes documents why Access needs it.
	contentBytesPayload bool
	visit               func(rowstore.Row) error
}

// Materialized family reads and diagnostic streams share conversions and errors.
func (store *Store) scanLegacyScalarRows(ctx context.Context, query string, scan legacyScalarScan, args ...any) ([]rowstore.Row, uint64, error) {
	fields, textFields, rawFields, nullableFields, blobFields := scan.fields, scan.text, scan.raw, scan.nullable, scan.blobs
	first, required, requiredText, visit := scan.first, scan.required, scan.requiredText, scan.visit
	rows, err := store.client.QueryRows(ctx, query, args...)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []rowstore.Row
	for rows.Next() {
		values := make([]sql.NullInt64, len(fields))
		texts := make([]sql.NullString, len(fields))
		var raw []any
		if len(rawFields) != 0 {
			raw = make([]any, len(fields))
		}
		content := make([]sql.Null[[]byte], len(fields))
		targets := make([]any, len(fields))
		for i := range values {
			targets[i] = &values[i].Int64
			if !required || slices.Contains(nullableFields, fields[i]) || fields[i] == "CONTENT_PRESENT" || fields[i] == "CONTENT_BYTES" {
				targets[i] = &values[i]
			}
			if slices.Contains(textFields, fields[i]) {
				targets[i] = &texts[i]
				if requiredText {
					targets[i] = &texts[i].String
				}
			}
			if slices.Contains(rawFields, fields[i]) {
				targets[i] = &raw[i]
			}
			if fields[i] == "CONTENT" || slices.Contains(blobFields, fields[i]) || (scan.contentBytesPayload && fields[i] == "CONTENT_BYTES") {
				targets[i] = &content[i]
			}
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, 1, err
		}
		row := rowstore.Row{}
		for i, field := range fields {
			if slices.Contains(rawFields, field) {
				row[field] = rowstore.Null(catalog.TypeText)
				if raw[i] != nil {
					row[field] = rowstore.TextValue(database.LegacyColumnText(raw[i], "2006-01-02 15:04:05"))
				}
				continue
			}
			if scan.contentBytesPayload && field == "CONTENT_BYTES" {
				// A NULL payload is zero bytes, which is what BytesOrZero
				// reports for it.
				text := "0"
				if content[i].Valid {
					text = strconv.Itoa(len(content[i].V))
				}
				row[field] = rowstore.TextValue(text).WithReadText(text)
				continue
			}
			if field == "CONTENT" || slices.Contains(blobFields, field) {
				row[field] = rowstore.Null(catalog.TypeBlob)
				if content[i].Valid {
					row[field] = rowstore.BlobValue(content[i].V)
				}
				continue
			}
			if slices.Contains(textFields, field) {
				row[field] = rowstore.Null(catalog.TypeText)
				if texts[i].Valid || requiredText {
					row[field] = rowstore.TextValue(texts[i].String).WithReadText(texts[i].String)
				}
				continue
			}
			row[field] = rowstore.Null(catalog.TypeText)
			if values[i].Valid || required && !slices.Contains(nullableFields, field) && field != "CONTENT_PRESENT" && field != "CONTENT_BYTES" {
				text := strconv.FormatInt(values[i].Int64, 10)
				row[field] = rowstore.TextValue(text).WithReadText(text)
				if values[i].Int64 >= math.MinInt32 && values[i].Int64 <= math.MaxInt32 {
					row[field] = rowstore.Int32Value(int32(values[i].Int64)).WithReadText(text)
				}
			}
		}
		if visit != nil {
			if err := ctx.Err(); err != nil {
				return nil, 1, err
			}
			if err := visit(row); err != nil {
				return nil, 1, err
			}
			if err := ctx.Err(); err != nil {
				return nil, 1, err
			}
		} else {
			result = append(result, row)
		}
		if first {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	// The current-version lookup defers Close after its first row.
	if scan.ignoreClose {
		return result, 1, nil
	}
	if err := rows.Close(); err != nil {
		return nil, 1, err
	}
	return result, 1, nil
}

// The relation target registry bounds the versionless component edge projection.
func componentRelationTarget(table string) string {
	return map[string]string{"COMPONENT_X_FUNC": "FUNCTION_OI", "COMPONENT_X_RULE": "RULE_OI", "COMPONENT_X_FIELD": "REF_OI", "COMPONENT_X_MESS": "MESSAGE_OI", "COMPONENT_X_HYPER": "HYPERLINK_ANCH_OI", "COMPONENT_X_IROLE": "IROLE_OI"}[table]
}

func (store *Store) ReadComponentRelationPresence(ctx context.Context, table string) (bool, uint64, error) {
	if componentRelationTarget(table) == "" {
		return false, 0, fmt.Errorf("unsupported component relation %s", table)
	}
	if err := ctx.Err(); err != nil && table != "COMPONENT_X_FUNC" && table != "COMPONENT_X_RULE" {
		return false, 0, err
	}
	rows, err := store.client.QueryRows(ctx, "select "+store.config.TopClause(1)+"1 from "+store.config.TableName(table)+store.config.LimitSuffix(1))
	if err != nil {
		return false, 1, err
	}
	defer rows.Close()
	present := rows.Next()
	if table == "COMPONENT_X_FUNC" || table == "COMPONENT_X_RULE" {
		return present, 1, rows.Err()
	}
	if !present {
		if err := rows.Err(); err != nil {
			return false, 1, err
		}
	}
	return present, 1, rows.Close()
}
