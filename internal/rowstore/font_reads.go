package rowstore

import "context"

// FontRunReader performs pooled scalar FONT projections for run enrichment. It
// adds no transaction and supplies no complete rows. Limits and predicates are
// catalog-validated; Blob/Memo/unknown fields are refused. Returned statement
// counts include failed dispatches and are already included in the client's
// query counter.
type FontRunReader interface {
	ReadFontRunProjection(context.Context, Projection) ([]Row, uint64, error)
}
