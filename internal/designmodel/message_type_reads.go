package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// MessageTypeHeader is a scalar read projection, not a complete stored row.
// MESSAGETYPE has neither VERSION nor VERSION_STATUS; both description modes
// select the same header. Relations remain on-demand views in exstream.
type MessageTypeHeader struct {
	OI                          int32
	Name, Description, FolderOI rowstore.Value
	fields                      rowstore.Row
}

// ReadFields returns a copy of the typed fields for the published raw-column view.
func (header MessageTypeHeader) ReadFields() rowstore.Row { return cloneRow(header.fields) }

// MessageTypeByName selects the lowest OI using backend name comparison rules.
// A nil header means absence. No stored-width constraint applies to a lookup.
func (model *Model) MessageTypeByName(ctx context.Context, name string) (*MessageTypeHeader, LoadStats, error) {
	return model.readMessageTypeHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}})
}

func (model *Model) MessageTypeByOI(ctx context.Context, oi int64) (*MessageTypeHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readMessageTypeHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}})
}

func (model *Model) readMessageTypeHeader(ctx context.Context, predicate rowstore.Predicate) (*MessageTypeHeader, LoadStats, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin message type header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	// All 22 catalog fields are scalar. Keep source spelling for --include-raw,
	// without CONTENT or relations.
	table, _ := model.catalog.Table("MESSAGETYPE")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, _, err := tx.ReadFieldsWhere(ctx, "MESSAGETYPE", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read message type header: %w", err)
	}
	var result *MessageTypeHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("message type header OI: %w", err)
		}
		result = &MessageTypeHeader{OI: oi, Name: row["NAME"], Description: row["DESCRIPTION"], FolderOI: row["FOLDER_OI"], fields: row}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish message type header read: %w", err)
	}
	done = true
	return result, stats, nil
}
