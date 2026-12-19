package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// StyleHeader retains physical STYLES/STYLE_SHEET scalars, including NULL,
// unknown fields and opaque bytes. It is not a complete stored row.
type StyleHeader struct{ fields rowstore.PhysicalRow }

func (header StyleHeader) ReadFields() rowstore.PhysicalRow { return cloneStyleFields(header.fields) }

// StyleUseFacts retains one entry of the exact owner's stored STYLE_USE rows.
// STYLEBLOB remains opaque bytes; no inherited formatting or stored defaults apply.
type StyleUseFacts struct{ fields rowstore.PhysicalRow }

func (use StyleUseFacts) ReadFields() rowstore.PhysicalRow { return cloneStyleFields(use.fields) }

func cloneStyleFields(fields rowstore.PhysicalRow) rowstore.PhysicalRow {
	copy := make(rowstore.PhysicalRow, len(fields))
	for field, value := range fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		copy[field] = value
	}
	return copy
}

func (model *Model) StyleDescription(ctx context.Context, table, name string, mode VersionMode) (*StyleHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	if table != "STYLES" && table != "STYLE_SHEET" {
		return nil, LoadStats{}, fmt.Errorf("unsupported style table %q", table)
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported style mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero stays a name; a wide identity is still looked up and reads as
	// absent.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, table, field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	return &StyleHeader{fields: cloneStyleFields(row)}, stats, nil
}

func (model *Model) StyleUses(ctx context.Context, ownerOI, ownerVersion int64) ([]StyleUseFacts, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	rows, n, err := model.store.ReadStyleUses(ctx, ownerOI, ownerVersion)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}
	if err != nil {
		return nil, stats, err
	}
	result := make([]StyleUseFacts, 0, len(rows))
	for _, row := range rows {
		result = append(result, StyleUseFacts{fields: cloneStyleFields(row)})
	}
	return result, stats, nil
}
