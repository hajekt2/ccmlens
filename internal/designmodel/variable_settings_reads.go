package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableVersion is an exact snapshot identity, not a latest-version request.
type VariableVersion struct{ OI, Version int64 }

// VariableSettingsByVersion loads bounded projections and returns only
// the exact pairs the snapshot names. Optional physical columns stay unread.
// Compiled FORMULA is never fetched, and scalar transport values retain unknown
// codes and NULL/empty distinctions without claiming complete stored values.
func (model *Model) VariableSettingsByVersion(ctx context.Context, targets []VariableVersion) (map[VariableVersion]VariableScalars, LoadStats, error) {
	result := map[VariableVersion]VariableScalars{}
	wanted := map[VariableVersion]bool{}
	var requests []VariableVersion
	for _, target := range targets {
		if target.OI == 0 || target.OI < math.MinInt32 || target.OI > math.MaxInt32 || target.Version < math.MinInt32 || target.Version > math.MaxInt32 || wanted[target] {
			continue
		}
		wanted[target] = true
		requests = append(requests, target)
	}
	stats := LoadStats{}
	if len(requests) == 0 {
		return result, stats, nil
	}
	exists, statements, err := model.hasPhysicalTable(ctx, "E_VARIABLE")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil || !exists {
		return result, stats, err
	}
	available, statements, err := model.physicalColumns(ctx, "E_VARIABLE")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return nil, stats, err
	}
	if !available["OI"] || !available["VERSION"] {
		return result, stats, nil
	}
	fields := []string{"OI", "VERSION"}
	var textFields []string
	table, _ := model.catalog.Table("E_VARIABLE")
	for _, name := range append(VariableSettingsColumns(), "EDIT_LASTEDITED", "CHECKOUTSTATUS", "REPO_SYNC_TYPE", "REPO_EDIT_COUNT") {
		if !available[name] {
			continue
		}
		fields = append(fields, name)
		column, _ := table.Column(name)
		if column.Type.Kind != catalog.TypeMemo && column.Type.Kind != catalog.TypeBlob && column.Type.Kind != catalog.TypeDateTime {
			textFields = append(textFields, name)
		}
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, stats, err
	}
	defer tx.Rollback()
	stride := model.referenceBatchSize()
	for start := 0; start < len(requests); start += stride {
		end := min(start+stride, len(requests))
		// Both dimensions are bound. Cross-products are filtered below; versions
		// outside this batch's requested version set are not transported.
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
		rows, err := tx.ReadProjection(ctx, "E_VARIABLE", rowstore.Projection{Fields: fields, TextFields: textFields,
			Predicate: rowstore.Predicate{{Column: "OI", Values: ids}, {Column: "VERSION", Values: versions}}, Limit: maxRowsPerBatch + 1})
		stats.Batches++
		stats.RowsRead += len(rows)
		stats.Statements = stats.PhysicalSchemaStatements + tx.Counters().Statements
		if err != nil {
			return nil, stats, err
		}
		if len(rows) > maxRowsPerBatch {
			return nil, stats, fmt.Errorf("variable settings history exceeds bounded row limit %d", maxRowsPerBatch)
		}
		selected, err := SelectExactVersion.exactRows(rows, batch)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range selected {
			oi, _ := int32FromValue(row["OI"])
			version, _ := int32FromValue(row["VERSION"])
			key := VariableVersion{OI: int64(oi), Version: int64(version)}
			result[key] = InterpretVariable(row)
		}
	}
	stats.RowsReturned = len(result)
	if err := tx.Rollback(); err != nil {
		return nil, stats, err
	}
	return result, stats, nil
}
