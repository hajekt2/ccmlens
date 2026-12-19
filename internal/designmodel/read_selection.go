package designmodel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReadSelectionPolicy names the selection contract, not just the public
// latest/approved flag. None changes stored data.
type ReadSelectionPolicy string

const (
	SelectLatest           ReadSelectionPolicy = "latest"
	SelectApprovedStrict   ReadSelectionPolicy = "approved-strict"
	SelectApprovedFallback ReadSelectionPolicy = "approved-fallback"
	SelectExactLatest      ReadSelectionPolicy = "exact-selected-latest"
	SelectExactApproved    ReadSelectionPolicy = "exact-selected-approved"
	SelectExactVersion     ReadSelectionPolicy = "exact-version"
)

// selection makes each caller name its approved contract. VersionMode remains
// the command-facing flag; it does not imply fallback or exactness by itself.
func (mode VersionMode) selection(approved ReadSelectionPolicy) ReadSelectionPolicy {
	switch mode {
	case ModeLatest:
		if approved == SelectExactApproved {
			return SelectExactLatest
		}
		return SelectLatest
	case ModeApproved:
		return approved
	default:
		return ""
	}
}

// ApplicationHistoryVersion reads the mode that names one application history.
// A snapshot of one application history is expressed as the mode "version:N",
// where N is a stored VERSION, which is why it is not a VersionMode constant.
// The prefix and the digits are matched exactly, the way SelectApplication reads
// the mode, so a mode that does not spell it that way is not an exact history.
func ApplicationHistoryVersion(mode string) (int64, bool) {
	text, ok := strings.CutPrefix(mode, "version:")
	if !ok {
		return 0, false
	}
	version, err := strconv.ParseInt(text, 10, 64)
	if err != nil || version <= 0 {
		return 0, false
	}
	return version, true
}

// isExactVersion reports whether mode names one application history.
func (mode VersionMode) isExactVersion() bool {
	_, ok := ApplicationHistoryVersion(string(mode))
	return ok
}

// messageTargetPolicy resolves the MESSAGE target view's selection. A MESSAGE
// reference keeps the target OI and not its version, so an exact application
// history cannot name a message version: the newest row of each referenced OI
// is the only reading it supports, the same answer CurrentHeaders gives the
// rest of an exact snapshot. Approved traversal stays strict and must not take
// the generic reference loader's approved fallback.
func messageTargetPolicy(mode VersionMode) ReadSelectionPolicy {
	if mode.isExactVersion() {
		return SelectLatest
	}
	return mode.selection(SelectApprovedStrict)
}

// Strict reads filter inline rules too. A versionless row carries no VERSION
// and no approval state, so it is selected as a row of a table without the
// column is: approved mode does not filter it. Fallback and header reads keep
// the owner-approved LIBRARYRULE exception. Physical shape is supplied by
// projected readers.
func (policy ReadSelectionPolicy) approvalPredicate(table string, hasVersion, hasStatus bool) rowstore.Predicate {
	if !hasStatus || !hasVersion {
		return nil
	}
	filter := policy == SelectApprovedStrict ||
		(policy == SelectApprovedFallback || policy == SelectExactApproved) && independentlyApproved(table)
	if !filter {
		return nil
	}
	return rowstore.Predicate{{Column: "VERSION_STATUS", Values: []rowstore.Value{rowstore.Int32Value(rowstore.ApprovedVersionStatus)}}}
}

// greatestPerOI pushes selection into SQL without moving a caller's name,
// subtype or limit filters into the candidate history. NULL handling follows
// the projection contract.
func (policy ReadSelectionPolicy) greatestPerOI(table string, hasVersion, hasStatus, includeNull bool) *rowstore.GreatestPerKey {
	if !hasVersion {
		return nil
	}
	return &rowstore.GreatestPerKey{Key: "OI", Column: "VERSION", Predicate: policy.approvalPredicate(table, hasVersion, hasStatus), IncludeNull: includeNull}
}

func (policy ReadSelectionPolicy) fallsBack() bool {
	return policy == SelectApprovedFallback || policy == SelectExactApproved
}

// The owner's approval controls an inline rule, not the rule row's status. This
// is the reference and header contract, not a universal status rule.
func independentlyApproved(table string) bool { return !strings.EqualFold(table, "LIBRARYRULE") }

// exactPairPredicates binds exact relation/snapshot pairs without a
// cross-product or a current-version reselection. It is read-only.
func (policy ReadSelectionPolicy) exactPairPredicates(targets []ObjectVersion) ([]rowstore.Predicate, error) {
	if policy != SelectExactVersion {
		return nil, fmt.Errorf("selection policy %q does not bind exact pairs", policy)
	}
	var predicates []rowstore.Predicate
	for _, target := range targets {
		predicates = append(predicates, rowstore.Predicate{
			{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(target.OI)}},
			{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(target.Version)}},
		})
	}
	return predicates, nil
}

// exactRows preserves snapshot pairs after a bounded cross-product query. It
// deliberately does not reselect the latest or approved row of an identity.
func (policy ReadSelectionPolicy) exactRows(rows []rowstore.Row, targets map[ObjectVersion]bool) ([]rowstore.Row, error) {
	if policy != SelectExactVersion {
		return nil, fmt.Errorf("selection policy %q does not select exact pairs", policy)
	}
	selected := make([]rowstore.Row, 0, len(rows))
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, err
		}
		version, err := int32FromValue(row["VERSION"])
		if err != nil {
			return nil, err
		}
		if targets[ObjectVersion{OI: oi, Version: version}] {
			selected = append(selected, row)
		}
	}
	return selected, nil
}
