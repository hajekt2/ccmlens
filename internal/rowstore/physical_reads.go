package rowstore

import "context"

// PhysicalRow retains the driver values and physical column spelling of a
// diagnostic projection, including fields absent from the catalog. It is not a
// typed row. NULL and empty values remain distinct.
type PhysicalRow map[string]any

// PhysicalReader inspects selected relations without a full schema scan. Names
// are quoted by the adapter, not interpreted as SQL. Counts and column layouts
// do not load payload bytes. An empty field list projects all physical columns;
// limit zero reads all matching rows in driver order. This explicit unbounded
// option is used for the small EVERSION history, never for repository object or
// payload enumeration. Returned statement counts include failed dispatches and
// are already included in the client's query counter. The schema inspector
// retains its separate canonicalized contract.
type PhysicalReader interface {
	DescribePhysicalTable(context.Context, string) ([]string, uint64, error)
	CountPhysicalRows(context.Context, string) (int64, uint64, error)
	ReadPhysicalRows(context.Context, string, []string, int) ([]PhysicalRow, uint64, error)
}
