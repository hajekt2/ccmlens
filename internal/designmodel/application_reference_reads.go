package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ApplicationReference retains nullable declaration/target facts and scalar
// spelling. Embedded scalar accessors do not apply defaults or compute-time
// normalization, and these projections are not complete stored rows.
type ApplicationReference struct{ ApplicationScalars }

func (model *Model) ApplicationReferences(ctx context.Context, spec rowstore.ApplicationReferenceRead) ([]ApplicationReference, LoadStats, error) {
	rows, n, err := model.store.ReadApplicationReferences(ctx, spec)
	var result []ApplicationReference
	for _, row := range rows {
		result = append(result, ApplicationReference{InterpretApplication(row)})
	}
	return result, LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}
