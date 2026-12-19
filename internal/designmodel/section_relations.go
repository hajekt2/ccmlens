package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// SectionRelation retains a stored owner history and, for polymorphic relations,
// its stored table number. SECTION_X_* has implicit TN206. Never replace a stored TN
// with that implicit number or select the owner's newest version.
type SectionRelation struct {
	Table                          string
	OwnerOI, OwnerVersion, OwnerTN rowstore.Value
	stored                         rowstore.Row
}

func InterpretSectionRelation(table string, row rowstore.Row) SectionRelation {
	tn, present := row["OWNER_TN"]
	if !present && (table == "SECTION_X_SECTION" || table == "SECTION_X_PARA") {
		tn = rowstore.Int32Value(206)
	}
	return SectionRelation{Table: table, OwnerOI: row["OWNER_OI"], OwnerVersion: row["OWNER_VERSION"], OwnerTN: tn, stored: cloneRow(row)}
}
func (relation SectionRelation) StoredFields() rowstore.Row { return cloneRow(relation.stored) }

// SectionRelationRows keeps the relation order, bounds and NULL transport. The
// reader never substitutes a current owner for the stored pair.
func (model *Model) SectionRelationRows(ctx context.Context, spec RelationRead) ([]rowstore.Row, LoadStats, error) {
	rows, stats, err := model.RelationRows(ctx, spec)
	if err != nil {
		return nil, stats, err
	}
	for i, row := range rows {
		rows[i] = InterpretSectionRelation(spec.Table, row).StoredFields()
	}
	return rows, stats, nil
}

// OwnerPlacements selects incoming owner histories for versioned placements
// before view deduplication and mode resolution. It applies no approval fallback to the relation itself.
func (model *Model) OwnerPlacements(ctx context.Context, table string, refOI int64) ([]rowstore.Row, LoadStats, error) {
	return model.RelationOwnerPlacements(ctx, table, "REF_OI", refOI, nil)
}

// RelationOwnerPlacements is OwnerPlacements for a relation that names its
// target through another column. It returns the stored owner pair for every
// row, so a caller that resolves an owner to a selected version can keep only
// the rows that version actually owns. A polymorphic reference column keeps the
// class of its target in a second column; the caller passes that term as
// `filter`, because a row naming another class with this number does not name
// this object.
func (model *Model) RelationOwnerPlacements(ctx context.Context, table, column string, refOI int64, filter rowstore.Predicate) ([]rowstore.Row, LoadStats, error) {
	if !variableReadLong(refOI) {
		return nil, LoadStats{}, nil
	}
	fields := []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"}
	validated := append([]string{column}, fields...)
	for _, term := range filter {
		validated = append(validated, term.Column)
	}
	if err := model.relationLongFields(table, validated); err != nil {
		return nil, LoadStats{}, err
	}
	predicate := append(rowstore.Predicate{{Column: column, Values: []rowstore.Value{rowstore.Int32Value(int32(refOI))}}}, filter...)
	return model.readIdentityProjection(ctx, table, rowstore.Projection{Fields: fields, TextFields: fields, Predicate: predicate, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION", Descending: true}, {Column: "SEQ_NUM"}}})
}

// SectionReferencingRows is the all-history owner-column read used to name
// inline rules. Conflicting names and view caps remain projection policies.
func (model *Model) SectionReferencingRows(ctx context.Context, column string, ids []int64, fields []string) ([]SectionScalars, LoadStats, error) {
	if err := model.relationLongFields("SECTION", []string{column}); err != nil {
		return nil, LoadStats{}, err
	}
	ids = referenceIDs(ids)
	if len(ids) == 0 {
		return nil, LoadStats{}, nil
	}
	values := make([]rowstore.Value, len(ids))
	for i, id := range ids {
		values[i] = rowstore.Int32Value(int32(id))
	}
	return model.sectionProjection(ctx, rowstore.Projection{Fields: fields, Predicate: rowstore.Predicate{{Column: column, Values: values}}}, false)
}
