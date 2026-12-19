package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.SourceMetadataReader = (*Store)(nil)

func (store *Store) ReadSourceMetadataProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	return store.readScalarProjection(ctx, table, projection, projection.Limit == 1, false, nil, scalarProjectionScan{rawFields: projection.Fields, metadata: true, quoteOffsets: true})
}
func (store *Store) ReadCodeReferenceProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	switch table {
	case "EFUNC_X_VAR", "EFUNC_X_FUNC", "E_VAR_X_E_VAR", "E_VAR_X_FUNC":
	default:
		return nil, 0, fmt.Errorf("unsupported source reference table %s", table)
	}
	projection.Fields = []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "OFFSET", "LENGTH"}
	return store.readScalarProjection(ctx, table, projection, false, true, nil, scalarProjectionScan{nullableFields: projection.Fields[2:], metadata: true, quoteOffsets: true})
}
