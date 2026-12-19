package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// DesignLayerHeader retains physical NULL, empty/whitespace, unknown fields and
// opaque bytes; the view does not create effective stored defaults.
type DesignLayerHeader struct{ fields rowstore.PhysicalRow }

func (header DesignLayerHeader) ReadFields() rowstore.PhysicalRow {
	return clonePhysicalRow(header.fields)
}

func clonePhysicalRow(row rowstore.PhysicalRow) rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(row))
	for field, value := range row {
		if bytes, ok := value.([]byte); ok && bytes != nil {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) DesignLayerDescription(ctx context.Context, name string, mode VersionMode) (*DesignLayerHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported design layer mode %q", mode)
	}
	field, value := "NAME", any(name)
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "DESIGN_LAYER", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := DesignLayerHeader{fields: row}
	return &DesignLayerHeader{fields: header.ReadFields()}, stats, nil
}
