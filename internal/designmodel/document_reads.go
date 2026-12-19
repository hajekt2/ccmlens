package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SelectDocument retains strict approved selection and backend name comparison.
// Only rows with the requested stored name participate; numeric input names an
// OI. Exact relation/snapshot reads use DocumentRows and never reselect latest.
func (model *Model) SelectDocument(ctx context.Context, name, mode string) (*DocumentScalars, LoadStats, error) {
	policy := SelectLatest
	if mode == "approved" {
		policy = SelectApprovedStrict
	}
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi > 0 {
		if oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	predicate = append(predicate, policy.approvalPredicate("DOCUMENT", true, true)...)
	rows, stats, err := model.readDocumentProjection(ctx, rowstore.Projection{Fields: DocumentPropertyColumns(), Predicate: predicate, Limit: 1, Order: []rowstore.OrderTerm{{Column: "VERSION", Descending: true}, {Column: "OI"}}})
	if err != nil || len(rows) == 0 {
		return nil, stats, err
	}
	// Scan identity and name as non-NULL and integer header fields as nullable.
	// Optional property codes retain raw driver spelling.
	for _, column := range []string{"OI", "VERSION", "VERSION_STATUS", "FOLDER_OI", "CHECKOUTSTATUS"} {
		value := rows[0].Stored(column)
		if value.IsNull() {
			if column == "OI" || column == "VERSION" {
				return nil, stats, fmt.Errorf("document header requires non-NULL %s", column)
			}
			continue
		}
		if _, err := strconv.ParseInt(rows[0].Text(column), 10, 64); err != nil {
			return nil, stats, fmt.Errorf("document header %s: %w", column, err)
		}
	}
	if rows[0].Stored("NAME").IsNull() {
		return nil, stats, fmt.Errorf("document header requires non-NULL NAME")
	}
	return &rows[0], stats, nil
}

// documentHeaderBatchCeiling bounds one header batch.
//
// A batch is a chain of OR-ed (key) pairs, and SQLite reports "Expression tree
// is too large" past a depth of 1000, so the ceiling is below that depth rather
// than at the adapter's parameter limit. It does not change which row answers a
// name: the per-name preference is applied to the rows of whatever batch they
// arrive in.
const documentHeaderBatchCeiling = 400

// DocumentsByName answers SelectDocument for many names in bounded batches.
//
// A name that spells a positive OI selects that OI, exactly as SelectDocument
// reads it, and any other name selects the row the mode's policy prefers. Each
// answer is the row the single-name read returns for that name, so a walk that
// describes one document per name answers identically no matter how the batch is
// cut.
func (model *Model) DocumentsByName(ctx context.Context, names []string, mode string) ([]DocumentScalars, LoadStats, error) {
	policy := SelectLatest
	if mode == "approved" {
		policy = SelectApprovedStrict
	}
	approval := policy.approvalPredicate("DOCUMENT", true, true)
	var oiValues, nameValues []rowstore.Value
	seenOI, seenName := map[int64]bool{}, map[string]bool{}
	for _, name := range names {
		if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi > 0 {
			if oi > math.MaxInt32 || seenOI[oi] {
				continue
			}
			seenOI[oi] = true
			oiValues = append(oiValues, rowstore.Int32Value(int32(oi)))
			continue
		}
		if seenName[name] {
			continue
		}
		seenName[name] = true
		nameValues = append(nameValues, rowstore.TextValue(name))
	}

	stats := LoadStats{}
	var result []DocumentScalars
	read := func(values []rowstore.Value, column string, order []rowstore.OrderTerm, key string) error {
		stride := model.referenceBatchSize()
		if stride > documentHeaderBatchCeiling {
			stride = documentHeaderBatchCeiling
		}
		seen := map[string]bool{}
		for start := 0; start < len(values); start += stride {
			end := min(start+stride, len(values))
			predicate := rowstore.Predicate{{Column: column, Values: values[start:end]}}
			projection := rowstore.Projection{Fields: DocumentPropertyColumns(), Predicate: append(predicate, approval...), Order: order}
			rows, batchStats, err := model.readDocumentProjection(ctx, projection)
			stats.Batches += batchStats.Batches
			stats.RowsRead += batchStats.RowsRead
			stats.Statements += batchStats.Statements
			if err != nil {
				return err
			}
			for _, row := range rows {
				identity := row.Text(key)
				if seen[identity] {
					continue
				}
				seen[identity] = true
				result = append(result, row)
			}
		}
		return nil
	}
	if err := read(nameValues, "NAME", []rowstore.OrderTerm{{Column: "NAME"}, {Column: "VERSION", Descending: true}, {Column: "OI"}}, "NAME"); err != nil {
		return nil, stats, err
	}
	if err := read(oiValues, "OI", []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION", Descending: true}}, "OI"); err != nil {
		return nil, stats, err
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// DocumentPreviewFields reads the named fields of the exact version, or of the
// newest version when version is not positive. It returns the named fields
// only, not complete rows.
func (model *Model) DocumentPreviewFields(ctx context.Context, fields []string, oi, version int64) ([]DocumentScalars, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	predicate := rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	projection := rowstore.Projection{Fields: fields, Predicate: predicate}
	if version > 0 {
		projection.Predicate = append(projection.Predicate, rowstore.Term{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(version))}})
	} else {
		projection.Limit = 1
		projection.Order = []rowstore.OrderTerm{{Column: "VERSION", Descending: true}}
	}
	return model.readDocumentProjection(ctx, projection)
}

// DocumentRuleOwners reads every stored version's rule/name pair, without
// selecting current/approved versions. Label composition stays in the view.
func (model *Model) DocumentRuleOwners(ctx context.Context, ids []int64) ([]DocumentScalars, LoadStats, error) {
	var values []rowstore.Value
	for _, id := range ids {
		if id >= math.MinInt32 && id <= math.MaxInt32 {
			values = append(values, rowstore.Int32Value(int32(id)))
		}
	}
	if len(values) == 0 {
		return nil, LoadStats{}, nil
	}
	return model.readDocumentProjection(ctx, rowstore.Projection{Fields: []string{"RULE_OI", "NAME"}, Predicate: rowstore.Predicate{{Column: "RULE_OI", Values: values}}})
}

// DocumentRows reads only the named exact owner/version pairs. It never
// reselects Latest or Approved versions for snapshot/relation consumers.
func (model *Model) DocumentRows(ctx context.Context, fields []string, pairs []ObjectVersion) ([]DocumentScalars, LoadStats, error) {
	if len(pairs) == 0 {
		return nil, LoadStats{}, nil
	}
	predicates, err := SelectExactVersion.exactPairPredicates(pairs)
	if err != nil {
		return nil, LoadStats{}, err
	}
	return model.readDocumentProjection(ctx, rowstore.Projection{Fields: fields, Any: predicates, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}})
}

func (model *Model) readDocumentProjection(ctx context.Context, projection rowstore.Projection) ([]DocumentScalars, LoadStats, error) {
	projection.TextFields = append([]string(nil), projection.Fields...)
	rows, statements, err := model.store.ReadDocumentProjection(ctx, projection)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}
	if err != nil {
		return nil, stats, err
	}
	var result []DocumentScalars
	for _, row := range rows {
		result = append(result, InterpretDocument(row))
	}
	return result, stats, nil
}

// DocumentPlacements returns the exact version's complete stored child array,
// preserving duplicates, gaps and scalar codes. Targets resolve separately.
func (model *Model) DocumentPlacements(ctx context.Context, table string, oi, version int64) ([]DocumentScalars, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version < math.MinInt32 || version > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	rows, statements, err := model.store.ReadDocumentPlacements(ctx, table, int32(oi), int32(version))
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}
	if err != nil {
		return nil, stats, err
	}
	var result []DocumentScalars
	for _, row := range rows {
		for _, column := range []string{"SEQ_NUM", "REF_OI"} {
			if row[column].IsNull() {
				return nil, stats, fmt.Errorf("DOCUMENT placement requires non-NULL %s", column)
			}
			if _, err := strconv.ParseInt(scalarReadText(row[column]), 10, 64); err != nil {
				return nil, stats, err
			}
		}
		result = append(result, InterpretDocument(row))
	}
	return result, stats, nil
}

// DocumentPlacementsForOwners returns each exact history's complete stored
// child array in one bounded batch, preserving duplicates, gaps and scalar
// codes. Rows carry OWNER_OI and OWNER_VERSION so the caller can regroup them;
// each owner keeps its stored sequence order.
func (model *Model) DocumentPlacementsForOwners(ctx context.Context, table string, pairs []ObjectVersion) ([]DocumentScalars, LoadStats, error) {
	owners := make([]rowstore.DocumentOwner, 0, len(pairs))
	for _, pair := range pairs {
		owners = append(owners, rowstore.DocumentOwner{OI: pair.OI, Version: pair.Version})
	}
	if len(owners) == 0 {
		return nil, LoadStats{}, nil
	}
	rows, statements, err := model.store.ReadDocumentPlacementsForOwners(ctx, table, owners)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}
	if err != nil {
		return nil, stats, err
	}
	var result []DocumentScalars
	for _, row := range rows {
		// The owner pair is what lets the caller regroup the batch; NULL in
		// either makes the row unattributable. Whether the placement itself
		// may be NULL stays the child array's own rule, checked by the caller
		// exactly as the per-owner read checks it.
		for _, column := range []string{"OWNER_OI", "OWNER_VERSION"} {
			if row[column].IsNull() {
				return nil, stats, fmt.Errorf("DOCUMENT placement requires non-NULL %s", column)
			}
			if _, err := strconv.ParseInt(scalarReadText(row[column]), 10, 64); err != nil {
				return nil, stats, err
			}
		}
		result = append(result, InterpretDocument(row))
	}
	return result, stats, nil
}

// DocumentApplicationPlacements preserves all incoming owner/version pairs.
// Access presentation resolves these exact application versions, not latest.
func (model *Model) DocumentApplicationPlacements(ctx context.Context, oi int64) ([]DocumentScalars, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	rows, statements, err := model.store.ReadDocumentApplicationPlacements(ctx, int32(oi))
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: statements}
	if err != nil {
		return nil, stats, err
	}
	var result []DocumentScalars
	for _, row := range rows {
		for _, column := range []string{"SEQ_NUM", "OWNER_OI", "OWNER_VERSION"} {
			if row[column].IsNull() {
				return nil, stats, fmt.Errorf("DOCUMENT application placement requires non-NULL %s", column)
			}
			if _, err := strconv.ParseInt(scalarReadText(row[column]), 10, 64); err != nil {
				return nil, stats, err
			}
		}
		result = append(result, InterpretDocument(row))
	}
	return result, stats, nil
}

func (model *Model) CountDocumentPlacements(ctx context.Context, table string, oi, version int64) (int64, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 || version < math.MinInt32 || version > math.MaxInt32 {
		return 0, LoadStats{}, nil
	}
	count, statements, err := model.store.CountDocumentPlacements(ctx, table, int32(oi), int32(version))
	return count, LoadStats{Batches: 1, RowsRead: 1, RowsReturned: 1, Statements: statements}, err
}
