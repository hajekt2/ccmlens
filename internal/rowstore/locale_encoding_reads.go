package rowstore

import "context"

// RegionalSettingsReader retains stored locale fields without applying OS or
// language defaults. Descriptions are read projections, not stored values.
type RegionalSettingsReader interface {
	ReadRegionalSettingsDescription(context.Context, string, any, bool) (PhysicalRow, []string, uint64, error)
}

// UserEncodingReader keeps the selected header, its exact-version deltas, and
// the referenced base separate. Base source bytes remain opaque stored facts;
// this port does not decode them.
type UserEncodingReader interface {
	ReadUserEncodingDescription(context.Context, string, any, bool) (PhysicalRow, []string, uint64, error)
	ReadUserEncodingDeltas(context.Context, int32, int32) ([]Row, uint64, error)
	// Uses select current owners before filtering the encoding reference. This
	// covers EX_DATAFILE, E_VARIABLE and OUTDEV only, not all incoming uses.
	ReadUserEncodingUses(context.Context, string, int32, bool) ([]Row, uint64, error)
	ReadEncodingSourceDescription(context.Context, int64) (PhysicalRow, uint64, error)
}
