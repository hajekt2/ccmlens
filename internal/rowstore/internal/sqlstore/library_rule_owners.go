package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strings"
)

// ruleLabelOwnerTables answer a read scoped by OWNER_OI - the owners a composed
// rule name reaches through the rows that hang off them.
var ruleLabelOwnerTables = map[string]bool{"COMPONENT": true, "COMPONENT_X_RULE": true, "LIBCOMP_X_RULE": true}

// ruleLabelSelector picks the values that scope the read and transports them.
// A rule-side read names rule numbers; an owner-side read names the owner
// numbers its rules hang off, which is how a composed rule name reaches a rule.
func ruleLabelSelector(request rowstore.LibraryRuleLabelRequest) ([]any, string, error) {
	if len(request.OIs) > 0 && len(request.OwnerOIs) > 0 {
		return nil, "", fmt.Errorf("rule label read on %s has more than one selector", request.Table)
	}
	if len(request.OwnerOIs) > 0 {
		args, err := ruleLabelNumbers(request.OwnerOIs)
		return args, "owner", err
	}
	args, err := ruleLabelNumbers(request.OIs)
	return args, "rule", err
}

// ruleLabelNumbers transports rule or owner numbers as provider parameters.
func ruleLabelNumbers(values []rowstore.Value) ([]any, error) {
	args := make([]any, 0, len(values))
	for _, value := range values {
		oi, ok := value.Int32()
		if !ok {
			return nil, fmt.Errorf("invalid rule label identity")
		}
		args = append(args, oi)
	}
	return args, nil
}

// ruleLabelOwnerFilter names the column an owner-side read answers: OWNER_OI,
// which is the number the owner's rules hang off. A rule-side read keeps the edge
// column it was given.
func ruleLabelOwnerFilter(q func(string) string, request rowstore.LibraryRuleLabelRequest, filter, selector string) (string, error) {
	if selector != "owner" {
		return filter, nil
	}
	if !ruleLabelOwnerTables[request.Table] {
		return "", fmt.Errorf("unsupported rule label owner read %s", request.Table)
	}
	if request.LibraryJoin {
		return "x." + q("OWNER_OI"), nil
	}
	return q("OWNER_OI"), nil
}

// ruleLabelEdgeAllowed reports whether one table and column pair is an edge a
// composed rule label is actually composed from, and that a join was asked for
// only on the relation that reaches its owner through one.
func ruleLabelEdgeAllowed(request rowstore.LibraryRuleLabelRequest) bool {
	allowed := false
	switch request.Table {
	case "DOCUMENT", "SECTION", "OUTPUT_QUEUE", "EX_DATAFILE", "DESIGN_LAYER", "LIBRARYCOMPONENT":
		allowed = request.Column == "RULE_OI" || request.Column == "OI"
	case "PAGETEMPLATE":
		allowed = request.Column == "OI"
	case "COMPONENT":
		allowed = request.Column == "RULE_OI" || request.Column == "MANYRULE_OI"
	case "COMPONENT_X_RULE":
		allowed = request.Column == "RULE_OI"
	case "LIBCOMP_X_RULE":
		allowed = request.LibraryJoin && request.Column == "REF_OI"
	}
	return allowed && !(request.LibraryJoin && request.Table != "LIBCOMP_X_RULE")
}

// ruleLabelFieldsAreLabels refuses a field no label is composed from, so a read
// cannot transport an arbitrary column under the name of a label read.
func ruleLabelFieldsAreLabels(fields []string) error {
	for _, field := range fields {
		switch field {
		case "OI", "NAME", "RULE_OI", "MANYRULE_OI", "OWNER_OI", "OWNER_VERSION", "OWNER_TN", "REF_OI":
		default:
			return fmt.Errorf("unsupported rule label field %s", field)
		}
	}
	return nil
}

// ruleLabelSelect builds the select list, the FROM clause and the filter column.
// An edge that carries the rule names its own columns; the library component
// relation carries the reference and its owner version, while the name the label
// composes comes from the joined component row.
func ruleLabelSelect(store *Store, request rowstore.LibraryRuleLabelRequest) ([]string, string, string) {
	q := store.config.QuoteIdentifier
	selects := make([]string, len(request.Fields))
	for i, field := range request.Fields {
		selects[i] = q(field)
	}
	from, filter := store.config.TableName(request.Table), q(request.Column)
	if !request.LibraryJoin {
		return selects, from, filter
	}
	for i, field := range request.Fields {
		selects[i] = "x." + q(field)
		if field == "NAME" {
			selects[i] = "lc." + q(field)
		}
	}
	from += " x inner join " + store.config.TableName("LIBRARYCOMPONENT") + " lc on lc.OI = x.OWNER_OI"
	return selects, from, "x." + q(request.Column)
}

func (store *Store) ReadLibraryRuleLabelOwners(ctx context.Context, request rowstore.LibraryRuleLabelRequest) ([]rowstore.Row, uint64, error) {
	args, selector, err := ruleLabelSelector(request)
	if err != nil {
		return nil, 0, err
	}
	if len(args) == 0 {
		return nil, 0, nil
	}
	if !ruleLabelEdgeAllowed(request) {
		return nil, 0, fmt.Errorf("unsupported rule label edge %s.%s", request.Table, request.Column)
	}
	if err := ruleLabelFieldsAreLabels(request.Fields); err != nil {
		return nil, 0, err
	}
	params := make([]string, len(args))
	for i := range args {
		params[i] = store.config.Parameter(i + 1)
	}
	q := store.config.QuoteIdentifier
	selects, from, filter := ruleLabelSelect(store, request)
	filter, err = ruleLabelOwnerFilter(q, request, filter, selector)
	if err != nil {
		return nil, 0, err
	}
	// Keep all versions and join on OI alone. Conflicts abstain in the
	// projection; joining current or exact owners would change labels.
	query := "select " + strings.Join(selects, ", ") + " from " + from + " where " + filter + " in (" + strings.Join(params, ", ") + ")"
	physical, err := store.readFamilyPhysical(ctx, request.Table, query, nil, args...)
	var result []rowstore.Row
	for _, raw := range physical {
		row := rowstore.Row{}
		for _, field := range request.Fields {
			var text sql.NullString
			if err := text.Scan(raw[field]); err != nil {
				return nil, 1, err
			}
			if text.Valid {
				row[field] = rowstore.TextValue(text.String)
			} else {
				row[field] = rowstore.Null(catalog.TypeText)
			}
		}
		result = append(result, row)
	}
	return result, 1, err
}
func (store *Store) ReadLibraryRuleComponentPresence(ctx context.Context) (bool, uint64, error) {
	return store.ReadComponentRelationPresence(ctx, "COMPONENT_X_RULE")
}

// ReadLibraryRuleComponentUses reads the components that name any of the rules
// it is given. The trailing int caps the returned rows after the owner-approval
// filter; zero reads every row.
func (store *Store) ReadLibraryRuleComponentUses(ctx context.Context, ois []int32, column string, relation bool, tables map[string]string, approved bool, limit int, content bool) ([]rowstore.Row, uint64, error) {
	if column != "RULE_OI" && column != "MANYRULE_OI" {
		return nil, 0, fmt.Errorf("unsupported rule component field %s", column)
	}
	if relation && column != "RULE_OI" {
		return nil, 0, fmt.Errorf("invalid rule component relation")
	}
	references := make([]int64, len(ois))
	for index, oi := range ois {
		references[index] = int64(oi)
	}
	return store.readSourceComponentUses(ctx, references, column, "COMPONENT_X_RULE", "RULE_OI", relation, tables, approved, false, limit, content)
}
