package catalog

import "slices"

// ComponentReferenceList describes the stored COMPONENT pointer to an external
// list. OWNER_OI alone does not identify the list or its component/version.
type ComponentReferenceList struct {
	Pointer, Table string
	Columns        []string
}

var componentReferenceLists = []ComponentReferenceList{
	{"MANYVAR_OI", "COMPONENT_X_VAR", []string{"OI", "SEQ_NUM", "OWNER_OI", "VARIABLE_OI", "LENGTH", "OFFSET"}},
	{"MANYRULE_OI", "COMPONENT_X_RULE", []string{"OI", "SEQ_NUM", "OWNER_OI", "RULE_OI"}},
	{"MANYFUNC_OI", "COMPONENT_X_FUNC", []string{"OI", "SEQ_NUM", "OWNER_OI", "FUNCTION_OI"}},
	{"MANYFIELD_OI", "COMPONENT_X_FIELD", []string{"OI", "SEQ_NUM", "OWNER_OI", "REF_OI"}},
	{"MANYMESSAGE_OI", "COMPONENT_X_MESS", []string{"OI", "SEQ_NUM", "OWNER_OI", "MESSAGE_OI"}},
	{"MANYHYPER_OI", "COMPONENT_X_HYPER", []string{"OI", "SEQ_NUM", "OWNER_OI", "HYPERLINK_ANCH_OI", "HYPERLINK_TYPE"}},
	{"MANYIROLE_OI", "COMPONENT_X_IROLE", []string{"OI", "SEQ_NUM", "OWNER_OI", "IROLE_OI"}},
}

// ComponentReferenceLists returns detached copies of the component reference
// list declarations: each MANY*_OI column, its list table and that table's
// columns.
func ComponentReferenceLists() []ComponentReferenceList {
	out := slices.Clone(componentReferenceLists)
	for i := range out {
		out[i].Columns = slices.Clone(out[i].Columns)
	}
	return out
}
