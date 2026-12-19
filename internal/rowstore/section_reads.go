package rowstore

import "context"

// SectionReader preserves pooled scalar and raw description transport. CONTENT
// summaries are computed in the adapter without transferring the BLOB. These
// read projections are never complete stored rows.
type SectionReader interface {
	ReadSectionProjection(context.Context, Projection, bool) ([]Row, uint64, error)
	ReadSectionRelationProjection(context.Context, string, Projection) ([]Row, uint64, error)
}

const (
	SectionContentPresent = "__CONTENT_PRESENT"
	SectionContentBytes   = "__CONTENT_BYTES"
)
