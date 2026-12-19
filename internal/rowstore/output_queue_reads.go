package rowstore

import "context"

// OutputQueueReader keeps family selection and pooled scalar reads in adapters.
// Read projections and physical transport values are never complete stored
// rows. Child/usage relations continue through the shared owner/version
// relation ports.
type OutputQueueReader interface {
	ReadOutputQueueProjection(context.Context, Projection) ([]Row, uint64, error)
	ReadOutputQueueDescription(context.Context, Predicate) (PhysicalRow, uint64, error)
	ReadOutputQueueSelectedVersions(context.Context, Predicate) ([]Row, uint64, error)
	ReadOutputQueueLastEdits(context.Context, Predicate, bool) ([]PhysicalRow, uint64, error)
}
