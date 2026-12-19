package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// MessageRelationRows retains the exact relation owner's OI/version and all
// requested stored fields. It never resolves owner visibility or replaces a
// relation version with the current owner header. Presentation owns dedup/caps.
func (model *Model) MessageRelationRows(ctx context.Context, table string, projection rowstore.Projection) ([]MessageOwnedRow, LoadStats, error) {
	ownerTable, err := model.messageRelationOwnerTable(table)
	if err != nil {
		return nil, LoadStats{}, err
	}
	owner, ok := model.catalog.Table(ownerTable)
	if !ok || owner.TableNumber == nil {
		return nil, LoadStats{}, fmt.Errorf("catalog has no MESSAGE relation owner table number")
	}
	relation, ok := model.catalog.Table(table)
	if !ok {
		return nil, LoadStats{}, fmt.Errorf("catalog has no MESSAGE relation %s", table)
	}
	projection.TextFields = nil
	for _, field := range projection.Fields {
		column, ok := relation.Column(field)
		if !ok {
			return nil, LoadStats{}, fmt.Errorf("unknown MESSAGE relation field %s", field)
		}
		if column.Type.Kind != catalog.TypeMemo && column.Type.Kind != catalog.TypeBlob {
			projection.TextFields = append(projection.TextFields, field)
		}
	}
	rows, statements, err := model.store.ReadMessageRelationProjection(ctx, table, projection)
	result := make([]MessageOwnedRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, MessageOwnedRow{fields: cloneRow(row), ownerTN: int32(*owner.TableNumber)})
	}
	return result, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}

// MessageDescription selects the physical paragraph description header. The
// public raw-column view preserves unknown columns. Version selection remains
// strict approved or latest, without fallback. messageRelationOwnerTable
// distinguishes a MESSAGE-owned relation from an incoming relation. Incoming
// owners come from catalog OWNER_OI/VERSION mappings, not the target table or a
// reader's traversal route.
func (model *Model) messageRelationOwnerTable(table string) (string, error) {
	if strings.HasPrefix(table, "MESSAGE_X_") {
		return "MESSAGE", nil
	}
	if table == "SECTION_X_PARA" {
		return "SECTION", nil
	}
	if !strings.HasSuffix(table, "_X_MESSAGE") {
		return "", fmt.Errorf("unsupported MESSAGE relation %s", table)
	}
	owner := ""
	for _, link := range model.catalog.DatabaseRelations() {
		if link.ForeignTable != table {
			continue
		}
		oi, version := false, false
		for _, field := range link.Fields {
			oi = oi || field.Name == "OI" && field.ForeignName == "OWNER_OI"
			version = version || field.Name == "VERSION" && field.ForeignName == "OWNER_VERSION"
		}
		if !oi || !version {
			continue
		}
		if owner != "" && owner != link.Table {
			return "", fmt.Errorf("ambiguous MESSAGE relation owner for %s", table)
		}
		owner = link.Table
	}
	if owner == "" {
		return "", fmt.Errorf("no MESSAGE relation owner is recorded for %s", table)
	}
	return owner, nil
}

func (model *Model) MessageDescription(ctx context.Context, name string, mode VersionMode) (rowstore.PhysicalRow, LoadStats, error) {
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		if oi < math.MinInt32 || oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	policy := SelectLatest
	if mode == ModeApproved {
		policy = SelectApprovedStrict
	}
	predicate = append(predicate, policy.approvalPredicate("MESSAGE", true, true)...)
	row, statements, err := model.store.ReadMessageDescription(ctx, predicate)
	count := 0
	if row != nil {
		count = 1
	}
	return row, LoadStats{Batches: 1, RowsRead: count, RowsReturned: count, Statements: statements}, err
}

// MessageRows retains caller-specific ordering, predicates and strict versus
// fallback selection. Projection rows carry the named fields only, not
// complete stored rows.
// Summary reads CONTENT presence/length without transporting opaque bytes on
// the backends that can express the count; Access transports the payload and
// counts its bytes, because LenB rounds an odd byte count up by one.
func (model *Model) MessageRows(ctx context.Context, projection rowstore.Projection, summary bool) ([]MessageScalars, LoadStats, error) {
	rows, statements, err := model.store.ReadMessageProjection(ctx, projection, summary)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: statements}
	if err != nil {
		return nil, stats, err
	}
	result := make([]MessageScalars, 0, len(rows))
	for _, row := range rows {
		result = append(result, InterpretMessage(row))
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// MessageHistories reads a caller's bounded set without deduplicating
// histories. Approved is strict. Empty mode leaves status unconstrained for
// label and class reads, where disagreement across histories must remain
// visible.
func (model *Model) MessageHistories(ctx context.Context, fields []string, column string, ois []int64, mode VersionMode, order []rowstore.OrderTerm) ([]MessageScalars, LoadStats, error) {
	switch column {
	case "OI", "RULE_OI":
	default:
		return nil, LoadStats{}, fmt.Errorf("unsupported MESSAGE history selector %s", column)
	}
	ids := referenceIDs(ois)
	if len(ids) == 0 {
		return nil, LoadStats{}, nil
	}
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	predicate := rowstore.Predicate{{Column: column, Values: values}}
	if mode == ModeApproved {
		predicate = append(predicate, SelectApprovedStrict.approvalPredicate("MESSAGE", true, true)...)
	}
	return model.MessageRows(ctx, rowstore.Projection{Fields: fields, TextFields: fields, Predicate: predicate, Order: order}, false)
}

// MessageLastEdits retains the driver's stored timestamp value. The projection
// formats wall-clock time; the adapter/model do not invent a zone or a default.
func (model *Model) MessageLastEdits(ctx context.Context, ois []int64, versioned bool) ([]rowstore.PhysicalRow, LoadStats, error) {
	ids := referenceIDs(ois)
	if len(ids) == 0 {
		return nil, LoadStats{}, nil
	}
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	rows, statements, err := model.store.ReadMessageLastEdits(ctx, rowstore.Predicate{{Column: "OI", Values: values}}, versioned)
	return rows, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}

// MessageExactRows reads exact histories already named by a graph or relation.
// It keeps nullable transport scalars separate from complete read projections.
func (model *Model) MessageExactRows(ctx context.Context, fields []string, pairs []ObjectVersion) ([]MessageScalars, LoadStats, error) {
	if len(pairs) == 0 {
		return nil, LoadStats{}, nil
	}
	predicates, err := SelectExactVersion.exactPairPredicates(pairs)
	if err != nil {
		return nil, LoadStats{}, err
	}
	return model.MessageRows(ctx, rowstore.Projection{Fields: fields, TextFields: fields, Any: predicates, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}}, false)
}

// MessageOwnerFields projects reference columns from exact owner/version pairs
// already selected by traversal. It never reselects latest or approved, and
// keeps physical row order before view resolution.
func (model *Model) MessageOwnerFields(ctx context.Context, fields []string, pairs []ObjectVersion) ([]MessageScalars, LoadStats, error) {
	if len(pairs) == 0 {
		return nil, LoadStats{}, nil
	}
	predicates, err := SelectExactVersion.exactPairPredicates(pairs)
	if err != nil {
		return nil, LoadStats{}, err
	}
	rows, statements, err := model.store.ReadMessageOwnerFields(ctx, fields, predicates)
	result := make([]MessageScalars, 0, len(rows))
	for _, row := range rows {
		result = append(result, InterpretMessage(row))
	}
	return result, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}, err
}

// MessageContentSummary measures the exact named owner, not a reselected
// visible version. SQL NULL and an empty non-NULL CONTENT remain different.
func (model *Model) MessageContentSummary(ctx context.Context, oi, version int64) (bool, int64, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version < math.MinInt32 || version > math.MaxInt32 {
		return false, 0, LoadStats{}, nil
	}
	predicate := rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}, {Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(version))}}}
	rows, stats, err := model.MessageRows(ctx, rowstore.Projection{Predicate: predicate, Limit: 1}, true)
	if err != nil || len(rows) == 0 {
		return false, 0, stats, err
	}
	size, err := strconv.ParseInt(rows[0].Text(rowstore.MessageContentBytes), 10, 64)
	return rows[0].Text(rowstore.MessageContentPresent) != "0", size, stats, err
}

// MessageFlowSources retains stored-name ordering across every matching
// history. The view deduplicates only after that ordering.
func (model *Model) MessageFlowSources(ctx context.Context, oi int64, approved bool) ([]MessageScalars, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	policy := SelectLatest
	if approved {
		policy = SelectApprovedStrict
	}
	fields := []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}
	predicate := rowstore.Predicate{{Column: "FLOWTOPAGE_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	predicate = append(predicate, policy.approvalPredicate("MESSAGE", true, true)...)
	return model.MessageRows(ctx, rowstore.Projection{Fields: fields, TextFields: fields, Predicate: predicate, Order: []rowstore.OrderTerm{{Column: "NAME"}, {Column: "VERSION", Descending: true}, {Column: "OI"}}}, false)
}

// MessagePageTypes reports a class only when every nonempty stored history
// agrees. It deliberately does not select latest or approved: class ambiguity
// must remain absent instead of guessing from a traversal route.
func (model *Model) MessagePageTypes(ctx context.Context, ois []int64) (map[int64]int64, LoadStats, error) {
	result := map[int64]int64{}
	conflicting := map[int64]bool{}
	stats := LoadStats{}
	ids := referenceIDs(ois)
	stride := model.referenceBatchSize()
	for start := 0; start < len(ids); start += stride {
		batch := ids[start:min(start+stride, len(ids))]
		values := make([]rowstore.Value, len(batch))
		for i, oi := range batch {
			values[i] = rowstore.Int32Value(int32(oi))
		}
		rows, read, err := model.MessageRows(ctx, rowstore.Projection{Fields: []string{"OI", "MSGPAGETYPE"}, TextFields: []string{"OI", "MSGPAGETYPE"}, Predicate: rowstore.Predicate{{Column: "OI", Values: values}}}, false)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		for _, message := range rows {
			if strings.TrimSpace(message.Text("MSGPAGETYPE")) == "" {
				continue
			}
			oi, _ := strconv.ParseInt(strings.TrimSpace(message.Text("OI")), 10, 64)
			kind, _ := strconv.ParseInt(strings.TrimSpace(message.Text("MSGPAGETYPE")), 10, 64)
			if old, seen := result[oi]; seen && old != kind {
				conflicting[oi] = true
			}
			result[oi] = kind
		}
	}
	for oi := range conflicting {
		delete(result, oi)
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// order. The view keeps the first per OI. Approved traversal is strict; it must
// not reuse the generic reference loader's approved fallback.
func (model *Model) MessageTargets(ctx context.Context, fields []string, ois []int64, mode VersionMode) ([]MessageScalars, LoadStats, error) {
	ids := referenceIDs(ois)
	if len(ids) == 0 {
		return nil, LoadStats{}, nil
	}
	policy := messageTargetPolicy(mode)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unknown MESSAGE target mode %q", mode)
	}
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	predicate := rowstore.Predicate{{Column: "OI", Values: values}}
	predicate = append(predicate, policy.approvalPredicate("MESSAGE", true, true)...)
	return model.MessageRows(ctx, rowstore.Projection{Fields: fields, Predicate: predicate, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION", Descending: true}}}, true)
}
