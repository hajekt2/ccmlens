package designmodel

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ReferenceHeaderSpec describes the physical scalar fields a view can report.
// NameFields are NAME or FONT's FACENAME/POINTSIZE2X/BOLD/ITALIC. Physical
// metadata belongs to the adapter/composition boundary, not SQL here.
type ReferenceHeaderSpec struct {
	Table      string
	NameFields []string
	// HasFolder reads the folder link, which marks a Trashcan row in a table
	// that stores no lifecycle column.
	HasVersion, HasStatus, HasFolder bool
}

// ReferenceHeader is a projected read, not a complete stored row. Fields
// preserve driver text, including unrecorded/malformed lifecycle codes and font
// flags.
type ReferenceHeader struct {
	OI                     int64
	Fields                 rowstore.Row
	ApprovedVersionMissing bool
}

// LoadReferenceHeaders resolves only the requested OIs, in ascending OI order.
// Approved prefers an approved version, then reports the newest row that is not
// approved. Owner-approved inline rules and versionless rows do not filter
// status. Missing identities are omitted; the view supplies a placeholder.
func (model *Model) LoadReferenceHeaders(ctx context.Context, spec ReferenceHeaderSpec, ois []int64, mode VersionMode) ([]ReferenceHeader, LoadStats, error) {
	fields, err := model.referenceFields(ctx, spec)
	if err != nil {
		return nil, LoadStats{}, err
	}
	policy := mode.selection(SelectApprovedFallback)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unknown reference mode %q", mode)
	}
	ids := referenceIDs(ois)
	result := make([]ReferenceHeader, 0, len(ids))
	stats := LoadStats{}
	approved := policy.approvalPredicate(spec.Table, spec.HasVersion, spec.HasStatus)
	stride := model.referenceBatchSize()
	for start := 0; start < len(ids); start += stride {
		end := min(start+stride, len(ids))
		batch := ids[start:end]
		rows, read, err := model.referenceBatch(ctx, spec, fields, batch, policy)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		selected, err := indexReferenceRows(rows, batch)
		if err != nil {
			return nil, stats, err
		}
		var missing []int64
		for _, oi := range batch {
			if _, ok := selected[oi]; !ok {
				missing = append(missing, oi)
			}
		}
		gaps := map[int64]rowstore.Row{}
		if policy.fallsBack() && len(approved) != 0 && len(missing) > 0 {
			rows, read, err = model.referenceBatch(ctx, spec, fields, missing, SelectLatest)
			addReferenceStats(&stats, read)
			if err != nil {
				return nil, stats, err
			}
			gaps, err = indexReferenceRows(rows, missing)
			if err != nil {
				return nil, stats, err
			}
		}
		for _, oi := range batch {
			row, ok := selected[oi]
			gap := false
			if !ok {
				row, ok = gaps[oi]
				gap = ok
			}
			if ok {
				if spec.Table == "SECTION" {
					row = InterpretSection(row).StoredFields()
				}
				result = append(result, ReferenceHeader{OI: oi, Fields: row, ApprovedVersionMissing: gap})
			}
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// storedLifecycleColumns answers, from the repository that is open right now,
// whether a row of one table records its state in the folder link at all. The
// listing, the description and the where-used read all ask this one function,
// so one row cannot state one state on two surfaces: a repository that stores
// VERSION_STATUS answers from that code and its folder link is never read
// anywhere, and the link is read only for a table whose Trashcan marker is that
// link. Asking the catalog instead lets the surfaces disagree - a converted
// repository can hold a lifecycle code the catalog omits, or leave out a column
// the catalog names. The read never asks for a column the catalog does not name
// either, since the store types the fields it is given from the catalog: a
// repository holding a code the catalog omits then states no Trashcan state, as
// a row whose projection omits the code does. A repository whose column
// inspection fails has no answer, and every surface that asks returns that
// failure instead of an answer built on a projection it could not check.
func (model *Model) storedLifecycleColumns(ctx context.Context, table string) ([]string, LoadStats, error) {
	columns, count, err := model.physicalColumns(ctx, strings.ToUpper(strings.TrimSpace(table)))
	stats := LoadStats{Statements: count, PhysicalSchemaStatements: count}
	if err != nil {
		// A repository that cannot say what its columns are has no answer to
		// the question, and the read must say so. Ignoring it would publish a
		// Trashcan row with no label, which reads to a caller as a clean
		// answer.
		return nil, stats, err
	}
	if columns["VERSION_STATUS"] {
		return nil, stats, nil
	}
	if columns["FOLDER_OI"] && FolderLinkMarksTrashcan(table) {
		return []string{"FOLDER_OI"}, stats, nil
	}
	return nil, stats, nil
}

// referenceFields names the columns one reference read may ask for. Every field is checked
// against the catalog, which is what types it. The folder link is checked against the open
// repository as well: it answers a reference only where that repository stores the link and
// stores no lifecycle code, and refusing here states that cause instead of sending a query for
// a column the repository never had.
func (model *Model) referenceFields(ctx context.Context, spec ReferenceHeaderSpec) ([]string, error) {
	table, ok := model.catalog.Table(spec.Table)
	if !ok {
		return nil, fmt.Errorf("catalog has no reference table %q", spec.Table)
	}
	stored, _, err := model.storedLifecycleColumns(ctx, spec.Table)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{"OI": true, "VERSION": true, "VERSION_STATUS": true, "FOLDER_OI": true}
	fields := []string{"OI"}
	if spec.HasVersion {
		fields = append(fields, "VERSION")
	}
	for _, field := range spec.NameFields {
		switch field {
		case "NAME", "FACENAME", "POINTSIZE2X", "BOLD", "ITALIC":
		default:
			return nil, fmt.Errorf("unsupported reference-name field %s", field)
		}
		if seen[field] {
			return nil, fmt.Errorf("duplicate reference-name field %s", field)
		}
		seen[field] = true
		fields = append(fields, field)
	}
	if spec.HasStatus {
		// The store types the fields it is given from the catalog, so a code
		// column only this repository holds is not read: the row then states no
		// state, as a projected row without the column does.
		if _, named := table.Column("VERSION_STATUS"); named {
			fields = append(fields, "VERSION_STATUS")
		}
	}
	if spec.HasFolder {
		fields = append(fields, "FOLDER_OI")
	}
	for _, field := range fields {
		if field == "FOLDER_OI" && !containsField(stored, field) {
			return nil, fmt.Errorf("repository %s stores no folder link to read as a reference field", spec.Table)
		}
		column, ok := table.Column(field)
		if !ok {
			return nil, fmt.Errorf("catalog %s has no reference field %s", table.Name, field)
		}
		switch column.Type.Kind {
		case catalog.TypeBlob, catalog.TypeMemo, catalog.TypeUnknown:
			return nil, fmt.Errorf("reference field %s.%s is not scalar", table.Name, field)
		}
	}
	return fields, nil
}

func (model *Model) referenceBatch(ctx context.Context, spec ReferenceHeaderSpec, fields []string, ids []int64, policy ReadSelectionPolicy) ([]rowstore.Row, LoadStats, error) {
	values := make([]rowstore.Value, len(ids))
	for i, oi := range ids {
		values[i] = rowstore.Int32Value(int32(oi))
	}
	predicate := rowstore.Predicate{{Column: "OI", Values: values}}
	predicate = append(predicate, policy.approvalPredicate(spec.Table, spec.HasVersion, spec.HasStatus)...)
	projection := rowstore.Projection{Fields: fields, TextFields: fields[1:], Predicate: predicate, Limit: len(ids) + 1, Order: []rowstore.OrderTerm{{Column: "OI"}},
		Greatest: policy.greatestPerOI(spec.Table, spec.HasVersion, spec.HasStatus, true)}
	return model.readIdentityProjection(ctx, spec.Table, projection)
}

const referenceBatchCeiling = 500

// ReadBatchSize caps read items. It is not a parameter limit: compound
// predicates may bind more than one value per item, but Capabilities does not
// expose MaxParameters to derive a tighter cap.
func (model *Model) referenceBatchSize() int {
	stride := referenceBatchCeiling
	if hint := model.store.Capabilities().ReadBatchSize; hint > 0 && hint < stride {
		stride = hint
	}
	return stride
}

func referenceIDs(ois []int64) []int64 {
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(ois))
	for _, oi := range ois {
		// Identities are signed 32-bit integers. Out-of-domain requests cannot
		// name a catalog row; omit them without truncating/wrapping to another
		// identity.
		if oi < math.MinInt32 || oi > math.MaxInt32 || seen[oi] {
			continue
		}
		seen[oi] = true
		ids = append(ids, oi)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func indexReferenceRows(rows []rowstore.Row, ids []int64) (map[int64]rowstore.Row, error) {
	allowed := map[int64]bool{}
	for _, oi := range ids {
		allowed[oi] = true
	}
	result := map[int64]rowstore.Row{}
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, fmt.Errorf("reference OI: %w", err)
		}
		key := int64(oi)
		if !allowed[key] {
			return nil, fmt.Errorf("reference read returned unrequested OI %d", key)
		}
		if _, duplicate := result[key]; duplicate {
			return nil, fmt.Errorf("reference read returned duplicate selected OI %d", key)
		}
		result[key] = row
	}
	return result, nil
}

func addReferenceStats(total *LoadStats, read LoadStats) {
	total.Statements += read.Statements
	total.Batches += read.Batches
	total.RowsRead += read.RowsRead
	total.PhysicalSchemaStatements += read.PhysicalSchemaStatements
}

// ReferenceHeaders discovers the physical scalar shape before beginning the
// bounded reads. Missing tables stay absent; operational metadata errors do not.
func (model *Model) ReferenceHeaders(ctx context.Context, table string, ids []int64, mode VersionMode) ([]ReferenceHeader, LoadStats, error) {
	return model.readReferences(ctx, table, ids, mode, false)
}

// ReferenceNames has its own name-only policy: newest NAME, regardless of
// approval. A view may already have a cached reference name.
func (model *Model) ReferenceNames(ctx context.Context, table string, ids []int64) ([]ReferenceHeader, LoadStats, error) {
	ids = referenceIDs(ids)
	if len(ids) != 1 {
		return model.readReferences(ctx, table, ids, ModeLatest, true)
	}
	stats := LoadStats{}
	exists, count, err := model.hasPhysicalTable(ctx, table)
	stats.Statements, stats.PhysicalSchemaStatements = count, count
	if err != nil || !exists {
		return nil, stats, err
	}
	definition, ok := model.catalog.Table(table)
	if !ok {
		return nil, stats, fmt.Errorf("catalog has no reference table %q", table)
	}
	projection := rowstore.Projection{Fields: []string{"NAME"}, TextFields: []string{"NAME"}, Predicate: rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(ids[0]))}}}, Limit: 1}
	if _, versioned := definition.Column("VERSION"); versioned {
		projection.Order = []rowstore.OrderTerm{{Column: "VERSION", Descending: true}}
	}
	rows, read, err := model.readIdentityProjection(ctx, table, projection)
	addReferenceStats(&stats, read)
	if err != nil && len(projection.Order) != 0 && ctx.Err() == nil {
		// The name read retries a versionless physical shape. Only a confirmed
		// missing VERSION permits that retry, never a broad error.
		columns, count, shapeErr := model.physicalColumns(ctx, strings.ToUpper(table))
		stats.Statements += count
		stats.PhysicalSchemaStatements += count
		if shapeErr == nil && !columns["VERSION"] {
			projection.Order = nil
			rows, read, err = model.readIdentityProjection(ctx, table, projection)
			addReferenceStats(&stats, read)
		}
	}
	if err != nil {
		return nil, stats, err
	}
	stats.RowsReturned = len(rows)
	result := make([]ReferenceHeader, 0, len(rows))
	for _, row := range rows {
		if table == "SECTION" {
			row = InterpretSection(row).StoredFields()
		}
		result = append(result, ReferenceHeader{OI: ids[0], Fields: row})
	}
	return result, stats, nil
}

func (model *Model) readReferences(ctx context.Context, table string, ids []int64, mode VersionMode, namesOnly bool) ([]ReferenceHeader, LoadStats, error) {
	stats := LoadStats{}
	if len(ids) == 0 {
		return []ReferenceHeader{}, stats, nil
	}
	exists, count, err := model.hasPhysicalTable(ctx, table)
	stats.Statements += count
	stats.PhysicalSchemaStatements += count
	if err != nil || !exists {
		return nil, stats, err
	}
	columns, count, err := model.physicalColumns(ctx, strings.ToUpper(table))
	stats.Statements += count
	stats.PhysicalSchemaStatements += count
	if err != nil {
		return nil, stats, err
	}
	// The Trashcan marker of a row with no lifecycle column is its folder link,
	// and the repository in front of the read is what says which column answers
	// at all.
	lifecycle, lifecycleStats, err := model.storedLifecycleColumns(ctx, table)
	stats.Statements += lifecycleStats.Statements
	stats.PhysicalSchemaStatements += lifecycleStats.PhysicalSchemaStatements
	if err != nil {
		return nil, stats, err
	}
	spec := ReferenceHeaderSpec{Table: table, HasVersion: columns["VERSION"], HasStatus: !namesOnly && columns["VERSION_STATUS"], HasFolder: !namesOnly && containsField(lifecycle, "FOLDER_OI")}
	switch {
	case namesOnly || columns["NAME"]:
		spec.NameFields = []string{"NAME"}
	case columns["FACENAME"]:
		spec.NameFields = []string{"FACENAME"}
		if columns["POINTSIZE2X"] {
			spec.NameFields = append(spec.NameFields, "POINTSIZE2X")
			for _, field := range []string{"BOLD", "ITALIC"} {
				if columns[field] {
					spec.NameFields = append(spec.NameFields, field)
				}
			}
		}
	}
	rows, read, err := model.LoadReferenceHeaders(ctx, spec, ids, mode)
	addReferenceStats(&stats, read)
	stats.RowsReturned = read.RowsReturned
	return rows, stats, err
}
