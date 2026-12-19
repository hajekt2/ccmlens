package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FunctionScalars retains immutable stored facts. Missing, NULL, empty, unknown
// codes and the CODETEXT alias column remain distinct. The row binds CODE_TEXT,
// while reference-name repairs apply afterward.
type FunctionScalars struct{ stored rowstore.Row }

func InterpretFunction(row rowstore.Row) FunctionScalars {
	return FunctionScalars{stored: cloneRow(row)}
}
func (function FunctionScalars) StoredFields() rowstore.Row          { return cloneRow(function.stored) }
func (function FunctionScalars) Stored(column string) rowstore.Value { return function.stored[column] }
func (function FunctionScalars) Text(column string) string {
	return scalarReadText(function.Stored(column))
}

// DescriptionSource falls back to the alias column when the source column is
// blank.
func (function FunctionScalars) DescriptionSource() string {
	for _, field := range []string{"CODE_TEXT", "CODETEXT"} {
		if text := function.Text(field); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

// SourceField selects a physically present source column, not a nonblank value.
func FunctionSourceField(columns map[string]bool) string {
	if columns["CODE_TEXT"] {
		return "CODE_TEXT"
	}
	if columns["CODETEXT"] {
		return "CODETEXT"
	}
	return ""
}

// EffectiveSource returns the stored source with each compiled reference
// spelled as the name of the object it resolves to. It changes neither the
// stored source nor the stored reference arrays.
func (function FunctionScalars) EffectiveSource(field string, variables, functions []CodeNameReference) (string, error) {
	source := function.Text(field)
	if source == "" {
		return "", nil
	}
	kind, err := strconv.ParseInt(function.Text("EFUNCTIONTYPE"), 10, 64)
	if err != nil {
		return "", fmt.Errorf("name fixup: EFUNCTIONTYPE was not read")
	}
	text, err := FixupCodeNames(source, variables, functions, kind == 0)
	return NormalizeStoredSource(text), err
}
func NormalizeStoredSource(text string) string {
	return strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), " \t\r\n")
}

func (model *Model) FunctionDescription(ctx context.Context, name string, mode VersionMode) (rowstore.PhysicalRow, LoadStats, error) {
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		if oi < math.MinInt32 || oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported function mode %q", mode)
	}
	predicate = append(predicate, policy.approvalPredicate("EFUNCTION", true, true)...)
	row, statements, err := model.store.ReadFunctionDescription(ctx, predicate)
	count := 0
	if row != nil {
		count = 1
	}
	return row, LoadStats{Batches: 1, RowsRead: count, RowsReturned: count, Statements: statements}, err
}

func (model *Model) FunctionRows(ctx context.Context, projection rowstore.Projection) ([]FunctionScalars, LoadStats, error) {
	rows, stats, err := model.functionProjection(ctx, "EFUNCTION", projection)
	result := make([]FunctionScalars, 0, len(rows))
	for _, row := range rows {
		result = append(result, InterpretFunction(row))
	}
	return result, stats, err
}
func (model *Model) functionProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, LoadStats, error) {
	rows, statements, err := model.store.ReadFunctionProjection(ctx, table, projection)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}

// FunctionOwnedRow retains relation owner/version/TN independently of selected
// target headers. A caller may project fewer fields, but no missing field is
// replaced with a current owner's version or a read default.
type FunctionOwnedRow struct {
	fields  rowstore.Row
	ownerTN int32
}

func (row FunctionOwnedRow) StoredFields() rowstore.Row          { return cloneRow(row.fields) }
func (row FunctionOwnedRow) Stored(column string) rowstore.Value { return row.fields[column] }
func (row FunctionOwnedRow) Text(column string) string           { return scalarReadText(row.Stored(column)) }
func (model *Model) functionOwnerTableNumber(table string) (int32, error) {
	owner := ""
	if table == "EFUNC_ARG" || strings.HasPrefix(table, "EFUNC_X_") {
		owner = "EFUNCTION"
	} else if strings.HasSuffix(table, "_X_FUNC") {
		for _, link := range model.catalog.DatabaseRelations() {
			if link.ForeignTable != table {
				continue
			}
			oi, version := false, false
			for _, field := range link.Fields {
				oi = oi || field.Name == "OI" && field.ForeignName == "OWNER_OI"
				version = version || field.Name == "VERSION" && field.ForeignName == "OWNER_VERSION"
			}
			if oi && version {
				if owner != "" && owner != link.Table {
					return 0, fmt.Errorf("ambiguous FUNCTION relation owner for %s", table)
				}
				owner = link.Table
			}
		}
	}
	definition, ok := model.catalog.Table(owner)
	if !ok || definition.TableNumber == nil {
		return 0, fmt.Errorf("no FUNCTION relation owner is recorded for %s", table)
	}
	return int32(*definition.TableNumber), nil
}
func (model *Model) FunctionRelationRows(ctx context.Context, table string, projection rowstore.Projection) ([]FunctionOwnedRow, LoadStats, error) {
	tn, err := model.functionOwnerTableNumber(table)
	if err != nil {
		return nil, LoadStats{}, err
	}
	rows, stats, err := model.functionProjection(ctx, table, projection)
	result := make([]FunctionOwnedRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, FunctionOwnedRow{fields: cloneRow(row), ownerTN: tn})
	}
	return result, stats, err
}

// FunctionArguments supports older schemas without inventing stored values for
// absent optional fields. Description reads every available property; state
// reads only ARGNAME. The exact caller ordering and OI batching stay explicit.
func (model *Model) FunctionArguments(ctx context.Context, projection rowstore.Projection, namesOnly bool, columns map[string]bool) ([]FunctionOwnedRow, bool, LoadStats, error) {
	// Reuse the caller's cached physical shape. Re-enumerating the schema in
	// this enrichment would duplicate metadata work already done for headers.
	stats := LoadStats{}
	required := []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"}
	if namesOnly {
		required = append(required, "ARGNAME")
	}
	for _, field := range required {
		if !columns[field] {
			return nil, false, stats, nil
		}
	}
	if len(projection.Predicate) == 0 && len(projection.Any) == 0 {
		return nil, true, stats, nil
	}
	fields := []string{"SEQ_NUM"}
	if namesOnly {
		fields = []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "ARGNAME"}
	} else {
		for _, field := range []string{"REF_OI", "ARGNAME", "PASSMETHOD", "EDATATYPE", "BARRAY", "BOPTIONAL", "STRDEFAULT"} {
			if columns[field] {
				fields = append(fields, field)
			}
		}
	}
	projection.Fields = fields
	projection.TextFields = nil
	definition, _ := model.catalog.Table("EFUNC_ARG")
	for _, field := range fields {
		column, _ := definition.Column(field)
		if column.Type.Kind != catalog.TypeMemo && column.Type.Kind != catalog.TypeBlob {
			projection.TextFields = append(projection.TextFields, field)
		}
	}
	rows, read, err := model.FunctionRelationRows(ctx, "EFUNC_ARG", projection)
	addReferenceStats(&stats, read)
	stats.RowsReturned = len(rows)
	return rows, true, stats, err
}
func (model *Model) FunctionLastEdits(ctx context.Context, ois []int64, versioned bool) ([]rowstore.PhysicalRow, LoadStats, error) {
	values := functionIDs(ois)
	if len(values) == 0 {
		return nil, LoadStats{}, nil
	}
	rows, n, err := model.store.ReadFunctionLastEdits(ctx, rowstore.Predicate{{Column: "OI", Values: values}}, versioned)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
func functionIDs(ois []int64) []rowstore.Value {
	ids := referenceIDs(ois)
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	return values
}
