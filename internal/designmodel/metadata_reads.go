package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// MetadataHeader retains physical NULL, empty/whitespace, unknown flags and
// opaque text. It supplies no declaration defaults and is not a complete stored
// row.
type MetadataHeader struct{ fields rowstore.PhysicalRow }

func (header MetadataHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) MetadataDescription(ctx context.Context, name string, mode VersionMode) (*MetadataHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported metadata mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero remains a name. A wide identity is still looked up and reads as
	// absent.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "METADATA", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := MetadataHeader{fields: row}
	return &MetadataHeader{fields: header.ReadFields()}, stats, nil
}
