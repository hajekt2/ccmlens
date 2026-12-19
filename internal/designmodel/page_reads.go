package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// PageHeader is the MESSAGE description projection, not a complete stored row.
// It binds its scalar properties and CONTENT separately; relation setup stays
// on demand. Stored values, NULLs and CONTENT bytes remain available through
// ReadFields. UseForContainerDesigns retains catalog SmallInt storage even
// though it holds a boolean. EffectiveUseForContainerDesigns supplies the read
// semantics without changing stored values or driver presentation.
type PageHeader struct {
	OI                                                  int32
	Version, Name, Status, Type, UseForContainerDesigns rowstore.Value
	fields                                              rowstore.Row
}

func (header PageHeader) Scalars() MessageScalars  { return InterpretMessage(header.fields) }
func (header PageHeader) ReadFields() rowstore.Row { return header.Scalars().StoredFields() }

// EffectiveUseForContainerDesigns interprets the boolean read of the stored
// SmallInt. Adapters retain the SmallInt code, including native true (-1) and
// false (0). Driver text such as "true" is presentation only; NULL and other
// codes retain the false read view.
func (header PageHeader) EffectiveUseForContainerDesigns() bool {
	return header.Scalars().EffectiveUseForContainerDesigns()
}

// PageByName selects only histories whose stored names match, using backend
// comparison. Both description modes order VERSION descending, then OI.
func (model *Model) PageByName(ctx context.Context, name string, mode VersionMode) (*PageHeader, LoadStats, error) {
	return model.readPageHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}, mode)
}

func (model *Model) PageByOI(ctx context.Context, oi int64, mode VersionMode) (*PageHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readPageHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}, mode)
}

func (model *Model) readPageHeader(ctx context.Context, predicate rowstore.Predicate, mode VersionMode) (*PageHeader, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported page mode %q", mode)
	}
	predicate = append(predicate, policy.approvalPredicate("MESSAGE", true, true)...)
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin page header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	table, _ := model.catalog.Table("MESSAGE")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	// CONTENT remains part of the raw view. Decode only the selected row, not
	// older histories or the limit+1 probe; keep reference/CONTENT enrichment
	// separate from this header transaction.
	rows, _, err := tx.ReadFieldsWhere(ctx, "MESSAGE", fields, predicate, 1, rowstore.OrderTerm{Column: "VERSION", Descending: true}, rowstore.OrderTerm{Column: "OI"})
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read page header: %w", err)
	}
	var result *PageHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("page header OI: %w", err)
		}
		result = &PageHeader{OI: oi, Version: row["VERSION"], Name: row["NAME"], Status: row["VERSION_STATUS"], Type: row["MSGPAGETYPE"], UseForContainerDesigns: row["USE_FOR_CBD_ONLY"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish page header read: %w", err)
	}
	done = true
	return result, stats, nil
}
