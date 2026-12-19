package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableHeader is a typed description projection, not a complete stored row.
// Raw fields retain stored values, including NULL and empty strings.
// ComputeTime and PostSort report the effective compute-time code.
type VariableHeader struct {
	OI                                              int32
	Version, Name, Status, MultiValued, FormulaText rowstore.Value
	ComputeTime, PostSort                           rowstore.Value
	scalars                                         VariableScalars
}

func (header VariableHeader) ReadFields() rowstore.Row { return header.scalars.StoredFields() }
func (header VariableHeader) Scalars() VariableScalars { return header.scalars }

// VariableReadComputeTime returns the effective value of a compute-time code:
// a stored 4 reads as 0. The stored row is unchanged.
func VariableReadComputeTime(value int32) int32 {
	if value == 4 {
		return 0
	}
	return value
}

func variableComputeTime(value rowstore.Value) rowstore.Value {
	if code, ok := value.Int32(); ok && code == 4 {
		return rowstore.Int32Value(VariableReadComputeTime(code)).WithReadText("0")
	}
	if code, ok := value.Text(); ok && code == "4" {
		return rowstore.Int32Value(VariableReadComputeTime(4)).WithReadText("0")
	}
	return value
}

// VariableByName applies backend name comparison to the stored name. Renamed
// versions do not match. Approved descriptions require status 2 without fallback;
// both modes choose VERSION descending, then the lowest OI, in one bounded query.
func (model *Model) VariableByName(ctx context.Context, name string, mode VersionMode) (*VariableHeader, LoadStats, error) {
	return model.readVariableHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}, mode)
}

func (model *Model) VariableByOI(ctx context.Context, oi int64, mode VersionMode) (*VariableHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readVariableHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}, mode)
}

func (model *Model) readVariableHeader(ctx context.Context, predicate rowstore.Predicate, mode VersionMode) (*VariableHeader, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported variable mode %q", mode)
	}
	predicate = append(predicate, policy.approvalPredicate("E_VARIABLE", true, true)...)
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin variable header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// Description raw output includes every catalog column, even empty ones.
	// FORMULA and FORMULA_TEXT stay Memo; bulk settings/state reads are separate.
	table, _ := model.catalog.Table("E_VARIABLE")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "E_VARIABLE", fields, predicate, 1,
		rowstore.OrderTerm{Column: "VERSION", Descending: true}, rowstore.OrderTerm{Column: "OI"})
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read variable header: %w", err)
	}
	var result *VariableHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("variable header OI: %w", err)
		}
		scalar := InterpretVariable(row)
		result = &VariableHeader{OI: oi, Version: row["VERSION"], Name: row["NAME"], Status: row["VERSION_STATUS"], MultiValued: row["MULTIVALUED"], FormulaText: row["FORMULA_TEXT"], ComputeTime: scalar.ComputeTime, PostSort: scalar.PostSort, scalars: scalar}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish variable header read: %w", err)
	}
	done = true
	return result, stats, nil
}
