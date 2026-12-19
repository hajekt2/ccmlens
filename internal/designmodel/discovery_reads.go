package designmodel

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

const MaxObjectDiscoveryLimit = 11001

// ErrDiscoveryTableUnavailable reports a discovery read against a table the
// repository does not hold. A caller that walks every family reads that as a family
// with no objects; a caller that named the kind reports it as the refusal it asked
// for.
var ErrDiscoveryTableUnavailable = errors.New("discovery table unavailable")

// discoveryTableUnavailable keeps the published cause word for word while
// unwrapping to the sentinel, so naming the table stays the refusal and the cause
// stays classifiable without matching on text.
type discoveryTableUnavailable struct{ cause error }

func (e discoveryTableUnavailable) Error() string { return e.cause.Error() }

func (e discoveryTableUnavailable) Unwrap() error { return ErrDiscoveryTableUnavailable }

// ObjectDiscoverySpec declares a catalog-backed identity projection. Predicate
// describes a subtype, not SQL syntax (MESSAGE pages versus paragraphs).
// AntiJoin adds the stored rows that must not name the object, which is how a
// caller asks for the rows nothing places or references.
type ObjectDiscoverySpec struct {
	Kind, Table, NameColumn string
	Predicate, Exclude      rowstore.Predicate
	AntiJoin                []rowstore.AntiJoin
	HasVersion, HasStatus   bool
}

// ObjectIdentity is a read projection, never a complete stored row. Lifecycle
// codes are optional because discovery must not turn unrecorded codes into
// zero. Folder carries the stored folder link only for a table that has no
// lifecycle column, because that link marks such a row as in the Trashcan.
type ObjectIdentity struct {
	OI              int64
	Name            string
	Version, Status *int64
	Folder          *int64
}

// DiscoverObjects filters by visible version before applying the row bound.
// Approved discovery has no latest fallback. A renamed or retyped older row
// cannot satisfy a search if the selected newest row does not match.
func (model *Model) DiscoverObjects(ctx context.Context, spec ObjectDiscoverySpec, term string, mode VersionMode, limit int) ([]ObjectIdentity, LoadStats, error) {
	return model.discoverObjects(ctx, spec, term, mode, limit, false)
}

// DiscoverObjectsByExactName selects the identities whose name equals the caller's
// name, case-folded. The comparison runs in the database before the row bound, so a
// name that more objects contain than the bound admits still resolves instead of
// being missed by an over-full candidate set. Version and mode selection are the
// listing's, unchanged.
func (model *Model) DiscoverObjectsByExactName(ctx context.Context, spec ObjectDiscoverySpec, name string, mode VersionMode, limit int) ([]ObjectIdentity, LoadStats, error) {
	return model.discoverObjects(ctx, spec, name, mode, limit, true)
}

func (model *Model) discoverObjects(ctx context.Context, spec ObjectDiscoverySpec, term string, mode VersionMode, limit int, exactName bool) ([]ObjectIdentity, LoadStats, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > MaxObjectDiscoveryLimit {
		return nil, LoadStats{}, fmt.Errorf("object discovery limit %d exceeds maximum %d", limit, MaxObjectDiscoveryLimit)
	}
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported discovery mode %q", mode)
	}
	table, ok := model.catalog.Table(spec.Table)
	if !ok {
		return nil, LoadStats{}, fmt.Errorf("catalog has no table %q", spec.Table)
	}
	fields, lifecycle, stats, err := model.discoveryFields(ctx, spec, table)
	if err != nil {
		return nil, stats, err
	}
	exists, statements, err := model.hasPhysicalTable(ctx, spec.Table)
	// Adapter enumeration is not counted by Client.QueryCount. Include its
	// metadata statement alongside transaction reads in the inclusive budget.
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return nil, stats, err
	}
	if !exists {
		return nil, stats, discoveryTableUnavailable{fmt.Errorf("required table %s for object kind %q is unavailable", spec.Table, spec.Kind)}
	}
	projection := rowstore.Projection{Fields: fields, TextFields: lifecycle, Predicate: append(rowstore.Predicate{}, spec.Predicate...), Exclude: spec.Exclude, AntiJoin: spec.AntiJoin, Limit: limit, Order: []rowstore.OrderTerm{{Column: "OI"}}}
	if term != "" {
		projection.Match = &rowstore.TextMatch{Column: spec.NameColumn, Pattern: term, Literal: true, Exact: exactName}
	}
	approved := policy.approvalPredicate(spec.Table, spec.HasVersion, spec.HasStatus)
	projection.Predicate = append(projection.Predicate, approved...)
	projection.Greatest = policy.greatestPerOI(spec.Table, spec.HasVersion, spec.HasStatus, false)
	rows, readStats, err := model.readIdentityProjection(ctx, spec.Table, projection)
	stats.Batches += readStats.Batches
	stats.RowsRead += readStats.RowsRead
	stats.Statements += readStats.Statements
	if err != nil {
		return nil, stats, err
	}
	result := make([]ObjectIdentity, 0, len(rows))
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("discovery OI: %w", err)
		}
		if strings.EqualFold(spec.Table, "APPLICATION") {
			app := InterpretApplication(row)
			result = append(result, ObjectIdentity{OI: int64(oi), Name: app.Text(spec.NameColumn), Version: identityInteger(app.Stored("VERSION")), Status: identityInteger(app.Stored("VERSION_STATUS"))})
			continue
		}
		if strings.EqualFold(spec.Table, "SECTION") {
			section := InterpretSection(row)
			result = append(result, ObjectIdentity{OI: int64(oi), Name: section.Text(spec.NameColumn), Version: identityInteger(section.Stored("VERSION")), Status: identityInteger(section.Stored("VERSION_STATUS"))})
			continue
		}
		name, _ := row[spec.NameColumn].Text()
		result = append(result, ObjectIdentity{OI: int64(oi), Name: name, Version: identityInteger(row["VERSION"]), Status: identityInteger(row["VERSION_STATUS"]), Folder: identityInteger(row["FOLDER_OI"])})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// lifecycleFields names the stored columns a listing reads to answer what state a
// row is in. A lifecycle code settles the answer on its own; the folder link is
// added by the caller for the tables that have no lifecycle code to read.
func lifecycleFields(spec ObjectDiscoverySpec) []string {
	var fields []string
	if spec.HasVersion {
		fields = append(fields, "VERSION")
	}
	if spec.HasStatus {
		fields = append(fields, "VERSION_STATUS")
	}
	return fields
}

// discoveryFields names the columns one listing reads, which of them answer
// what state a row is in, and what that choice cost. A family that names a
// lifecycle code answers from that code. A family that names none asks the
// repository that is open which column it can answer from, and the listing, the
// description and the where-used read all ask that question of
// storedLifecycleColumns, so one row cannot state one state on the listing and
// another state about the same row elsewhere. A column the repository reports
// is not checked against the catalog again: a converted repository can hold a
// lifecycle code the catalog omits, or leave out a column the catalog names.
func (model *Model) discoveryFields(ctx context.Context, spec ObjectDiscoverySpec, family catalog.Table) ([]string, []string, LoadStats, error) {
	lifecycle, proved, stats := lifecycleFields(spec), []string{}, LoadStats{}
	if _, statused := family.Column("VERSION_STATUS"); !statused {
		stored, read, err := model.storedLifecycleColumns(ctx, spec.Table)
		stats.Statements += read.Statements
		stats.PhysicalSchemaStatements += read.PhysicalSchemaStatements
		if err != nil {
			return nil, nil, stats, err
		}
		lifecycle, proved = append(lifecycle, stored...), stored
	}
	fields := append([]string{"OI", spec.NameColumn}, lifecycle...)
	for _, field := range fields {
		if containsField(proved, field) {
			continue // the read chose this column after proving the repository stores it
		}
		if _, ok := family.Column(field); !ok {
			return nil, nil, stats, fmt.Errorf("catalog %s has no discovery field %s", family.Name, field)
		}
	}
	return fields, lifecycle, stats, nil
}

// containsField reports whether one projection already names a column.
func containsField(fields []string, want string) bool {
	for _, field := range fields {
		if field == want {
			return true
		}
	}
	return false
}

func identityInteger(value rowstore.Value) *int64 {
	text, _ := value.Text()
	integer, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return nil
	}
	return &integer
}

// SearchVariableIdentities answers from one selected row per variable, the same
// selection discovery makes: the newest matching VERSION is chosen per OI before
// the row bound, so a caller's limit counts distinct variables and a renamed
// older row cannot satisfy a search the selected row fails. Two parts stay
// variable search's own contract: the term is a LIKE pattern rather than an
// escaped fragment, and the page orders by NAME, then VERSION, then OI.
func (model *Model) SearchVariableIdentities(ctx context.Context, term string, mode VersionMode, limit int) ([]ObjectIdentity, LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return nil, LoadStats{}, fmt.Errorf("unsupported variable mode %q", mode)
	}
	if limit <= 0 {
		limit = 25
	}
	projection := rowstore.Projection{Fields: []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}, Match: &rowstore.TextMatch{Column: "NAME", Pattern: term}, Limit: limit, Order: []rowstore.OrderTerm{{Column: "NAME"}, {Column: "VERSION", Descending: true}, {Column: "OI"}}}
	projection.Predicate = policy.approvalPredicate("E_VARIABLE", true, true)
	projection.Greatest = policy.greatestPerOI("E_VARIABLE", true, true, false)
	rows, stats, err := model.readIdentityProjection(ctx, "E_VARIABLE", projection)
	if err != nil {
		return nil, stats, err
	}
	// The selected history holds one row per OI, so no deduplication is left to
	// do and the bound above already counted distinct variables.
	var result []ObjectIdentity
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, err
		}
		version, err := int32FromValue(row["VERSION"])
		if err != nil {
			return nil, stats, err
		}
		status := int64(0)
		if !row["VERSION_STATUS"].IsNull() {
			code, err := int32FromValue(row["VERSION_STATUS"])
			if err != nil {
				return nil, stats, err
			}
			status = int64(code)
		}
		name, _ := row["NAME"].Text()
		v := int64(version)
		result = append(result, ObjectIdentity{OI: int64(oi), Name: name, Version: &v, Status: &status})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func (model *Model) readIdentityProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, LoadStats, error) {
	if table == "OUTPUT_QUEUE" {
		queues, stats, err := model.OutputQueueRows(ctx, projection)
		var rows []rowstore.Row
		for _, queue := range queues {
			rows = append(rows, queue.StoredFields())
		}
		return rows, stats, err
	}

	if table == "LIBRARYRULE" {
		rules, stats, err := model.LibraryRuleRows(ctx, projection)
		var rows []rowstore.Row
		for _, rule := range rules {
			rows = append(rows, rule.StoredFields())
		}
		return rows, stats, err
	}
	if strings.HasPrefix(table, "LIBRARYRULE_X_") || strings.HasSuffix(table, "_X_RULE") {
		rules, stats, err := model.LibraryRuleRelationRows(ctx, table, projection)
		var rows []rowstore.Row
		for _, rule := range rules {
			rows = append(rows, rule.StoredFields())
		}
		return rows, stats, err
	}

	if table == "EFUNCTION" {
		functions, stats, err := model.FunctionRows(ctx, projection)
		rows := make([]rowstore.Row, 0, len(functions))
		for _, function := range functions {
			rows = append(rows, function.StoredFields())
		}
		return rows, stats, err
	}
	if table == "COMPONENT_X_FUNC" {
		components, stats, err := model.FunctionComponentRows(ctx, projection)
		rows := make([]rowstore.Row, 0, len(components))
		for _, component := range components {
			rows = append(rows, component.StoredFields())
		}
		return rows, stats, err
	}
	if table == "EFUNC_ARG" || strings.HasPrefix(table, "EFUNC_X_") || strings.HasSuffix(table, "_X_FUNC") {
		relations, stats, err := model.FunctionRelationRows(ctx, table, projection)
		rows := make([]rowstore.Row, 0, len(relations))
		for _, relation := range relations {
			rows = append(rows, relation.StoredFields())
		}
		return rows, stats, err
	}

	if table == "MESSAGE" {
		messages, stats, err := model.MessageRows(ctx, projection, false)
		rows := make([]rowstore.Row, 0, len(messages))
		for _, message := range messages {
			rows = append(rows, message.StoredFields())
		}
		return rows, stats, err
	}
	if table == "SECTION_X_SECTION" || table == "SECTION_X_PARA" || table == "DOCUMENT_X_SECTION" {
		rows, statements, err := model.store.ReadSectionRelationProjection(ctx, table, projection)
		return rows, LoadStats{Batches: 1, RowsRead: len(rows), Statements: statements}, err
	}
	if table == "SECTION_X_PARA" || strings.HasSuffix(table, "_X_MESSAGE") || strings.HasPrefix(table, "MESSAGE_X_") {
		relations, stats, err := model.MessageRelationRows(ctx, table, projection)
		rows := make([]rowstore.Row, 0, len(relations))
		for _, relation := range relations {
			rows = append(rows, relation.StoredFields())
		}
		return rows, stats, err
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	rows, err := tx.ReadProjection(ctx, table, projection)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, err
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, err
	}
	done = true
	return rows, stats, nil
}

func (model *Model) hasPhysicalTable(ctx context.Context, name string) (bool, uint64, error) {
	return model.schema.TableExists(ctx, name)
}
