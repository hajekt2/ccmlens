package designmodel

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// LibraryRuleScalars retains an immutable stored rule, including missing, NULL,
// empty and opaque fields. Read aliases and condition rendering do not change
// stored values. The source column is RULE_TEXT; RULETEXT is an alias column.
type LibraryRuleScalars struct{ stored rowstore.Row }

func InterpretLibraryRule(row rowstore.Row) LibraryRuleScalars {
	return LibraryRuleScalars{stored: cloneRow(row)}
}
func (rule LibraryRuleScalars) StoredFields() rowstore.Row          { return cloneRow(rule.stored) }
func (rule LibraryRuleScalars) Stored(column string) rowstore.Value { return rule.stored[column] }
func (rule LibraryRuleScalars) Text(column string) string {
	value := rule.Stored(column)
	if libraryRuleBitColumn(column) && !value.IsNull() && value.ReadText() != "" {
		return value.ReadText()
	}
	return scalarReadText(value)
}

// libraryRuleBitColumn reports whether the catalog declares a LIBRARYRULE column
// as a bit. The catalog is the only source: ADVANCED is an Integer column and
// keeps its own code. ColumnType keeps this per-field test from copying the
// whole table descriptor.
func libraryRuleBitColumn(column string) bool {
	definition, ok := catalog.Current().ColumnType("LIBRARYRULE", strings.ToUpper(column))
	return ok && definition.Kind == catalog.TypeBool
}

// DescriptionSource retains nonblank alias fallback. State instead selects
// its source column by schema presence, even when that column is NULL/empty.
func (rule LibraryRuleScalars) DescriptionSource() string {
	for _, field := range []string{"RULE_TEXT", "RULETEXT"} {
		if text := rule.Text(field); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}
func LibraryRuleSourceField(columns map[string]bool) string {
	if columns["RULE_TEXT"] {
		return "RULE_TEXT"
	}
	if columns["RULETEXT"] {
		return "RULETEXT"
	}
	return ""
}
func (rule LibraryRuleScalars) StateSource(field string) string {
	return NormalizeStoredSource(rule.Text(field))
}
