package exstream

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Store.batchSize() bounds every object metadata read to the same batched
// shape as the other design-state population reads. The body columns are
// selected explicitly because they are large, and EDIT_LASTEDITED is read only
// for the object families the state projection actually emits.

// RepositoryObjectVersion identifies the exact repository row a design-state
// object claims. The table is part of the key because OIs are only unique
// within an object family: MESSAGE 24 and EX_DATAFILE 24 are unrelated rows.
type RepositoryObjectVersion struct {
	Table   string
	OI      int64
	Version int64
}

// RepositoryCode is the source body and declared function arguments read from
// one repository row. ArgumentsRead is separate from Arguments because an
// available function with no arguments is an empty list, while an unavailable
// EFUNC_ARG schema is not a function with no arguments.
type RepositoryCode struct {
	// UnavailableReason refuses an effective body when persisted references
	// cannot be reconciled with source. Text is empty on refusal, never raw or
	// partially repaired source.
	UnavailableReason string
	Text              string
	Arguments         []string
	ArgumentsRead     bool
	// Condition is the logic a condition-editor rule stores instead of a body:
	// the comparison the format compiles into the rule rather than source text
	// beside it. It is meaningful only while ConditionRead holds.
	Condition RuleCondition
	// ConditionRead reports that the row's CONDBIT, CONDVALUE, CONDVAROI and
	// DEFAULTINCLUDE columns were part of this read. A schema older than one of
	// them leaves it false, which licenses a declaration; a row read under it
	// that states no condition at all is a real emptiness, not a gap.
	ConditionRead bool
}

// RuleCondition is one rule row's stored condition. Operator carries the
// CONDBIT simple-condition flag: 1 selects the equality condition rendered
// below, not an operator enumeration. DefaultInclude is the row's
// DEFAULTINCLUDE flag: zero includes the component when the condition holds;
// one excludes it.
type RuleCondition struct {
	Operator       int64
	Value          string
	VariableOI     int64
	DefaultInclude int64
}

// LastEdits is what one last-edit read produced, and why what it did not
// produce is missing.
//
// The two members answer different questions about the same absent key, and a
// caller that had only the first would have to guess between them. ByObject
// holds the rows the repository returned. TablesWithoutColumn holds the object
// families whose table carries no EDIT_LASTEDITED column at all, which is a fact
// about the schema rather than about one row: FONT has no such column, so no font
// that ever existed can state a last edit.
//
// A design state has to tell those apart, because they are different kinds of
// absence. A row that was not read is a gap this build could close; a family
// with no column is a field the repository cannot express, and declaring it as a
// decoder gap would hold the comparison to a standard the source cannot meet.
type LastEdits struct {
	// ByObject holds exactly the rows the repository returned. A key absent from
	// it is a row that was not read; a key whose value is empty is a row that was
	// read and stored no timestamp.
	ByObject map[RepositoryObjectVersion]string
	// TablesWithoutColumn names the tables that exist and have no
	// EDIT_LASTEDITED column. A table missing from the schema entirely is not
	// recorded here: that is a repository this read could not look at, not a
	// family the format gave no timestamp to.
	TablesWithoutColumn map[string]bool
}

// CanCarryLastEdit reports whether an object of this table could state a last
// edit at all. An unread result answers yes, because a read that never ran has
// established nothing about the schema.
func (e LastEdits) CanCarryLastEdit(table string) bool {
	return !e.TablesWithoutColumn[strings.ToUpper(strings.TrimSpace(table))]
}

// LastEditByObject reads EDIT_LASTEDITED for the exact object versions named
// by a design state, in one OI-batched query per table.
func (s Store) LastEditByObject(ctx context.Context,
	objects []RepositoryObjectVersion) (LastEdits, error) {
	result := LastEdits{
		ByObject:            map[RepositoryObjectVersion]string{},
		TablesWithoutColumn: map[string]bool{},
	}
	for _, group := range repositoryObjectVersionGroups(objects) {
		read, err := s.repositoryLastEditRows(ctx, group.table, group.objects)
		if err != nil {
			return result, err
		}
		if read.noColumn {
			result.TablesWithoutColumn[group.table] = true
			continue
		}
		wanted := repositoryObjectVersionSet(group.objects)
		for _, row := range read.rows {
			if read.hasVersion {
				key := RepositoryObjectVersion{
					Table: group.table, OI: parseInt(row["OI"]), Version: parseInt(row["VERSION"]),
				}
				if wanted[key] {
					result.ByObject[key] = row["EDIT_LASTEDITED"]
				}
				continue
			}
			for _, object := range group.objects {
				if object.OI == parseInt(row["OI"]) {
					result.ByObject[object] = row["EDIT_LASTEDITED"]
				}
			}
		}
	}
	return result, nil
}

// lastEditRows is one table's share of a last-edit read. noColumn is kept apart
// from an empty row set because they permit different declarations.
type lastEditRows struct {
	rows       []map[string]string
	hasVersion bool
	// noColumn is set when the table exists and has no EDIT_LASTEDITED column,
	// so no row of it could have carried one.
	noColumn bool
}

// repositoryLastEditRows is slightly less strict than the body reader because
// some standalone repository families, such as FONT, have no VERSION column.
// Their row still has an OI and may carry edit metadata, so a versionless row
// is matched to every requested version for that OI. A table with an OI and no
// EDIT_LASTEDITED column returns no rows and says so, which is how FONT - the
// family with no edit metadata at all - reaches a design state as a field the
// source cannot carry rather than one this build failed to read.
func (s Store) repositoryLastEditRows(ctx context.Context, table string,
	objects []RepositoryObjectVersion) (lastEditRows, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return lastEditRows{}, err
	}
	columnSet, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return lastEditRows{}, err
	}
	if !columnSet["OI"] {
		return lastEditRows{}, nil
	}
	if !columnSet["EDIT_LASTEDITED"] {
		return lastEditRows{noColumn: true}, nil
	}
	hasVersion := columnSet["VERSION"]
	pending := make([]int64, 0)
	seenOI := map[int64]bool{}
	for _, object := range objects {
		if !seenOI[object.OI] {
			seenOI[object.OI] = true
			pending = append(pending, object.OI)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i] < pending[j] })
	selects := []string{"OI"}
	if hasVersion {
		selects = append(selects, "VERSION")
	}
	selects = append(selects, "EDIT_LASTEDITED")
	result := lastEditRows{hasVersion: hasVersion}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pending) {
			end = len(pending)
		}
		if table == "MESSAGE" || table == "EFUNCTION" || table == "LIBRARYRULE" || table == "OUTPUT_QUEUE" {
			if s.readModel == nil {
				return result, fmt.Errorf("%s last edits require the shared read model", table)
			}
			var rows []rowstore.PhysicalRow
			var err error
			if table == "EFUNCTION" {
				rows, _, err = s.readModel.FunctionLastEdits(ctx, pending[start:end], hasVersion)
			} else if table == "LIBRARYRULE" {
				rows, _, err = s.readModel.LibraryRuleLastEdits(ctx, pending[start:end], hasVersion)
			} else if table == "OUTPUT_QUEUE" {
				rows, _, err = s.readModel.OutputQueueLastEdits(ctx, pending[start:end], hasVersion)
			} else {
				rows, _, err = s.readModel.MessageLastEdits(ctx, pending[start:end], hasVersion)
			}
			if err != nil {
				return result, err
			}
			for _, physical := range rows {
				row := map[string]string{}
				for column, value := range physical {
					text, err := repositoryRowValue(table, column, value)
					if err != nil {
						return result, err
					}
					row[column] = text
				}
				result.rows = append(result.rows, row)
			}
			continue
		}
		order := []rowstore.OrderTerm{{Column: "OI"}}
		if hasVersion {
			order = append(order, rowstore.OrderTerm{Column: "VERSION"})
		}
		rows, err := s.sourceMetadataRows(ctx, table, rowstore.Projection{Fields: selects, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(pending[start:end])}}, Order: order})
		if err != nil {
			return result, err
		}
		result.rows = append(result.rows, rows...)
	}
	return result, nil
}

// CodeByObject reads fetched Design source for variables, rules, and functions.
// Functions and formula variables repair recorded identity references before
// source normalization. Raw query and metadata views expose the unchanged
// columns.
// The source columns are the text columns confirmed in the schema:
// FORMULA_TEXT, RULE_TEXT, and CODE_TEXT. The older column names are selected when
// a supported older schema has only RULETEXT or CODETEXT. FORMULA is not a
// fallback: it is the compiled formula column, not the stored Design source
// the package publishes as stored_source.
//
// Function arguments are a second, still-batched read. A returned function row
// with an empty argument list is comparable; a function body whose argument
// table could not be read carries ArgumentsRead=false so the caller can declare
// the whole code member not-decoded on that object.
func (s Store) CodeByObject(ctx context.Context,
	objects []RepositoryObjectVersion) (map[RepositoryObjectVersion]RepositoryCode, error) {
	result := map[RepositoryObjectVersion]RepositoryCode{}
	for _, group := range repositoryObjectVersionGroups(objects) {
		exists, err := s.tableExists(ctx, group.table)
		if err != nil || !exists {
			if err != nil {
				return result, err
			}
			continue
		}
		columnSet, err := s.tableColumnSet(ctx, group.table)
		if err != nil {
			return result, err
		}
		bodyColumn, hasArguments := repositoryCodeBodyColumn(group.table, columnSet)
		if bodyColumn == "" {
			continue
		}
		selects := []string{bodyColumn}
		if group.table == "E_VARIABLE" && columnSet["VALCALCMETHOD"] {
			selects = append(selects, "VALCALCMETHOD")
		}
		if group.table == "EFUNCTION" && columnSet["EFUNCTIONTYPE"] {
			selects = append(selects, "EFUNCTIONTYPE")
		}
		if (group.table == "EFUNCTION" || group.table == "E_VARIABLE") && columnSet["FOLDER_OI"] {
			selects = append(selects, "FOLDER_OI")
		}
		conditionColumns := repositoryRuleConditionColumns(group.table, columnSet)
		selects = append(selects, conditionColumns...)
		rows, err := s.repositoryObjectRows(ctx, group.table, group.objects, selects)
		if err != nil {
			return result, err
		}
		var fixed map[RepositoryObjectVersion]RepositoryCode
		if group.table == "EFUNCTION" || group.table == "E_VARIABLE" {
			fixed, err = s.repositoryCodeNameFixups(ctx, group.table, group.objects, rows, bodyColumn)
			if err != nil {
				return result, err
			}
		}
		wanted := repositoryObjectVersionSet(group.objects)
		for _, row := range rows {
			key := RepositoryObjectVersion{
				Table: group.table, OI: parseInt(row["OI"]), Version: parseInt(row["VERSION"]),
			}
			if wanted[key] {
				code := RepositoryCode{Text: normalizeRepositoryStoredSource(row[bodyColumn])}
				if group.table == "LIBRARYRULE" {
					code.Text = descriptionLibraryRuleScalars(row).StateSource(bodyColumn)
				}
				if fixed != nil {
					code = fixed[key]
				}
				code.ArgumentsRead = !hasArguments
				code.ConditionRead = len(conditionColumns) == len(ruleConditionColumns)
				if code.ConditionRead {
					code.Condition = RuleCondition{
						Operator:       repositoryBoolCode(row["CONDBIT"]),
						Value:          row["CONDVALUE"],
						VariableOI:     parseInt(row["CONDVAROI"]),
						DefaultInclude: repositoryBoolCode(row["DEFAULTINCLUDE"]),
					}
				}
				result[key] = code
			}
		}
		if !hasArguments {
			continue
		}

		arguments, available, err := s.repositoryFunctionArguments(ctx, group.objects)
		if err != nil {
			return result, err
		}
		for key, code := range result {
			if key.Table != group.table || !wanted[key] {
				continue
			}
			code.ArgumentsRead = available
			if available {
				code.Arguments = arguments[key]
			}
			result[key] = code
		}
	}
	return result, nil
}

type repositoryObjectVersionGroup struct {
	table   string
	objects []RepositoryObjectVersion
}

func repositoryObjectVersionGroups(objects []RepositoryObjectVersion) []repositoryObjectVersionGroup {
	byTable := map[string]map[RepositoryObjectVersion]bool{}
	for _, object := range objects {
		object.Table = strings.ToUpper(strings.TrimSpace(object.Table))
		if object.Table == "" || object.OI == 0 {
			continue
		}
		if byTable[object.Table] == nil {
			byTable[object.Table] = map[RepositoryObjectVersion]bool{}
		}
		byTable[object.Table][object] = true
	}
	tables := make([]string, 0, len(byTable))
	for table := range byTable {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	groups := make([]repositoryObjectVersionGroup, 0, len(tables))
	for _, table := range tables {
		group := repositoryObjectVersionGroup{table: table}
		for object := range byTable[table] {
			group.objects = append(group.objects, object)
		}
		sort.Slice(group.objects, func(i, j int) bool {
			if group.objects[i].OI != group.objects[j].OI {
				return group.objects[i].OI < group.objects[j].OI
			}
			return group.objects[i].Version < group.objects[j].Version
		})
		groups = append(groups, group)
	}
	return groups
}

func repositoryObjectVersionSet(objects []RepositoryObjectVersion) map[RepositoryObjectVersion]bool {
	set := make(map[RepositoryObjectVersion]bool, len(objects))
	for _, object := range objects {
		set[object] = true
	}
	return set
}

// repositoryObjectRows returns only rows from a table whose identity columns
// and requested columns all exist. An older schema therefore produces no rows
// for that field family and lets the projection state the missing fact on each
// affected object instead of failing an otherwise useful state command.
func (s Store) repositoryObjectRows(ctx context.Context, table string,
	objects []RepositoryObjectVersion, columns []string) ([]map[string]string, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	columnSet, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return nil, err
	}
	if !columnSet["OI"] || !columnSet["VERSION"] {
		return nil, nil
	}
	for _, column := range columns {
		if !columnSet[strings.ToUpper(column)] {
			return nil, nil
		}
	}

	pending := make([]int64, 0)
	seenOI := map[int64]bool{}
	for _, object := range objects {
		if !seenOI[object.OI] {
			seenOI[object.OI] = true
			pending = append(pending, object.OI)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i] < pending[j] })
	selects := append([]string{"OI", "VERSION"}, columns...)
	var result []map[string]string
	for start := 0; start < len(pending); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pending) {
			end = len(pending)
		}
		if table == "EFUNCTION" {
			rows, err := s.functionRows(ctx, rowstore.Projection{Fields: selects, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(pending[start:end])}}, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}})
			if err != nil {
				return result, err
			}
			result = append(result, rows...)
			continue
		}
		if table == "LIBRARYRULE" {
			rows, err := s.libraryRuleRows(ctx, rowstore.Projection{Fields: selects, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(pending[start:end])}}, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}})
			if err != nil {
				return result, err
			}
			result = append(result, rows...)
			continue
		}
		rows, err := s.sourceMetadataRows(ctx, table, rowstore.Projection{Fields: selects, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(pending[start:end])}}, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}})
		if err != nil {
			return result, err
		}
		result = append(result, rows...)
	}
	return result, nil
}

// ruleConditionColumns are the four columns one LIBRARYRULE row uses to state
// a condition-editor rule's logic. They are read beside the body column so a
// rule that stores no body can still publish its logic; every other code table
// has no condition form.
var ruleConditionColumns = []string{"CONDBIT", "CONDVALUE", "CONDVAROI", "DEFAULTINCLUDE"}

// repositoryRuleConditionColumns returns the rule condition columns this
// repository's schema actually has, in ruleConditionColumns order. A schema
// missing any of them yields fewer than all four, and the caller treats the
// whole condition as unread rather than reading half of one.
func repositoryRuleConditionColumns(table string, columnSet map[string]bool) []string {
	if strings.ToUpper(strings.TrimSpace(table)) != "LIBRARYRULE" {
		return nil
	}
	columns := make([]string, 0, len(ruleConditionColumns))
	for _, column := range ruleConditionColumns {
		if columnSet[column] {
			columns = append(columns, column)
		}
	}
	return columns
}

func repositoryCodeBodyColumn(table string, columnSet map[string]bool) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(table)) {
	case "E_VARIABLE":
		if columnSet["FORMULA_TEXT"] {
			return "FORMULA_TEXT", false
		}
	case "LIBRARYRULE":
		return designmodel.LibraryRuleSourceField(columnSet), false
	case "EFUNCTION":
		return designmodel.FunctionSourceField(columnSet), true
	default:
	}
	return "", false
}

func (s Store) repositoryFunctionArguments(ctx context.Context,
	functions []RepositoryObjectVersion) (map[RepositoryObjectVersion][]string, bool, error) {
	arguments := map[RepositoryObjectVersion][]string{}
	if s.readModel == nil {
		return arguments, false, fmt.Errorf("FUNCTION arguments require the shared read model")
	}
	columns, err := s.functionArgumentColumns(ctx)
	if err != nil {
		return arguments, false, err
	}
	wanted := repositoryObjectVersionSet(functions)
	var pending []int64
	for _, function := range functions {
		if function.OI != 0 {
			pending = append(pending, function.OI)
		}
	}
	pending = uniqueInt64s(pending)
	sort.Slice(pending, func(i, j int) bool { return pending[i] < pending[j] })
	if len(pending) == 0 {
		_, available, _, err := s.readModel.FunctionArguments(ctx, rowstore.Projection{}, true, columns)
		return arguments, available, err
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		values := functionValues(pending[start:min(start+s.batchSize(), len(pending))])
		if len(values) == 0 {
			continue
		}
		rows, available, _, err := s.readModel.FunctionArguments(ctx, rowstore.Projection{Predicate: rowstore.Predicate{{Column: "OWNER_OI", Values: values}}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}}, true, columns)
		if err != nil || !available {
			return arguments, available, err
		}
		for _, row := range rows {
			key := RepositoryObjectVersion{Table: "EFUNCTION", OI: parseInt(row.Text("OWNER_OI")), Version: parseInt(row.Text("OWNER_VERSION"))}
			if wanted[key] {
				arguments[key] = append(arguments[key], row.Text("ARGNAME"))
			}
		}
	}
	return arguments, true, nil
}

func normalizeRepositoryStoredSource(text string) string {
	return designmodel.NormalizeStoredSource(text)
}
