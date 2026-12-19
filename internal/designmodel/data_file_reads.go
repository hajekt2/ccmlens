package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// DataFileHeader retains physical header or auxiliary fields without
// interpreting layouts or references. It is not a complete stored row.
type DataFileHeader struct{ fields rowstore.PhysicalRow }

func (header DataFileHeader) ReadFields() rowstore.PhysicalRow {
	fields := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if bytes, ok := value.([]byte); ok {
			value = append([]byte{}, bytes...)
		}
		fields[field] = value
	}
	return fields
}

func (model *Model) DataFileDescription(ctx context.Context, name string, mode VersionMode) (*DataFileHeader, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported EX_DATAFILE mode %q", mode)
	}
	field, value := "NAME", any(name)
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	row, statements, err := model.store.ReadDataFileDescription(ctx, field, value, policy == SelectApprovedStrict)
	stats := LoadStats{Batches: 1, Statements: statements}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := DataFileHeader{fields: row}
	return &DataFileHeader{fields: header.ReadFields()}, stats, nil
}

// DataFileRows retains NULL and raw scalar spelling separately from displayed settings.
func (model *Model) DataFileRows(ctx context.Context, table string, spec rowstore.DataFileRead) ([]ScalarReadRow, LoadStats, error) {
	rows, n, err := model.store.ReadDataFileProjection(ctx, table, spec)
	return componentScalarRows(rows), LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}
func (model *Model) DataFileLayoutRows(ctx context.Context, read rowstore.DataFileLayoutRead) ([]ScalarReadRow, LoadStats, error) {
	rows, n, err := model.store.ReadDataFileLayout(ctx, read)
	return componentScalarRows(rows), LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}
func (model *Model) DataFileAux(ctx context.Context, oi, version int64) (*DataFileHeader, error) {
	row, _, err := model.store.ReadDataFileAux(ctx, oi, version)
	return &DataFileHeader{fields: row}, err
}
func (model *Model) CountDataFileLayout(ctx context.Context, table string, oi, version int64) (int, error) {
	n, _, err := model.store.CountDataFileLayout(ctx, table, oi, version)
	return n, err
}
