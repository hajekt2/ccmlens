package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// LibraryComponentHeader retains the physical header without interpreting its
// opaque CONTENT or owned COMPONENT rows.
type LibraryComponentHeader struct{ fields rowstore.PhysicalRow }

func (header LibraryComponentHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) LibraryComponentDescription(ctx context.Context, name string, mode VersionMode) (*LibraryComponentHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported library component mode %q", mode)
	}
	field, value := "NAME", any(name)
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, statements, err := model.store.ReadLibraryComponentDescription(ctx, field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: statements}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := LibraryComponentHeader{fields: row}
	return &LibraryComponentHeader{fields: header.ReadFields()}, stats, nil
}
