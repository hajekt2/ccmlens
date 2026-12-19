package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// PaperLanguageUses retains the exact owner identity named by COMPONENT or
// PAGEFRAME. It never reselects a newer owner. The adapter filters approval
// before applying the request's row bound, so a bound cannot drop a row the
// mode admits while keeping one it rejects.
func (model *Model) PaperLanguageUses(ctx context.Context, request rowstore.PaperLanguageUsesRequest) ([]rowstore.PhysicalRow, LoadStats, error) {
	rows, n, err := model.store.ReadPaperLanguageUses(ctx, request)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
