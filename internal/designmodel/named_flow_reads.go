package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// NamedFlowHeader is a scalar read projection, not a complete stored row.
// NAMED_FLOW has no VERSION, but approved descriptions still filter its
// nullable VERSION_STATUS. They do not use the versioned-object fallback rule.
type NamedFlowHeader struct {
	OI                                  int32
	Name, Description, Status, FolderOI rowstore.Value
	fields                              rowstore.Row
}

// ReadFields returns the typed scalar fields for the published raw-column view.
// Source presentation is available through Value.ReadText, not stored encoding.
func (header NamedFlowHeader) ReadFields() rowstore.Row { return cloneRow(header.fields) }

// NamedFlowByName selects the lowest OI among equal names using backend name
// comparison rules. A nil header means absence, including no approved match.
func (model *Model) NamedFlowByName(ctx context.Context, name string, mode VersionMode) (*NamedFlowHeader, LoadStats, error) {
	return model.readNamedFlowHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}, mode)
}

func (model *Model) NamedFlowByOI(ctx context.Context, oi int64, mode VersionMode) (*NamedFlowHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readNamedFlowHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}, mode)
}

func (model *Model) readNamedFlowHeader(ctx context.Context, predicate rowstore.Predicate, mode VersionMode) (*NamedFlowHeader, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported named flow mode %q", mode)
	}
	predicate = append(predicate, policy.approvalPredicate("NAMED_FLOW", false, true)...)
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin named flow header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// The entire family is scalar. Keep its catalog fields for --include-raw;
	// CONTENT and relations are never requested.
	table, _ := model.catalog.Table("NAMED_FLOW")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "NAMED_FLOW", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read named flow header: %w", err)
	}
	var result *NamedFlowHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("named flow header OI: %w", err)
		}
		result = &NamedFlowHeader{OI: oi, Name: row["NAME"], Description: row["DESCRIPTION"], Status: row["VERSION_STATUS"], FolderOI: row["FOLDER_OI"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish named flow header read: %w", err)
	}
	done = true
	return result, stats, nil
}
