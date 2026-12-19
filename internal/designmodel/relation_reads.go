package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// RelationOwner identifies an exact owner history. Version is ignored only when
// the caller's relation policy omits the version predicate.
type RelationOwner struct{ OI, Version int64 }

// RelationRead names only the four 32-bit relation scalars. It preserves
// duplicates and NULLs; presentation limits and deduplication belong to views.
// BatchSize can set a smaller traversal stride; zero uses the shared reference
// stride. Limit applies to each SQL batch before view filters.
type RelationRead struct {
	Table            string
	Owners           []RelationOwner
	WithVersion      bool
	Fields           []string
	Order            []rowstore.OrderTerm
	NonNullReference bool
	Limit, BatchSize int
}

func (model *Model) RelationRows(ctx context.Context, spec RelationRead) ([]rowstore.Row, LoadStats, error) {
	stats := LoadStats{}
	if spec.Limit < 0 || spec.BatchSize < 0 {
		return nil, stats, fmt.Errorf("invalid relation bound")
	}
	fields := spec.Fields
	if len(fields) == 0 {
		fields = []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI"}
	}
	allowed := map[string]bool{"OWNER_OI": true, "OWNER_VERSION": true, "SEQ_NUM": true, "REF_OI": true}
	selected := map[string]bool{}
	for _, field := range fields {
		if !allowed[field] || selected[field] {
			return nil, stats, fmt.Errorf("unsupported or duplicate relation field %s", field)
		}
		selected[field] = true
	}
	if err := model.relationLongFields(spec.Table, fields); err != nil {
		return nil, stats, err
	}
	owners := make([]RelationOwner, 0, len(spec.Owners))
	seen := map[RelationOwner]bool{}
	for _, owner := range spec.Owners {
		if owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || (spec.WithVersion && (owner.Version < math.MinInt32 || owner.Version > math.MaxInt32)) {
			continue
		}
		if !spec.WithVersion {
			owner.Version = 0
		}
		if !seen[owner] {
			seen[owner] = true
			owners = append(owners, owner)
		}
	}
	// Retain caller first-seen owner order across batches. SQL orders rows
	// within each batch.
	stride := spec.BatchSize
	if stride == 0 {
		stride = model.referenceBatchSize()
	}
	if stride > model.referenceBatchSize() {
		return nil, stats, fmt.Errorf("relation batch exceeds adapter stride")
	}
	order := []rowstore.OrderTerm{{Column: "OWNER_OI"}}
	if spec.WithVersion {
		order = append(order, rowstore.OrderTerm{Column: "OWNER_VERSION"})
	}
	order = append(order, rowstore.OrderTerm{Column: "SEQ_NUM"}, rowstore.OrderTerm{Column: "REF_OI"})
	if len(spec.Order) > 0 {
		order = spec.Order
	}
	var result []rowstore.Row
	for start := 0; start < len(owners); start += stride {
		projection := rowstore.Projection{Fields: fields, TextFields: fields, Limit: spec.Limit, Order: order}
		if spec.NonNullReference {
			projection.NonNull = []string{"REF_OI"}
		}
		for _, owner := range owners[start:min(start+stride, len(owners))] {
			predicate := rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(owner.OI))}}}
			if spec.WithVersion {
				predicate = append(predicate, rowstore.Term{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(owner.Version))}})
			}
			projection.Any = append(projection.Any, predicate)
		}
		rows, read, err := model.readIdentityProjection(ctx, spec.Table, projection)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		result = append(result, rows...)
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// ReferencingOwners selects distinct owner OIs from a relation. It never
// applies owner visibility: the view resolves the mode-specific header.
func (model *Model) ReferencingOwners(ctx context.Context, table, column string, oi int64) ([]int64, LoadStats, error) {
	return model.referencingIDs(ctx, table, column, "OWNER_OI", oi, 0, true)
}

// ReferencingObjectOIs is ReferencingObjects without the 50-row cap, so a
// caller that resolves the selected owner version itself sees every owner.
func (model *Model) ReferencingObjectOIs(ctx context.Context, table, column string, oi int64) ([]int64, LoadStats, error) {
	return model.referencingIDs(ctx, table, column, "OI", oi, 0, true)
}

// ReferencingObjects caps at 50 physical rows before view deduplication and
// zero omission, across all stored versions.
func (model *Model) ReferencingObjects(ctx context.Context, table, column string, oi int64) ([]int64, LoadStats, error) {
	return model.referencingIDs(ctx, table, column, "OI", oi, 50, false)
}
func (model *Model) referencingIDs(ctx context.Context, table, column, key string, oi int64, limit int, distinct bool) ([]int64, LoadStats, error) {
	stats := LoadStats{}
	if err := model.relationLongFields(table, []string{column, key}); err != nil {
		return nil, stats, err
	}
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, stats, nil
	}
	projection := rowstore.Projection{Fields: []string{key}, TextFields: []string{key}, Predicate: rowstore.Predicate{{Column: column, Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}, NonNull: []string{key}, Distinct: distinct, Limit: limit, Order: []rowstore.OrderTerm{{Column: key}}}
	rows, stats, err := model.readIdentityProjection(ctx, table, projection)
	if err != nil {
		return nil, stats, err
	}
	var ids []int64
	seen := map[int64]bool{}
	for _, row := range rows {
		id, err := RelationLong(row[key])
		if err != nil {
			return nil, stats, err
		}
		if id != 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	stats.RowsReturned = len(ids)
	return ids, stats, nil
}
func (model *Model) relationLongFields(tableName string, fields []string) error {
	table, ok := model.catalog.Table(tableName)
	if !ok {
		return fmt.Errorf("catalog has no relation/reference table %s", tableName)
	}
	for _, field := range fields {
		column, ok := table.Column(field)
		if !ok || column.Type.Kind != catalog.TypeInt32 {
			return fmt.Errorf("%s.%s is not a catalog Long", tableName, field)
		}
	}
	return nil
}

// RelationLong matches sql.NullInt64 scalar conversion, retaining NULL as zero
// only at the view boundary. Stored values are not wrapped to signed Longs.
func RelationLong(value rowstore.Value) (int64, error) {
	if value.IsNull() {
		return 0, nil
	}
	if integer, ok := value.Int32(); ok {
		return int64(integer), nil
	}
	text, ok := value.Text()
	if !ok {
		return 0, fmt.Errorf("relation scalar is not transport text")
	}
	return strconv.ParseInt(text, 10, 64)
}
