package rowstore

import "context"

// SourceMetadataReader projects catalog-checked read facts without a
// transaction or a complete stored row. Compiler references retain database/sql
// integer scans.
type SourceMetadataReader interface {
	ReadSourceMetadataProjection(context.Context, string, Projection) ([]Row, uint64, error)
	ReadCodeReferenceProjection(context.Context, string, Projection) ([]Row, uint64, error)
}
