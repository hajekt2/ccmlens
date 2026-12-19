package rowstore

import "context"

// LibraryRuleReader projects rule facts without using complete stored rows as
// read DTOs. Caller selection, ordering and bounds remain explicit.
type LibraryRuleReader interface {
	ReadLibraryRuleDescription(context.Context, Predicate) (PhysicalRow, uint64, error)
	ReadLibraryRuleProjection(context.Context, string, Projection) ([]Row, uint64, error)
	ReadLibraryRuleSelectedVersions(context.Context, Predicate) ([]Row, uint64, error)
	ReadLibraryRuleLastEdits(context.Context, Predicate, bool) ([]PhysicalRow, uint64, error)
	// ReadLibraryRuleComponentUses reads the components that name any of the
	// rules it is given, one statement per chunk of the backend's read batch. Its
	// last int is the row bound. The owner-approval filter runs in the statement,
	// so the bound only ever cuts rows the mode admits. Zero returns every row;
	// a caller that publishes a bounded list asks for one row more than it
	// publishes and reports the dropped row as truncation. Many references
	// project the reference column, so the rows split back per rule. The trailing
	// bool asks for the payload projection, as the function read does.
	ReadLibraryRuleComponentUses(context.Context, []int32, string, bool, map[string]string, bool, int, bool) ([]Row, uint64, error)
	ReadLibraryRuleLabelOwners(context.Context, LibraryRuleLabelRequest) ([]Row, uint64, error)
	ReadLibraryRuleComponentPresence(context.Context) (bool, uint64, error)
}

// Label histories deliberately do not select current owners. The request names
// a validated edge and its scope, not a SQL fragment.
//
// Exactly one of OIs and OwnerOIs scopes the read. OIs names the edge's rule
// numbers; OwnerOIs finds the same rows from the owner side, which is how a
// composed rule name reaches a rule - by the owner it names, never by the rule's
// number.
type LibraryRuleLabelRequest struct {
	Table, Column string
	Fields        []string
	OIs           []Value
	// OwnerOIs selects the rows that hang off those owner numbers, by OWNER_OI.
	OwnerOIs    []Value
	LibraryJoin bool
}
