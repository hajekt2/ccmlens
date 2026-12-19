package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// CurrentHeaders selects the first tree header per OI in descending VERSION
// order. Approved selection is strict, including inline rules, with no
// fallback. Missing objects are omitted; views show an empty placeholder.
func (model *Model) CurrentHeaders(ctx context.Context, table string, ids []int64, mode VersionMode) ([]rowstore.CurrentHeader, LoadStats, error) {
	policy := SelectLatest
	if mode == ModeApproved {
		policy = SelectApprovedStrict
	}
	rows, statements, err := model.store.ReadCurrentHeaders(ctx, table, ids, policy.approvalPredicate(table, true, true))
	stats := LoadStats{Batches: 1, Statements: statements, RowsRead: len(rows)}
	if err != nil {
		return nil, stats, err
	}
	seen := map[int64]bool{}
	var result []rowstore.CurrentHeader
	for _, row := range rows {
		if !seen[row.OI] {
			seen[row.OI] = true
			result = append(result, row)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}
