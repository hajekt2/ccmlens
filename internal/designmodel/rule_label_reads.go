package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// RuleLabelOwnerHistoryRows reads every version of the rows of one owner table
// that carry this NAME, keeping only the versions the read mode can show: in
// approved mode a version carrying the approved status, in latest mode every
// version. The named fields come back as projected scalars, so a caller takes the
// rule reference and the VERSION it belongs to from the same row.
//
// A composed rule label names an owner by name, and a design state composes it
// from whichever version of that owner its closure reaches, not only the newest
// one. The rules a superseded version held still wear the same name, so a reader
// who copied a label out of a state may have copied one of two rules, and a caller
// that read only the newest row would answer one of them without saying the other
// exists.
//
// The caller decides which version is current by taking the greatest VERSION per
// owner object, which is the version the mode selects: the newest approved version
// where approval was asked for, and the newest version otherwise.
//
// Selection needs the owner table's own columns: a table with no VERSION has no
// version to filter, and a table with no VERSION_STATUS has no approval to
// require, so an approved read of one returns its rows rather than failing on a
// column the repository does not have.
func (model *Model) RuleLabelOwnerHistoryRows(ctx context.Context, ownerTable string, fields []string, name string, mode VersionMode) ([]ScalarReadRow, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported rule label owner mode %q", mode)
	}
	if len(fields) == 0 {
		return nil, LoadStats{}, fmt.Errorf("rule label owner read requires fields")
	}
	table, ok := model.catalog.Table(ownerTable)
	if !ok {
		return nil, LoadStats{}, fmt.Errorf("catalog has no table %q", ownerTable)
	}
	_, hasVersion := table.Column("VERSION")
	_, hasStatus := table.Column("VERSION_STATUS")
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	predicate = append(predicate, policy.approvalPredicate(table.Name, hasVersion, hasStatus)...)
	projection := rowstore.Projection{
		Fields:     fields,
		TextFields: fields,
		Predicate:  predicate,
	}
	rows, stats, err := model.readIdentityProjection(ctx, table.Name, projection)
	return componentScalarRows(rows), stats, err
}
