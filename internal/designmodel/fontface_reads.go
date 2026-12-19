package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FontFaceHeader retains stored physical scalars, including NULL, empty text,
// unknown fields and opaque bytes. It applies no availability, size or HTML
// fallback defaults and is not a complete stored row.
type FontFaceHeader struct{ fields rowstore.PhysicalRow }

func (header FontFaceHeader) ReadFields() rowstore.PhysicalRow {
	return cloneFontFaceFields(header.fields)
}

// FontFaceSizeFacts retains one stored OWNER_OI size entry. It does not turn
// RESTRICT_TYPE or sizes into effective limits or infer an owner VERSION.
type FontFaceSizeFacts struct{ fields rowstore.PhysicalRow }

func (size FontFaceSizeFacts) ReadFields() rowstore.PhysicalRow {
	return cloneFontFaceFields(size.fields)
}

func cloneFontFaceFields(fields rowstore.PhysicalRow) rowstore.PhysicalRow {
	copy := make(rowstore.PhysicalRow, len(fields))
	for field, value := range fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		copy[field] = value
	}
	return copy
}

func (model *Model) FontFaceDescription(ctx context.Context, name string, mode VersionMode) (*FontFaceHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported font face mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero stays a name; a wide identity is still looked up and reads as
	// absent.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "FONTFACE", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	return &FontFaceHeader{fields: cloneFontFaceFields(row)}, stats, nil
}

func (model *Model) FontFaceSizes(ctx context.Context, ownerOI int64) ([]FontFaceSizeFacts, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	rows, n, err := model.store.ReadFontFaceSizes(ctx, ownerOI)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}
	if err != nil {
		return nil, stats, err
	}
	result := make([]FontFaceSizeFacts, 0, len(rows))
	for _, row := range rows {
		result = append(result, FontFaceSizeFacts{fields: cloneFontFaceFields(row)})
	}
	return result, stats, nil
}
