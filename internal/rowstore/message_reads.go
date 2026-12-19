package rowstore

import "context"

// MessageReader keeps MESSAGE traversal projections on the pooled connection
// path. CONTENT is measured in SQL, never fetched just to report presence or
// size. These rows are not complete stored rows.
type MessageReader interface {
	ReadMessageProjection(context.Context, Projection, bool) ([]Row, uint64, error)
	// ReadMessageDescription retains the physical selected row, including
	// unknown columns, for the paragraph raw-column view. It is not a complete
	// stored row.
	ReadMessageDescription(context.Context, Predicate) (PhysicalRow, uint64, error)
	ReadMessageRelationProjection(context.Context, string, Projection) ([]Row, uint64, error)
	ReadMessageFrames(context.Context, []Predicate) ([]Row, bool, uint64, error)
	ReadMessageOwnerFields(context.Context, []string, []Predicate) ([]Row, uint64, error)
	ReadMessageLastEdits(context.Context, Predicate, bool) ([]PhysicalRow, uint64, error)
	ReadMessageLanguages(context.Context, int32, int32) ([]Row, bool, uint64, error)
	ReadMetadataValues(context.Context, MetadataValuesRead) ([]Row, uint64, error)
}

// MetadataValuesRead preserves the polymorphic owner predicate before the row
// bound. Fields names the physically present optional value columns. A missing
// column may display a default but is not a stored fact. Limit caps the
// returned rows and zero returns every row; a caller that publishes a bounded
// list asks for one row more than it publishes.
type MetadataValuesRead struct {
	MetadataOI  int64
	OwnerTables map[string]string
	Approved    bool
	Fields      []string
	Limit       int
}

const MessageContentPresent = "content_present"
const MessageContentBytes = "content_bytes"
