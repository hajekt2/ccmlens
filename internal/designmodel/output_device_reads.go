package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// OutputDeviceHeader retains physical facts without inferring stored defaults.
type OutputDeviceHeader struct{ fields rowstore.PhysicalRow }

func (header OutputDeviceHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) OutputDeviceDescription(ctx context.Context, name string, mode VersionMode) (*OutputDeviceHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported output device mode %q", mode)
	}
	field, value := "NAME", any(name)
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "OUTDEV", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := OutputDeviceHeader{fields: row}
	return &OutputDeviceHeader{fields: header.ReadFields()}, stats, nil
}
