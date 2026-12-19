package rowstore

import "context"

// DescriptionReader reads a bounded physical header by OI or NAME. The adapter
// validates the table and lookup field against its catalog before building SQL.
// Physical metadata, not catalog versioning, controls optional approval and
// ordering columns. A missing row is nil; these are not complete stored rows.
type DescriptionReader interface {
	ReadDescription(context.Context, string, string, any, bool) (PhysicalRow, uint64, error)
	// ReadOrderedDescription also returns the driver column order without a metadata query.
	ReadOrderedDescription(context.Context, string, string, any, bool) (PhysicalRow, []string, uint64, error)
}
