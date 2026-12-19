package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ExactVersionExists reports whether one exact (OI, VERSION) row is present.
//
// It selects the identity columns only, so it is an existence check rather than
// a description or a complete row. A public describe of an exact version uses
// it to distinguish an absent identity from a read that failed, without
// inferring a version selection rule the caller did not ask for.
func (model *Model) ExactVersionExists(ctx context.Context, tableName string, oi, version int32) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	table, ok := model.catalog.Table(tableName)
	if !ok {
		return false, fmt.Errorf("catalog has no table %q", tableName)
	}
	if oi <= 0 || version <= 0 {
		return false, fmt.Errorf("exact %s identity requires positive OI and VERSION", table.Name)
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin %s identity read: %w", table.Name, err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, more, err := tx.ReadFieldsWhere(ctx, table.Name, []string{"OI", "VERSION"}, rowstore.Predicate{
		{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}},
		{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(version)}},
	}, 1)
	if err != nil {
		return false, fmt.Errorf("read %s identity: %w", table.Name, err)
	}
	if err := tx.Rollback(); err != nil {
		return false, fmt.Errorf("finish %s identity read: %w", table.Name, err)
	}
	return len(rows) == 1 && !more, nil
}
