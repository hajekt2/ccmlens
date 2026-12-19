package designmodel

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ApplicationOwner keeps the relation's sequence and exact owner version.
// Its application facts use the same interpretation as description.
type ApplicationOwner struct {
	Sequence    int64
	Application ApplicationScalars
}

// ApplicationOwnerOrder carries the four keys that place one entry in a
// published list of the applications that own a relation row.
//
// The published order is the same on every backend: application NAME compared
// as bytes, then application VERSION, then application OI, then the relation
// row's own SEQ_NUM. No SQL engine can supply that comparison. SQLite compares
// text bytes, Jet folds case and sorts non-ASCII text by locale, and a SQL
// Server repository follows its own collation, so an adapter that ordered by
// NAME would print one list per backend. The adapters therefore order only by
// keys every engine compares identically, and this layer publishes the order.
type ApplicationOwnerOrder struct {
	Name    string
	Version int64
	OI      int64
	Seq     int64
}

// CompareApplicationOwnerOrder returns a negative number, zero, or a positive
// number as its first entry precedes, ties, or follows its second in the
// published order. The name comparison is Go's string comparison, which
// compares bytes: "Zebra" precedes "alpha", and "A10" precedes "A2".
func CompareApplicationOwnerOrder(a, b ApplicationOwnerOrder) int {
	if result := cmp.Compare(a.Name, b.Name); result != 0 {
		return result
	}
	if result := cmp.Compare(a.Version, b.Version); result != 0 {
		return result
	}
	if result := cmp.Compare(a.OI, b.OI); result != 0 {
		return result
	}
	return cmp.Compare(a.Seq, b.Seq)
}

// SortApplicationOwners puts items into the published application-owner order.
// It is stable, so entries that tie on all four keys keep the order the backend
// returned; they carry the same name, version, OI and sequence either way.
func SortApplicationOwners[T any](items []T, order func(T) ApplicationOwnerOrder) {
	slices.SortStableFunc(items, func(a, b T) int {
		return CompareApplicationOwnerOrder(order(a), order(b))
	})
}

func (model *Model) ApplicationOwners(ctx context.Context, relation string, reference int64, mode VersionMode) ([]ApplicationOwner, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported application owner mode %q", mode)
	}
	rows, statements, err := model.store.ReadApplicationOwners(ctx, rowstore.ApplicationOwnerRead{RelationTable: relation, ReferenceOI: reference, Approved: len(policy.approvalPredicate("APPLICATION", true, true)) != 0})
	stats := LoadStats{Batches: 1, Statements: statements, RowsRead: len(rows)}
	if err != nil {
		return nil, stats, err
	}
	var result []ApplicationOwner
	for _, row := range rows {
		app := InterpretApplication(row)
		result = append(result, ApplicationOwner{Sequence: app.Integer("SEQ_NUM"), Application: app})
	}
	SortApplicationOwners(result, func(owner ApplicationOwner) ApplicationOwnerOrder {
		return ApplicationOwnerOrder{Name: owner.Application.Text("NAME"), Version: owner.Application.Integer("VERSION"), OI: owner.Application.Integer("OI"), Seq: owner.Sequence}
	})
	stats.RowsReturned = len(result)
	return result, stats, nil
}
