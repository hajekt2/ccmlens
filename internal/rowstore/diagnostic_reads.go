package rowstore

import "context"

// AssetRead selects a complete census or the first exact resource history.
// It does not select a current version or load exact stored values.
type AssetRead struct {
	Table       string
	OI, Version int64
	Exact       bool
}

type EventRead struct {
	OI    int64
	Limit int
}

// DiagnosticReader keeps driver conversions and cursor lifetime in the adapter.
// Visitors receive owned row values and may stop the stream with an error.
type DiagnosticReader interface {
	VisitAssets(context.Context, AssetRead, func(Row) error) (uint64, error)
	ReadEncoding(context.Context, string, int64) ([]Row, uint64, error)
	VisitEvents(context.Context, EventRead, func(Row) error) (uint64, error)
	ReadPayloadProfile(context.Context, string) ([]Row, uint64, error)
	CountDiagnosticRows(context.Context, string) (int64, uint64, error)
	ReadDataFileFormat(context.Context, int64, int64) ([]Row, uint64, error)
}
