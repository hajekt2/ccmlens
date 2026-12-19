package designmodel

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strconv"
	"strings"
)

// BarcodeHeader retains physical NULL, empty/whitespace, unknown fields and
// opaque bytes. It supplies neither effective barcode defaults nor stored values.
type BarcodeHeader struct{ fields rowstore.PhysicalRow }

func (header BarcodeHeader) ReadFields() rowstore.PhysicalRow {
	return cloneBarcodeFields(header.fields)
}

func cloneBarcodeFields(row rowstore.PhysicalRow) rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(row))
	for field, value := range row {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) BarcodeDescription(ctx context.Context, name string, mode VersionMode) (*BarcodeHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported barcode mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero remains a name; only wide IDs use the bounded read.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "E_BARCODE", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := BarcodeHeader{fields: row}
	return &BarcodeHeader{fields: header.ReadFields()}, stats, nil
}

// BarcodeSectionFacts retain stored values without interpreting build semantics.
type BarcodeSectionFacts struct{ fields rowstore.PhysicalRow }

func (section BarcodeSectionFacts) ReadFields() rowstore.PhysicalRow {
	return cloneBarcodeFields(section.fields)
}

func (model *Model) BarcodeSections(ctx context.Context, ownerOI, ownerVersion int64) ([]BarcodeSectionFacts, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	rows, n, err := model.store.ReadBarcodeSections(ctx, ownerOI, ownerVersion)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = len(rows), len(rows)
	sections := make([]BarcodeSectionFacts, len(rows))
	for i, row := range rows {
		sections[i] = BarcodeSectionFacts{fields: cloneBarcodeFields(row)}
	}
	return sections, stats, nil
}
