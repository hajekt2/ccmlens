package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// RegionalSettingsHeader contains stored locale facts, not effective OS values.
type RegionalSettingsHeader struct{ supportHeader }

func (model *Model) RegionalSettingsDescription(ctx context.Context, name string, mode VersionMode) (*RegionalSettingsHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	if mode.selection(SelectApprovedStrict) == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported regional settings mode %q", mode)
	}
	field, value := "NAME", any(name)
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, columns, n, err := model.store.ReadRegionalSettingsDescription(ctx, field, value, mode == ModeApproved)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	if _, err := storedReadInteger(row, "OI"); err != nil {
		return nil, stats, err
	}
	if _, err := storedReadInteger(row, "VERSION"); err != nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	return &RegionalSettingsHeader{supportHeader{fields: clonePhysicalRow(row), columns: columns}}, stats, nil
}

// EncodingSourceHeader preserves ENCODING_SOURCE as opaque bytes. It is
// referenced by a user encoding; this read does not decode it.
type EncodingSourceHeader struct{ fields rowstore.PhysicalRow }

func (header EncodingSourceHeader) ReadFields() rowstore.PhysicalRow {
	return clonePhysicalRow(header.fields)
}

// UserEncodingDetails is a stored-fact family view. Deltas retain exact owner
// versions and sequence order, without interpreting mapping or precision codes.
// Its pooled reads are not a transaction-consistent snapshot.
type UserEncodingDetails struct {
	Header *UserEncodingHeader
	Deltas []UserEncodingDelta
	Base   *EncodingSourceHeader
}

// ReadUserEncoding fails on an absent selected header, missing referenced base,
// or malformed required identity. An existing encoding may have no delta rows.
func (model *Model) ReadUserEncoding(ctx context.Context, name string, mode VersionMode) (*UserEncodingDetails, LoadStats, error) {
	if mode.selection(SelectApprovedStrict) == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported user encoding mode %q", mode)
	}
	header, stats, err := model.UserEncodingDescription(ctx, name, mode)
	if err != nil {
		return nil, stats, err
	}
	if header == nil {
		return nil, stats, fmt.Errorf("USER_ENCODING %q not found in %s mode", name, mode)
	}
	fields := header.ReadFields()
	oi, err := storedReadInteger(fields, "OI")
	if err != nil {
		return nil, stats, err
	}
	version, err := storedReadInteger(fields, "VERSION")
	if err != nil {
		return nil, stats, err
	}
	baseOI, err := storedReadInteger(fields, "BASE_ENCODING_OI")
	if err != nil {
		return nil, stats, err
	}
	rows, n, err := model.store.ReadUserEncodingDeltas(ctx, oi, version)
	stats.Batches++
	stats.Statements += n
	if err != nil {
		return nil, stats, err
	}
	stats.RowsRead += len(rows)
	stats.RowsReturned += len(rows)
	deltas, err := userEncodingDeltas(rows, oi, version)
	if err != nil {
		return nil, stats, err
	}
	base, n, err := model.store.ReadEncodingSourceDescription(ctx, int64(baseOI))
	stats.Batches++
	stats.Statements += n
	if err != nil {
		return nil, stats, err
	}
	if base == nil {
		return nil, stats, fmt.Errorf("USER_ENCODING OI %d VERSION %d references missing BASE_ENCODING OI %d", oi, version, baseOI)
	}
	if actual, err := storedReadInteger(base, "OI"); err != nil || actual != baseOI {
		return nil, stats, fmt.Errorf("referenced BASE_ENCODING identity mismatch: wanted %d, got %v (%v)", baseOI, base["OI"], err)
	}
	stats.RowsRead++
	stats.RowsReturned++
	return &UserEncodingDetails{Header: header, Deltas: deltas, Base: &EncodingSourceHeader{fields: clonePhysicalRow(base)}}, stats, nil
}

func storedReadInteger(fields rowstore.PhysicalRow, column string) (int32, error) {
	value, ok := fields[column]
	if !ok || value == nil {
		return 0, fmt.Errorf("missing required stored integer %s", column)
	}
	integer, err := strconv.ParseInt(fmt.Sprint(value), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("malformed stored integer %s: %w", column, err)
	}
	return int32(integer), nil
}
