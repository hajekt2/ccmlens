package rowstore

import "context"

// DataFileReader reads stored datafile headers, owned layouts and mapping
// facts. These are not complete stored rows.
type DataFileReader interface {
	ReadDataFileDescription(context.Context, string, any, bool) (PhysicalRow, uint64, error)
	ReadDataFileAux(context.Context, int64, int64) (PhysicalRow, uint64, error)
	ReadDataFileProjection(context.Context, string, DataFileRead) ([]Row, uint64, error)
	ReadDataFileLayout(context.Context, DataFileLayoutRead) ([]Row, uint64, error)
	CountDataFileLayout(context.Context, string, int64, int64) (int, uint64, error)
}

// DataFileLayoutRead selects one page of an owned data-file layout, ordered by
// record and then by column or tag sequence. Offset and Limit page that order;
// Limit is required because the layout of a large file is not bounded and a
// caller that does not want the whole list must say how much it wants.
type DataFileLayoutRead struct {
	XML     bool
	OI      int64
	Version int64
	Offset  int
	Limit   int
}

// DataFileRead uses int64 read keys.
type DataFileRead struct {
	Fields      []string
	Order       []OrderTerm
	OwnerColumn string
	Owners      []int64
	Version     *int64
	Raw         bool
}
