package designmodel

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strconv"
	"strings"
)

// SearchKeyHeader retains NULL, empty/whitespace, unknown fields and opaque
// bytes. It supplies no effective search-key defaults or complete stored row.
type SearchKeyHeader struct{ fields rowstore.PhysicalRow }

func (header SearchKeyHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) SearchKeyDescription(ctx context.Context, name string, mode VersionMode) (*SearchKeyHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported search key mode %q", mode)
	}
	field, value := "NAME", any(name)
	// Zero remains a name; wide identities keep bounded reads.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, n, err := model.store.ReadDescription(ctx, "E_LIBSEARCHKEY", field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := SearchKeyHeader{fields: row}
	return &SearchKeyHeader{fields: header.ReadFields()}, stats, nil
}
