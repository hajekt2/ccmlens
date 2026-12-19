package rowstore

import "context"

// DocumentOwner identifies one exact document history whose child array a batch
// read returns. Version is required: a placement is only meaningful for the
// owner version that stores it.
type DocumentOwner struct{ OI, Version int32 }

// DocumentReader keeps pooled family reads outside domain SQL without adding a
// transaction per read. Projections retain scalar driver spelling; they cannot
// provide exact stored values. RelationTable is one of the two independently
// registered DOCUMENT child arrays, always scoped to owner/version.
type DocumentReader interface {
	ReadDocumentProjection(context.Context, Projection) ([]Row, uint64, error)
	ReadDocumentPlacements(context.Context, string, int32, int32) ([]Row, uint64, error)
	// ReadDocumentPlacementsForOwners answers the same placement rows for many
	// document histories in one statement per bounded batch, carrying
	// OWNER_OI and OWNER_VERSION so the caller can group them again.
	ReadDocumentPlacementsForOwners(context.Context, string, []DocumentOwner) ([]Row, uint64, error)
	CountDocumentPlacements(context.Context, string, int32, int32) (int64, uint64, error)
	ReadDocumentApplicationPlacements(context.Context, int32) ([]Row, uint64, error)
}
