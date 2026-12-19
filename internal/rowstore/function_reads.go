package rowstore

import "context"

// FunctionReader projects FUNCTION headers and owned/incoming relations without
// loading complete stored rows. Physical headers retain unknown columns and
// driver timestamps for the raw-column presentation.
type FunctionReader interface {
	ReadFunctionDescription(context.Context, Predicate) (PhysicalRow, uint64, error)
	ReadFunctionProjection(context.Context, string, Projection) ([]Row, uint64, error)
	ReadFunctionSelectedVersions(context.Context, Predicate) ([]Row, uint64, error)
	ReadFunctionLastEdits(context.Context, Predicate, bool) ([]PhysicalRow, uint64, error)
	// ReadFunctionComponentUses reads the components that name one function. Its
	// last int is the row bound: it caps the rows the read returns, and zero
	// returns every row. A caller that publishes a bounded list asks for one row
	// more than it publishes, so the row it drops is what says the list is
	// partial; a caller that must answer completely, such as object where-used,
	// passes zero. content asks for the payload projection: a grouped statement
	// that aggregates a payload expression reads every payload it groups, so a
	// caller that publishes no content bytes answers faster without it.
	ReadFunctionComponentUses(context.Context, int32, bool, map[string]string, bool, int, bool) ([]Row, uint64, error)
	ReadFunctionComponentPresence(context.Context) (bool, uint64, error)
}
