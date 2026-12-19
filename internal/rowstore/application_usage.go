package rowstore

import "context"

// ApplicationOwnerReader projects applications named by exact relation owner
// pairs. The adapter owns the join; the model owns visibility and interpretation.
// No current-version reselection and no CONTENT transport occur here.
type ApplicationOwnerReader interface {
	// ReadApplicationProjection performs a single pooled projected read, within
	// the APPLICATION statement and transaction budgets.
	ReadApplicationProjection(context.Context, Projection) ([]Row, uint64, error)
	ReadApplicationReferences(context.Context, ApplicationReferenceRead) ([]Row, uint64, error)
	// ReadApplicationOwners returns the rows one relation reference selects. The
	// statement orders them by keys every engine compares identically; the
	// published order of the list is the model's, because text collations differ
	// per backend. See ApplicationOwnerOrder in internal/designmodel.
	ReadApplicationOwners(context.Context, ApplicationOwnerRead) ([]Row, uint64, error)
}

type ApplicationOwnerRead struct {
	RelationTable string
	ReferenceOI   int64
	Approved      bool
}
