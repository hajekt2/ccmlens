package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SectionScalars is the immutable SECTION interpretation used by reads. Reads
// apply no normalization to SECTION columns. NULL, empty, whitespace, unknown
// codes and opaque CONTENT remain stored facts; Integer/Text are effective
// presentation only, not stored values.
type SectionScalars struct{ stored rowstore.Row }

func InterpretSection(row rowstore.Row) SectionScalars             { return SectionScalars{stored: cloneRow(row)} }
func (section SectionScalars) StoredFields() rowstore.Row          { return cloneRow(section.stored) }
func (section SectionScalars) Stored(column string) rowstore.Value { return section.stored[column] }
func (section SectionScalars) Present(column string) bool          { _, ok := section.stored[column]; return ok }
func (section SectionScalars) Text(column string) string {
	return scalarReadText(section.Stored(column))
}
func (section SectionScalars) Integer(column string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(section.Text(column)), 10, 64)
	return value
}

func SectionTargetColumns() []string {
	return []string{"OI", "VERSION", "NAME", "DESCRIPTION", "VERSION_STATUS", "CHECKOUTSTATUS", "CHECKOUTUSER", "EDIT_CREATED", "EDIT_LASTEDITED", "RULE_OI", "DESIGNPAGE_OI", "FLOWTARGETTYPE", "JURISDICTIONUSE", "NAMEDFLOW_OI", "MESSTYPE_OI", "EDITABLE_PROP_OI", "FRAMEUSAGE", "DATASECTIONUSE", "DATASECTIONNAME", "AGGR_GROUP", "CAN_AGGREGATE", "MAX_ALLOWED_PARAS", "SEC_NAME_NODE_LOC"}
}

// SelectSection retains description's stored-name matching and VERSION/OI
// ordering, with strict approved absence. Only description transfers CONTENT.
func (model *Model) SelectSection(ctx context.Context, name string, mode VersionMode) (*SectionScalars, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported section mode %q", mode)
	}
	predicate := rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}}
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		if oi < math.MinInt32 || oi > math.MaxInt32 {
			return nil, LoadStats{}, nil
		}
		predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	}
	predicate = append(predicate, policy.approvalPredicate("SECTION", true, true)...)
	table, _ := model.catalog.Table("SECTION")
	fields := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		fields[i] = column.Name
	}
	rows, stats, err := model.sectionProjection(ctx, rowstore.Projection{Fields: fields, Predicate: predicate, Limit: 1, Order: []rowstore.OrderTerm{{Column: "VERSION", Descending: true}, {Column: "OI"}}}, false)
	if err != nil || len(rows) == 0 {
		return nil, stats, err
	}
	return &rows[0], stats, nil
}

// SectionTargets retains the tree's first-row-per-OI version choice, its scalar
// transport and absence behavior. It does not load older CONTENT bodies.
func (model *Model) SectionTargets(ctx context.Context, ids []int64, fields []string, mode VersionMode, summary bool) ([]SectionScalars, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported section mode %q", mode)
	}
	ids = referenceIDs(ids)
	if len(ids) == 0 {
		return nil, LoadStats{}, nil
	}
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	predicate := rowstore.Predicate{{Column: "OI", Values: values}}
	predicate = append(predicate, policy.approvalPredicate("SECTION", true, true)...)
	rows, stats, err := model.sectionProjection(ctx, rowstore.Projection{Fields: fields, Predicate: predicate, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION", Descending: true}}}, summary)
	if err != nil {
		return nil, stats, err
	}
	seen := map[int64]bool{}
	var result []SectionScalars
	for _, section := range rows {
		for _, field := range []string{"OI", "VERSION", "VERSION_STATUS", rowstore.SectionContentPresent, rowstore.SectionContentBytes} {
			if !section.Present(field) {
				continue
			}
			if section.Stored(field).IsNull() {
				if summary && (field == "OI" || field == "VERSION") {
					return nil, stats, fmt.Errorf("section target requires non-NULL %s", field)
				}
				continue
			}
			if _, err := strconv.ParseInt(section.Text(field), 10, 64); err != nil {
				return nil, stats, fmt.Errorf("section target %s: %w", field, err)
			}
		}
		oi := section.Integer("OI")
		if !seen[oi] {
			seen[oi] = true
			result = append(result, section)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// SectionRows loads exact owner pairs, never the current version of an owner.
// This also resolves TN206 metadata owners without aliasing MESSAGE (TN21).
func (model *Model) SectionRows(ctx context.Context, fields []string, pairs []ObjectVersion) ([]SectionScalars, LoadStats, error) {
	if len(pairs) == 0 {
		return nil, LoadStats{}, nil
	}
	predicates, err := SelectExactVersion.exactPairPredicates(pairs)
	if err != nil {
		return nil, LoadStats{}, err
	}
	return model.sectionProjection(ctx, rowstore.Projection{Fields: fields, Any: predicates, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}}, false)
}

func (model *Model) sectionProjection(ctx context.Context, projection rowstore.Projection, summary bool) ([]SectionScalars, LoadStats, error) {
	rows, statements, err := model.store.ReadSectionProjection(ctx, projection, summary)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: statements, RowsReturned: len(rows)}
	if err != nil {
		return nil, stats, err
	}
	var result []SectionScalars
	for _, row := range rows {
		result = append(result, InterpretSection(row))
	}
	return result, stats, nil
}
