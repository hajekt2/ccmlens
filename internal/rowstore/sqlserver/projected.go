package sqlserver

import (
	"context"
	"errors"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// The projected reader serves raw projections only; it does not read complete
// rows.
var errExactImageUnsupported = errors.New("SQL Server projected reader does not read complete rows")

type projectedStore struct{ rowstore.ReadStore }

var _ rowstore.ReadStore = (*projectedStore)(nil)

func (store projectedStore) Begin(ctx context.Context) (rowstore.Transaction, error) {
	tx, err := store.ReadStore.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return projectedTransaction{Transaction: tx}, nil
}

type projectedTransaction struct{ rowstore.Transaction }

func (tx projectedTransaction) ScanScalarColumns(ctx context.Context, table string, fields, textFields []string, visit func(rowstore.Row) (bool, error)) error {
	scanner, ok := tx.Transaction.(rowstore.ScalarScanner)
	if !ok {
		return exactImageUnsupported(table)
	}
	return scanner.ScanScalarColumns(ctx, table, fields, textFields, visit)
}

func exactImageUnsupported(table string) error {
	return &rowstore.StoreError{Class: rowstore.ErrorUnsupported, Op: "read", Table: table, Err: errExactImageUnsupported}
}

func (projectedTransaction) ReadByPrimaryKey(_ context.Context, table string, _ rowstore.Row) (rowstore.Row, error) {
	return nil, exactImageUnsupported(table)
}
func (projectedTransaction) ReadWhere(_ context.Context, table string, _ rowstore.Predicate, _ int) ([]rowstore.Row, bool, error) {
	return nil, false, exactImageUnsupported(table)
}
