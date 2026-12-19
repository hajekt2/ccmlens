package sqlstore

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ContainsMatch configures the backend's documented LIKE grammar. Access uses
// bracket lists and UCase, SQL Server bracket lists plus ESCAPE, SQLite ESCAPE.
func ContainsMatch(fold string, brackets, escape bool) func(string, string, string, bool) (string, string) {
	return func(column, parameter, term string, literal bool) (string, string) {
		var pattern strings.Builder
		pattern.WriteByte('%')
		for _, character := range term {
			if literal {
				switch {
				case character == '[' && brackets:
					pattern.WriteString("[[]")
					continue
				case (character == '%' || character == '_') && !escape:
					pattern.WriteByte('[')
					pattern.WriteRune(character)
					pattern.WriteByte(']')
					continue
				case (character == '%' || character == '_' || character == '!') && escape:
					pattern.WriteByte('!')
				}
			}
			pattern.WriteRune(character)
		}
		pattern.WriteByte('%')
		clause := fmt.Sprintf("%s(%s) like %s(%s)", fold, column, fold, parameter)
		if literal && escape {
			clause += " escape '!'"
		}
		return clause, pattern.String()
	}
}

// ExactMatch compares a whole folded value instead of containing it, so a name
// selects one object no matter how many other names hold it.
func ExactMatch(fold string) func(string, string, string, bool) (string, string) {
	return func(column, parameter, term string, _ bool) (string, string) {
		return fmt.Sprintf("%s(%s) = %s(%s)", fold, column, fold, parameter), term
	}
}

// Component reads omit the default alias to keep driver diagnostics.
func (tx *transaction) projectionWhere(table catalog.Table, projection rowstore.Projection, offset int, qualifiers ...string) (string, []any, error) {
	qualifier := "d."
	if len(qualifiers) != 0 {
		qualifier = qualifiers[0]
	}

	var parts []string
	var args []any
	if len(projection.Any) > 0 {
		alternatives := make([]string, 0, len(projection.Any))
		for _, predicate := range projection.Any {
			if len(predicate) == 0 {
				return "", nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "projection alternative with no field")
			}
			clause, values, err := tx.predicateWhereQualified(table, predicate, offset+len(args), qualifier)
			if err != nil {
				return "", nil, err
			}
			alternatives = append(alternatives, "("+clause+")")
			args = append(args, values...)
		}
		parts = append(parts, "("+strings.Join(alternatives, " or ")+")")
	}
	seen := map[string]bool{}
	for _, name := range projection.NonNull {
		if _, ok := table.Column(name); !ok || seen[name] {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "unknown or duplicate non-null column %s", name)
		}
		seen[name] = true
		parts = append(parts, qualifier+tx.store.config.QuoteIdentifier(name)+" is not null")
	}
	if len(projection.Exclude) != 0 {
		excluded, values, err := tx.excludeWhere(table, projection.Exclude, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, "not ("+excluded+")")
		args = append(args, values...)
	}
	quote := tx.store.config.QuoteIdentifier
	if match := projection.Match; match != nil {
		column, ok := table.Column(match.Column)
		builder := tx.store.config.TextMatch
		if match.Exact {
			builder = tx.store.config.ExactMatch
		}
		if !ok || column.Type.Kind != catalog.TypeText || builder == nil {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "search requires a catalog Text column and adapter match grammar")
		}
		clause, pattern := builder(quote(match.Column), tx.store.config.Parameter(offset+len(args)+1), match.Pattern, match.Literal)
		parts = append(parts, clause)
		args = append(args, pattern)
	}
	if len(projection.AntiJoin) > 0 {
		clauses, values, err := tx.antiJoinClauses(table, projection.AntiJoin, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, clauses...)
		args = append(args, values...)
	}
	if greatest := projection.Greatest; greatest != nil {
		key, keyOK := table.Column(greatest.Key)
		column, columnOK := table.Column(greatest.Column)
		if !keyOK || !columnOK || key.Type.Kind != catalog.TypeInt32 || column.Type.Kind != catalog.TypeInt32 || greatest.Key == greatest.Column {
			return "", nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "greatest selection requires distinct catalog Int32 key and value columns")
		}
		where, values, err := tx.predicateWhereFrom(table, greatest.Predicate, offset+len(args))
		if err != nil {
			return "", nil, err
		}
		history := "h." + quote(greatest.Key) + " = d." + quote(greatest.Key)
		if where != "" {
			history += " and " + where
		}
		if greatest.IncludeNull {
			// NOT EXISTS preserves descending-order NULL selection without
			// sentinel values or repeating bound history predicates.
			newer := "(h." + quote(greatest.Column) + " > d." + quote(greatest.Column) + " or (d." + quote(greatest.Column) + " is null and h." + quote(greatest.Column) + " is not null))"
			parts = append(parts, "not exists (select 1 from "+tx.store.config.TableName(table.Name)+" AS h where "+history+" and "+newer+")")
		} else {
			parts = append(parts, "d."+quote(greatest.Column)+" = (select max(h."+quote(greatest.Column)+") from "+tx.store.config.TableName(table.Name)+" AS h where "+history+")")
		}
		args = append(args, values...)
	}
	return strings.Join(parts, " and "), args, nil
}

// excludeWhere renders one projection exclusion. A row is dropped when it
// matches any term, so a caller states its independent exclusions - the class a
// kind names and the Trashcan folder - in one projection instead of one call
// each. A row whose comparison is unknown is still dropped: `not (unknown or
// false)` is unknown, and the outer filter keeps only true.
func (tx *transaction) excludeWhere(table catalog.Table, exclude rowstore.Predicate, offset int) (string, []any, error) {
	parts := make([]string, 0, len(exclude))
	var args []any
	for _, term := range exclude {
		clause, values, err := tx.predicateWhereQualified(table, rowstore.Predicate{term}, offset+len(args), "")
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, clause)
		args = append(args, values...)
	}
	return strings.Join(parts, " or "), args, nil
}

// antiJoinClauses renders one uncorrelated NOT IN per AntiJoin. Both sides are
// checked against the catalog, because a reference family this build does not
// know would otherwise report every row as unused.
//
// The subquery names no selected row, so a planner reads that family once and
// reuses the set for every row it keeps or drops. A correlated NOT EXISTS would
// compare against one selected row at a time, and a reference column with no
// index would make that a full scan of the family per selected row.
// NOT IN gives the NOT EXISTS answer through two terms: `is not null` removes
// the unknown a NULL reference column would put into the set, since any NULL
// would drop every row, and `key is null` keeps a row whose key no family row
// can equal, which is what an equality with NULL already returned.
func (tx *transaction) antiJoinClauses(table catalog.Table, joins []rowstore.AntiJoin, offset int) ([]string, []any, error) {
	quote := tx.store.config.QuoteIdentifier
	clauses := make([]string, 0, len(joins))
	var args []any
	for index, join := range joins {
		reference, ok := tx.store.catalog.Table(join.Table)
		if !ok || join.Table == "" {
			return nil, nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "anti-join names table %q, absent from the catalog", join.Table)
		}
		if _, ok := reference.Column(join.Column); !ok {
			return nil, nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "anti-join reference %s.%s is absent from the catalog", join.Table, join.Column)
		}
		key := join.KeyColumn
		if key == "" {
			key = "OI"
		}
		if _, ok := table.Column(key); !ok {
			return nil, nil, storeErr(rowstore.ErrorUnsupported, "read", table.Name, "anti-join key %s.%s is absent from the catalog", table.Name, key)
		}
		alias := fmt.Sprintf("u%d", index)
		referenceColumn := alias + "." + quote(join.Column)
		terms := []string{referenceColumn + " is not null"}
		if len(join.Predicate) > 0 {
			narrowed, values, err := tx.predicateWhereQualified(reference, join.Predicate, offset+len(args), alias+".")
			if err != nil {
				return nil, nil, err
			}
			terms = append(terms, narrowed)
			args = append(args, values...)
		}
		// Spell the alias with AS: every dialect accepts that form.
		clauses = append(clauses, "(d."+quote(key)+" is null or d."+quote(key)+" not in (select "+referenceColumn+" from "+tx.store.config.TableName(join.Table)+" AS "+alias+" where "+strings.Join(terms, " and ")+"))")
	}
	return clauses, args, nil
}
