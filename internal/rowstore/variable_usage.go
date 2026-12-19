package rowstore

import "context"

// ComponentReader supplies component references, payloads and inventories.
// Fields name optional physical columns; these reads never supply complete
// stored rows.
type ComponentReader interface {
	// first preserves the nullable lookup: one driver row without SQL ordering.
	// Otherwise all integers are required. Both paths retain database/sql scan
	// diagnostics in field order and return query/cursor errors unwrapped.
	ReadComponentVariableProjection(context.Context, Projection, bool) ([]Row, uint64, error)
	// Component payloads keep nullable text, exact owner keys and owned BLOB bytes.
	ReadComponentProjection(context.Context, string, Projection, bool) ([]Row, uint64, error)
	ReadComponentRelationPresence(context.Context, string) (bool, uint64, error)
	ReadComponentInventory(context.Context, []ComponentInventoryOwner, bool) ([]Row, uint64, error)
	ReadComponentUses(context.Context, ComponentUsesRequest) ([]Row, uint64, error)
}

// VariableUsageReader supplies Variable layout and metadata uses. The model
// selects visibility and owner table numbers, adapters own joins, and the caller
// owns the row cap: Limit zero reads every row, and a caller that publishes a
// bounded list asks for one row more than it publishes.
type VariableUsageReader interface {
	ReadVariableLayout(context.Context, VariableLayoutRead) ([]Row, uint64, error)
	ReadVariableMetadata(context.Context, VariableMetadataRead) ([]Row, uint64, error)
}

// TreeResourceReader supplies traversal resource projections with exact owners.
type TreeResourceReader interface {
	ReadTreeResources(context.Context, TreeResourceRead) ([]Row, uint64, error)
}

// VariableLayoutRead names the variable's mapping rows, or those of the named
// variables of VariableOIs. It returns the row set of the one data-file version
// the mode selects - the newest stored version, or the approved version with
// the newest-version fallback - which is the version `datafile describe`
// returns; a mapping belongs to the data-file version that stores it, otherwise
// every stored version would be its own entry.
type VariableLayoutRead struct {
	Table      string
	VariableOI int64
	// VariableOIs names many variables in one read instead of VariableOI, so a
	// reverse walk reads a whole level of variables in one statement. A caller
	// sets it only when it wants no row cap, because a cap applies to the whole
	// batch.
	VariableOIs []int64
	Fields      []string
	Approved    bool
	// Limit caps the rows the read returns, after the version filter that runs
	// in the statement; zero returns every row. It belongs to the caller because
	// the same read answers describe, which publishes a bounded list, and
	// where-used, which has to name every user.
	Limit int
}

type VariableMetadataRead struct {
	VariableOI  int64
	Fields      []string
	Approved    bool
	OwnerTables map[string]string
	// Limit caps the rows the read returns, after the owner-approval filter that
	// runs in the statement; zero returns every row. A caller that publishes a
	// bounded list asks for one row more than it publishes, so the row it drops
	// is what says the list is partial.
	Limit int
}

// ComponentUsesRequest names catalog columns, not SQL. A relation has no owner
// version; the adapter derives its newest admissible COMPONENT version. Limit
// caps the rows the read returns, after the owner-approval filter that runs in
// the statement; zero returns every row. A caller that publishes a bounded list
// asks for one row more than it publishes, so the row it drops is what says the
// list is partial.
type ComponentUsesRequest struct {
	Column, RelationTable, TargetColumn string
	ReferenceOI                         int64
	// ReferenceOIs names many objects in one read instead of ReferenceOI, so a
	// reverse walk reads a whole level of objects in one statement. A caller sets
	// it only when it wants no row cap, because a cap applies to the whole batch.
	ReferenceOIs []int64
	OwnerTables  map[string]string
	Approved     bool
	Limit        int
	// Content asks for the payload projection. A grouped statement that aggregates
	// a payload expression reads every payload it groups, so a caller that
	// publishes no content bytes answers faster without it.
	Content bool
}

// ComponentInventoryOwner keeps the stored TN spelling for parameter binding.
type ComponentInventoryOwner struct {
	OI, Version int64
	TN          string
}
