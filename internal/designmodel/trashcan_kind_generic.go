package designmodel

import "sort"

// inboundReferencesFor returns the stored columns that can reference one
// target table, in table-then-column order.
func inboundReferencesFor(table string) []inboundColumn {
	references := append(append([]inboundColumn{}, inboundReferenceColumns[table]...), supplementaryInboundReferenceColumns[table]...)
	sort.Slice(references, func(left, right int) bool {
		if references[left].table != references[right].table {
			return references[left].table < references[right].table
		}
		return references[left].column < references[right].column
	})
	return references
}

// inboundReferenceFilters names the discriminator column of a reference table
// whose rows can name objects of several tables: the row names this target only
// when that column holds the target's table number. OBJECTLIST_ITEM stores it
// in REF_TABLE, and PKG_PROF_OBJECTS stores it in TABLE_NUM. Every other
// reference column is read unfiltered, so any row naming the OI counts.
var inboundReferenceFilters = map[inboundColumn]string{
	{"OBJECTLIST_ITEM", "REF_OI"}:  "REF_TABLE",
	{"PKG_PROF_OBJECTS", "REF_OI"}: "TABLE_NUM",
}

// InboundReference names one stored column that can point at a target table by
// OI. A non-empty TypeColumn is the discriminator column of that row: the row
// names the target only when TypeColumn holds the target's table number.
type InboundReference struct{ Table, Column, TypeColumn string }

// TableInboundReferences returns the stored columns that can reference one
// target table, in table-then-column order, and whether the table has any.
// `object list --unused` treats a row naming the object in one of these columns
// as a use.
func TableInboundReferences(table string) ([]InboundReference, bool) {
	registered := inboundReferencesFor(table)
	if len(registered) == 0 {
		return nil, false
	}
	references := make([]InboundReference, 0, len(registered))
	for _, reference := range registered {
		references = append(references, InboundReference{Table: reference.table, Column: reference.column, TypeColumn: inboundReferenceFilters[reference]})
	}
	return references, true
}
