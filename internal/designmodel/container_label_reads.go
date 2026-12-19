package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ContainerLabelHeader is a scalar read projection, not a complete stored row.
// CONTAINER_LABEL has no VERSION or VERSION_STATUS. Both description modes
// select the same header; references and usage remain on-demand views.
type ContainerLabelHeader struct {
	OI                          int32
	Name, Description, FolderOI rowstore.Value
	fields                      rowstore.Row
}

// ReadFields returns a copy of the typed fields for the published raw-column view.
func (header ContainerLabelHeader) ReadFields() rowstore.Row { return cloneRow(header.fields) }

// ContainerLabelByName selects the lowest OI using backend name comparison rules.
// A nil header means absence. Lookup strings are not constrained by stored width.
func (model *Model) ContainerLabelByName(ctx context.Context, name string) (*ContainerLabelHeader, LoadStats, error) {
	return model.readContainerLabelHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}})
}

func (model *Model) ContainerLabelByOI(ctx context.Context, oi int64) (*ContainerLabelHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readContainerLabelHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}})
}

func (model *Model) readContainerLabelHeader(ctx context.Context, predicate rowstore.Predicate) (*ContainerLabelHeader, LoadStats, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin container label header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// All 18 catalog fields are scalar. Preserve their source spelling for
	// --include-raw without loading relations.
	table, _ := model.catalog.Table("CONTAINER_LABEL")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "CONTAINER_LABEL", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read container label header: %w", err)
	}
	var result *ContainerLabelHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("container label header OI: %w", err)
		}
		result = &ContainerLabelHeader{OI: oi, Name: row["NAME"], Description: row["DESCRIPTION"], FolderOI: row["FOLDER_OI"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish container label header read: %w", err)
	}
	done = true
	return result, stats, nil
}
