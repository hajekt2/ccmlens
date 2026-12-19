package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FontHeader is a typed read projection, not a complete stored row. FONT is
// versionless: VERSIONNUM is a font format field, not repository visibility.
// The row binds FACENAME, POINTSIZE2X, style flags, metrics and optional
// CHARDATA, but no NAME, VERSION or VERSION_STATUS.
type FontHeader struct {
	OI                                            int32
	FaceName, PointSizeTenths                     rowstore.Value
	Bold, Italic, Underline, StrikeThru, CharData rowstore.Value
	fields                                        rowstore.Row
}

// ReadFields returns a copy of the typed fields for the published raw-column view.
func (header FontHeader) ReadFields() rowstore.Row { return cloneRow(header.fields) }

// ScanFontLabels visits only label scalars in ascending OI order. The view owns
// rendering and equality; stopping closes the cursor before header enrichment.
func (model *Model) ScanFontLabels(ctx context.Context, fields []string, visit func(rowstore.Row) (bool, error)) (LoadStats, error) {
	stats := LoadStats{}
	if err := ctx.Err(); err != nil {
		return stats, err
	}
	allowed := map[string]bool{"OI": true, "FACENAME": true, "POINTSIZE2X": true, "BOLD": true, "ITALIC": true}
	seen := map[string]bool{}
	for _, field := range fields {
		if !allowed[field] || seen[field] {
			return stats, fmt.Errorf("unsupported or duplicate font label field %s", field)
		}
		seen[field] = true
	}
	if !seen["OI"] || !seen["FACENAME"] || !seen["POINTSIZE2X"] || visit == nil {
		return stats, fmt.Errorf("font label scan requires identity, face, size and visitor")
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return stats, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	scanner, ok := tx.(rowstore.ScalarScanner)
	if !ok {
		return stats, fmt.Errorf("adapter does not support streaming scalar reads")
	}
	stats.Batches = 1
	err = scanner.ScanScalarColumns(ctx, "FONT", fields, fields, func(row rowstore.Row) (bool, error) {
		stats.RowsRead++
		more, err := visit(row)
		if !more && err == nil {
			stats.RowsReturned = 1
		}
		return more, err
	})
	stats.Statements = tx.Counters().Statements
	if err != nil {
		return stats, err
	}
	if err := tx.Rollback(); err != nil {
		return stats, err
	}
	done = true
	return stats, nil
}

// FontByFace selects the lowest OI with this stored face using backend comparison
// rules. A face identifies a family, not a specific size/style. Nil means absence.
func (model *Model) FontByFace(ctx context.Context, face string) (*FontHeader, LoadStats, error) {
	return model.readFontHeader(ctx, rowstore.Predicate{{Column: "FACENAME", Values: []rowstore.Value{rowstore.TextValue(face)}}})
}

func (model *Model) FontByOI(ctx context.Context, oi int64) (*FontHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readFontHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}})
}

func (model *Model) readFontHeader(ctx context.Context, predicate rowstore.Predicate) (*FontHeader, LoadStats, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin font header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// --include-raw publishes CHARDATA too. Preserve all 30 catalog columns for
	// the selected row, without usage relations.
	table, _ := model.catalog.Table("FONT")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "FONT", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read font header: %w", err)
	}
	var result *FontHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("font header OI: %w", err)
		}
		result = &FontHeader{OI: oi, FaceName: row["FACENAME"], PointSizeTenths: row["POINTSIZE2X"], Bold: row["BOLD"], Italic: row["ITALIC"], Underline: row["UNDERLINE"], StrikeThru: row["STRIKETHRU"], CharData: row["CHARDATA"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish font header read: %w", err)
	}
	done = true
	return result, stats, nil
}
