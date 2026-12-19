package designmodel

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableDefault retains the exact owner history and table number, even though
// the public view exposes only sequence, language and values. OWNER_TN orders
// defaults but does not filter them: preserve that read policy.
type VariableDefault struct {
	OwnerOI, OwnerVersion, Seq           int64
	OwnerTN, LanguageOI, Value, NewValue rowstore.Value
}

type VariableLookupRow struct {
	OwnerOI, OwnerVersion, Seq int64
	LanguageOI, Abbrev, Value  rowstore.Value
}

func (model *Model) VariableDefaults(ctx context.Context, oi, version int64) ([]VariableDefault, LoadStats, error) {
	if !variableReadLong(oi) || !variableReadLong(version) {
		return nil, LoadStats{}, nil
	}
	fields := []string{"OWNER_TN", "SEQ_NUM", "REF_OI", "DEFAULT_VALUE", "DEFAULT_VALUE_NEW"}
	rows, stats, err := model.readIdentityProjection(ctx, "E_DEFAULT_VALUE", rowstore.Projection{
		Fields: fields, TextFields: []string{"OWNER_TN", "SEQ_NUM", "REF_OI", "DEFAULT_VALUE"}, Predicate: variableOwnerPredicate(oi, version),
		Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}, {Column: "OWNER_TN"}, {Column: "REF_OI"}},
	})
	if err != nil {
		return nil, stats, err
	}
	var result []VariableDefault
	for _, row := range rows {
		ids, err := variableRequiredLongs(row, "SEQ_NUM")
		if err != nil {
			return nil, stats, err
		}
		seq := ids[0]
		result = append(result, VariableDefault{OwnerOI: oi, OwnerVersion: version, Seq: seq, OwnerTN: row["OWNER_TN"], LanguageOI: row["REF_OI"], Value: row["DEFAULT_VALUE"], NewValue: row["DEFAULT_VALUE_NEW"]})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func (model *Model) VariableLookupRows(ctx context.Context, oi, version int64) ([]VariableLookupRow, LoadStats, error) {
	if !variableReadLong(oi) || !variableReadLong(version) {
		return nil, LoadStats{}, nil
	}
	fields := []string{"SEQ_NUM", "LANGUAGE_OI", "ABBREV", "STRINGVALUE"}
	rows, stats, err := model.readIdentityProjection(ctx, "E_VAR_X_LOOKUP", rowstore.Projection{
		Fields: fields, TextFields: fields, Predicate: variableOwnerPredicate(oi, version),
		Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}, {Column: "LANGUAGE_OI"}},
	})
	if err != nil {
		return nil, stats, err
	}
	var result []VariableLookupRow
	for _, row := range rows {
		ids, err := variableRequiredLongs(row, "SEQ_NUM")
		if err != nil {
			return nil, stats, err
		}
		seq := ids[0]
		result = append(result, VariableLookupRow{OwnerOI: oi, OwnerVersion: version, Seq: seq, LanguageOI: row["LANGUAGE_OI"], Abbrev: row["ABBREV"], Value: row["STRINGVALUE"]})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func variableReadLong(value int64) bool { return value >= math.MinInt32 && value <= math.MaxInt32 }

func variableOwnerPredicate(oi, version int64) rowstore.Predicate {
	return rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}, {Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(version))}}}
}

// OwnerReferenceIDs selects the relation's exact owner version. Zero and
// repeated targets are omitted in first-seen order, after SQL sequence ordering.
func (model *Model) OwnerReferenceIDs(ctx context.Context, table string, oi, version int64) ([]int64, LoadStats, error) {
	rows, stats, err := model.RelationRows(ctx, RelationRead{Table: table, Owners: []RelationOwner{{OI: oi, Version: version}}, WithVersion: true, Fields: []string{"REF_OI"}, NonNullReference: true, Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}}})
	if err != nil {
		return nil, stats, err
	}
	var result []int64
	seen := map[int64]bool{}
	for _, row := range rows {
		id, err := RelationLong(row["REF_OI"])
		if err != nil {
			return nil, stats, err
		}
		if id != 0 && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// VariableScalarDependencyIDs uses stored identities, never labels or effective
// defaults. Invalid or blank scalar text reads as zero.
func VariableScalarDependencyIDs(scalars VariableScalars) (function int64, lookup []int64) {
	id := func(column string) int64 {
		n, _ := strconv.ParseInt(strings.TrimSpace(scalars.Text(column)), 10, 64)
		return n
	}
	function = id("VALFUNC_OI")
	seen := map[int64]bool{}
	for _, column := range []string{"LOOKUPKEY_OI", "LOOKUPOUT_OI"} {
		n := id(column)
		if n != 0 && !seen[n] {
			seen[n] = true
			lookup = append(lookup, n)
		}
	}
	return
}
