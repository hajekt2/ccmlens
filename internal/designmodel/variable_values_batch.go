package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableDefaultEntry is one stored default value of one owner version, in the
// three members both sources store: the sequence the entry holds, the language
// it applies to as the stored OI, and the value verbatim.
type VariableDefaultEntry struct {
	Seq        int64
	LanguageOI int64
	Value      string
}

// VariableDefaultValuesByVersion reads the stored default values of an
// exact-version owner population in bounded statements.
//
// The per-owner read behind `variable describe` is one query per variable, which
// is the wrong shape for the population a design state names: an application
// closure reaches thousands of variables while only a few hundred store a
// default at all. This read keys the batch by (OWNER_OI, OWNER_VERSION) - the
// pair E_DEFAULT_VALUE stores - and filters the cross product back to the exact
// pairs asked for, the same way the settings batch does.
//
// readable is false when this schema cannot state the collection at all: the
// table, or one of the two columns the value needs, is absent. A variable with
// no entry and a repository that cannot say whether it has one are different
// documents, and only the caller knows which of them it is holding.
//
// The value column is DEFAULT_VALUE_NEW rather than DEFAULT_VALUE. The two
// columns exist side by side, DEFAULT_VALUE as varchar and DEFAULT_VALUE_NEW as
// Memo, and stored rows hold NULL in DEFAULT_VALUE and their value in
// DEFAULT_VALUE_NEW. The read returns the value stored in that column.
func (model *Model) VariableDefaultValuesByVersion(ctx context.Context, targets []VariableVersion) (map[VariableVersion][]VariableDefaultEntry, bool, LoadStats, error) {
	result := map[VariableVersion][]VariableDefaultEntry{}
	stats := LoadStats{}
	wanted := map[VariableVersion]bool{}
	var requests []VariableVersion
	for _, target := range targets {
		if target.OI == 0 || target.OI < math.MinInt32 || target.OI > math.MaxInt32 ||
			target.Version < math.MinInt32 || target.Version > math.MaxInt32 || wanted[target] {
			continue
		}
		wanted[target] = true
		requests = append(requests, target)
	}
	if len(requests) == 0 {
		return result, true, stats, nil
	}
	exists, statements, err := model.hasPhysicalTable(ctx, "E_DEFAULT_VALUE")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return nil, false, stats, err
	}
	if !exists {
		return result, false, stats, nil
	}
	available, statements, err := model.physicalColumns(ctx, "E_DEFAULT_VALUE")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return nil, false, stats, err
	}
	table, ok := model.catalog.Table("E_DEFAULT_VALUE")
	if !ok {
		return result, false, stats, nil
	}
	fields := []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "DEFAULT_VALUE_NEW"}
	var textFields []string
	for _, name := range fields {
		if !available[name] {
			return result, false, stats, nil
		}
		column, ok := table.Column(name)
		if !ok {
			return result, false, stats, nil
		}
		if column.Type.Kind != catalog.TypeMemo && column.Type.Kind != catalog.TypeBlob && column.Type.Kind != catalog.TypeDateTime {
			textFields = append(textFields, name)
		}
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, false, stats, err
	}
	defer tx.Rollback()
	stride := model.referenceBatchSize()
	for start := 0; start < len(requests); start += stride {
		end := min(start+stride, len(requests))
		// Both dimensions are bound. Cross products are filtered below; pairs
		// outside this batch's requested set are not transported.
		var ids, versions []rowstore.Value
		seenIDs, seenVersions := map[int64]bool{}, map[int64]bool{}
		batch := map[ObjectVersion]bool{}
		for _, target := range requests[start:end] {
			batch[ObjectVersion{OI: int32(target.OI), Version: int32(target.Version)}] = true
			if !seenIDs[target.OI] {
				seenIDs[target.OI] = true
				ids = append(ids, rowstore.Int32Value(int32(target.OI)))
			}
			if !seenVersions[target.Version] {
				seenVersions[target.Version] = true
				versions = append(versions, rowstore.Int32Value(int32(target.Version)))
			}
		}
		rows, err := tx.ReadProjection(ctx, "E_DEFAULT_VALUE", rowstore.Projection{Fields: fields, TextFields: textFields,
			Predicate: rowstore.Predicate{{Column: "OWNER_OI", Values: ids}, {Column: "OWNER_VERSION", Values: versions}},
			Order:     []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}, {Column: "REF_OI"}},
			Limit:     maxRowsPerBatch + 1})
		stats.Batches++
		stats.RowsRead += len(rows)
		stats.Statements = stats.PhysicalSchemaStatements + tx.Counters().Statements
		if err != nil {
			return nil, false, stats, err
		}
		if len(rows) > maxRowsPerBatch {
			return nil, false, stats, fmt.Errorf("variable default values exceed bounded row limit %d", maxRowsPerBatch)
		}
		for _, row := range rows {
			oi, err := RelationLong(row["OWNER_OI"])
			if err != nil {
				return nil, false, stats, err
			}
			version, err := RelationLong(row["OWNER_VERSION"])
			if err != nil {
				return nil, false, stats, err
			}
			if !batch[ObjectVersion{OI: int32(oi), Version: int32(version)}] {
				continue
			}
			sequence, err := RelationLong(row["SEQ_NUM"])
			if err != nil {
				return nil, false, stats, err
			}
			language, err := RelationLong(row["REF_OI"])
			if err != nil {
				return nil, false, stats, err
			}
			value, err := variableDefaultText(row["DEFAULT_VALUE_NEW"])
			if err != nil {
				return nil, false, stats, err
			}
			key := VariableVersion{OI: oi, Version: version}
			result[key] = append(result[key], VariableDefaultEntry{Seq: sequence, LanguageOI: language, Value: value})
		}
	}
	stats.RowsReturned = len(result)
	if err := tx.Rollback(); err != nil {
		return nil, false, stats, err
	}
	return result, true, stats, nil
}

// variableDefaultText reads one stored default value. NULL and an empty Memo
// are both an empty stored value, which is a real default that says nothing
// rather than the absence of an entry.
func variableDefaultText(value rowstore.Value) (string, error) {
	if value.IsNull() {
		return "", nil
	}
	text, ok := value.Memo()
	if !ok {
		return "", fmt.Errorf("variable default value is not a readable Memo")
	}
	return text, nil
}
