package rowstore

import "context"

// BlobStreamStats counts dispatched pooled statements and successfully scanned
// rows/bytes, including rows delivered before an error. Metadata is excluded.
type BlobStreamStats struct {
	Statements uint64
	Rows       int
	Bytes      int64
}

// IntBlobReader streams a registered integer field and non-NULL BLOB field.
// Each callback receives owned bytes that it may retain. The reader does not
// accumulate rows or begin a transaction. It preserves stored int64 ordinals,
// empty bytes, scan errors and cancellation; it applies no visibility policy.
type IntBlobReader interface {
	StreamIntBlob(context.Context, string, string, string, func(int64, []byte) error) (BlobStreamStats, error)
}
