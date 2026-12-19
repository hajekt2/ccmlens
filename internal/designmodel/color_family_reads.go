package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ColorFamilyHeader is a scalar read projection, not a complete stored row.
// COLOR_FAMILY has neither VERSION nor VERSION_STATUS. Both description modes
// select the same header; usage remains an on-demand view.
type ColorFamilyHeader struct {
	OI                                int32
	Name, Description, FolderOI       rowstore.Value
	ColorType, ColorModel, ColorValue rowstore.Value
	fields                            rowstore.Row
}

// ReadFields returns a copy of the typed fields for the published raw-column view.
func (header ColorFamilyHeader) ReadFields() rowstore.Row { return cloneRow(header.fields) }

// ColorFamilyByName selects the lowest OI using backend name comparison rules.
// A nil header means absence. Lookup strings are not constrained by stored width.
func (model *Model) ColorFamilyByName(ctx context.Context, name string) (*ColorFamilyHeader, LoadStats, error) {
	return model.readColorFamilyHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}})
}

func (model *Model) ColorFamilyByOI(ctx context.Context, oi int64) (*ColorFamilyHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readColorFamilyHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}})
}

func (model *Model) readColorFamilyHeader(ctx context.Context, predicate rowstore.Predicate) (*ColorFamilyHeader, LoadStats, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin color family header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// All 24 catalog fields are scalar. Preserve source spelling for
	// --include-raw without loading usage relations.
	table, _ := model.catalog.Table("COLOR_FAMILY")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "COLOR_FAMILY", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read color family header: %w", err)
	}
	var result *ColorFamilyHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("color family header OI: %w", err)
		}
		result = &ColorFamilyHeader{OI: oi, Name: row["NAME"], Description: row["DESCRIPTION"], FolderOI: row["FOLDER_OI"], ColorType: row["COLOR_TYPE"], ColorModel: row["ECOLORMODEL"], ColorValue: row["COLORVALUE"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish color family header read: %w", err)
	}
	done = true
	return result, stats, nil
}
