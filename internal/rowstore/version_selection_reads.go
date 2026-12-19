package rowstore

import "context"

// SelectionTransport describes a read representation, not a complete stored row
// or identity rule. Readers do not all decode alike.
type SelectionTransport string

const (
	SelectionInteger64      SelectionTransport = "integer64"
	SelectionCatalogNumeric SelectionTransport = "catalog_numeric"
	SelectionScalarText     SelectionTransport = "scalar_text"
)

// VersionSelectionRead contains only SQL mechanics. The model owns lifecycle
// predicates, identity limits, NULL interpretation, and fallback decisions. OIs
// carries 64-bit bindings, not 32-bit ones. Predicate lets bounded family ports
// delegate unchanged.
type VersionSelectionRead struct {
	Table              string
	OIs                []int64
	Predicate          Predicate
	HasVersion         bool
	ExcludeNullVersion bool
	Transport          SelectionTransport
}

// CurrentHeader is a selected tree header, with NULL scalar values projected as
// zero/empty. It is not a stored row.
type CurrentHeader struct {
	OI, Version int64
	Name        string
}

type VersionSelectionReader interface {
	ReadCurrentHeaders(context.Context, string, []int64, Predicate) ([]CurrentHeader, uint64, error)
	ReadVersionSelection(context.Context, VersionSelectionRead) ([]Row, uint64, error)
	ReadVersionNameCandidates(context.Context, string, []string) ([]int64, uint64, error)
}
