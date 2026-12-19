package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ApprovalProcessRead retains stored catalog types, NULLs and opaque CONTENT.
// These projections are stored facts, not complete stored rows or decoded
// approval semantics. Each call reads one exact identity in one transaction.
type ApprovalProcessRead struct {
	Header rowstore.Row
	Steps  []rowstore.Row
}

type ColorTableRead struct {
	Header    rowstore.Row
	Overrides []rowstore.Row
}

func (model *Model) ReadApprovalProcess(ctx context.Context, oi, version int32) (*ApprovalProcessRead, error) {
	header, children, err := model.readApprovalColorOwner(ctx, "APPROVAL_PROC", oi, &version, "APPROVAL_STEP")
	if err != nil || header == nil {
		return nil, err
	}
	return &ApprovalProcessRead{Header: header, Steps: children}, nil
}

func (model *Model) ReadColorTable(ctx context.Context, oi, version int32) (*ColorTableRead, error) {
	header, children, err := model.readApprovalColorOwner(ctx, "COLOR_TABLE", oi, &version, "COLOR_OVERRIDE")
	if err != nil || header == nil {
		return nil, err
	}
	return &ColorTableRead{Header: header, Overrides: children}, nil
}

// ReadDLFKey returns all catalog fields, including stored CONTENT, without
// decrypting or interpreting key values. A nil row means absence, not an empty key.
func (model *Model) ReadDLFKey(ctx context.Context, oi, version int32) (rowstore.Row, error) {
	header, _, err := model.readApprovalColorOwner(ctx, "DLF_KEY", oi, &version, "")
	return header, err
}

func (model *Model) readApprovalColorOwner(ctx context.Context, table string, oi int32, version *int32, childTable string) (rowstore.Row, []rowstore.Row, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin %s read: %w", table, err)
	}
	defer func() { _ = tx.Rollback() }()
	predicate := rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}}}
	if version != nil {
		predicate = append(predicate, rowstore.Term{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(*version)}})
	}
	rows, err := model.readApprovalColorFields(ctx, tx, table, predicate, 1)
	if err != nil {
		return nil, nil, err
	}
	var header rowstore.Row
	var children []rowstore.Row
	if len(rows) != 0 {
		header = rows[0]
		if childTable != "" {
			owner := rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}}}
			if version != nil {
				owner = append(owner, rowstore.Term{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(*version)}})
			}
			children, err = model.readApprovalColorFields(ctx, tx, childTable, owner, 0)
			if err != nil {
				return nil, nil, err
			}
		}
	}
	if err := tx.Rollback(); err != nil {
		return nil, nil, fmt.Errorf("finish %s read: %w", table, err)
	}
	return header, children, nil
}

func (model *Model) readApprovalColorFields(ctx context.Context, tx rowstore.Transaction, name string, predicate rowstore.Predicate, limit int) ([]rowstore.Row, error) {
	table, ok := model.catalog.Table(name)
	if !ok {
		return nil, fmt.Errorf("unknown approval/color read table %s", name)
	}
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, more, err := tx.ReadFieldsWhere(ctx, name, fields, predicate, limit)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if more {
		return nil, fmt.Errorf("read %s: identity is not unique", name)
	}
	return rows, nil
}
