package designmodel

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strconv"
	"strings"
)

// CascadingStyleHeader retains physical NULL, empty/whitespace, unknown fields and
// opaque bytes. It supplies neither effective CSS defaults nor stored values.
type CascadingStyleHeader struct{ fields rowstore.PhysicalRow }

func (header CascadingStyleHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) CascadingStyleDescription(ctx context.Context, name string, mode VersionMode) (*CascadingStyleHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported cascading style mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero remains a name; only wide IDs use the bounded read.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "CASCADING_STYLE", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := CascadingStyleHeader{fields: row}
	return &CascadingStyleHeader{fields: header.ReadFields()}, stats, nil
}
