package designmodel

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strconv"
	"strings"
)

// InserterHeader retains NULL, empty text, unknown stored settings and opaque
// bytes. It supplies neither effective device defaults nor stored values.
type InserterHeader struct{ fields rowstore.PhysicalRow }

func (header InserterHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) InserterDescription(ctx context.Context, name string, mode VersionMode) (*InserterHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported inserter mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero remains a name; a wide identity is still looked up and reads as
	// absent.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "INSERT_DEVICE", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := InserterHeader{fields: row}
	return &InserterHeader{fields: header.ReadFields()}, stats, nil
}
