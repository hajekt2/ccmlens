package statediff

import (
	"reflect"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// The compared fields.
//
// Each entry is one contract path. The path is what availability is resolved
// against, so the granularity here is not cosmetic: it decides what a
// declaration can take away and what it can give back.
//
// Variable settings are compared leaf by leaf for exactly that reason. The
// repository declares objects[].variable_settings not-decoded for a whole
// document and then declares three calculation members available again, which
// only works if the engine asks about the members rather than about the group.
// Asking at group level would throw away the three members both sources fill,
// which are most of what a variable comparison can say at all.
//
// Data-file members are compared leaf by leaf for symmetry and because the
// contract's own per-member absence rules (begin, length, and layout are
// nullable because zero is a legitimate value) only mean something per member.

// family decides which classification a differing field produces.
type family int

const (
	// familyProperty is what an object is: identity, ownership, settings,
	// mappings. A difference here is property-changed.
	familyProperty family = iota
	// familyContent is what an object says or computes: code and wording. A
	// difference here is content-changed, which outranks property-changed.
	familyContent
	// familyPosition is where an object sits in the hierarchy. A difference here
	// is moved, and it is only ever resolved where both documents carry
	// hierarchy.
	familyPosition
)

// positionField is not a member of the contract's object type. It is compared
// from nodes[], so its availability is resolved at document scope against
// "nodes" - which is the declaration a package writes, and the reason a
// repository-to-package diff reports position as not-comparable rather than as
// unchanged.
const positionField = "position"

// comparedField is one path the engine resolves and compares.
type comparedField struct {
	path   string
	family family
	// availabilityPath is the contract path availability is resolved at, which is
	// the same as path except where a field is derived from more than one member.
	availabilityPath string
	// documentScope resolves the path against the document rather than against
	// the object. Only position does.
	documentScope bool
}

// standardFields are compared at every depth: what the object is.
func standardFields() []comparedField {
	fields := []comparedField{
		{path: "identity.name", family: familyProperty},
		{path: "identity.version", family: familyProperty},
		{path: "owner", family: familyProperty},
		{path: "last_edit", family: familyProperty},
		{path: "properties", family: familyProperty},
		{path: "contains", family: familyProperty},
		{path: positionField, family: familyPosition, availabilityPath: "nodes", documentScope: true},
	}
	for _, path := range variableSettingsPaths {
		fields = append(fields, comparedField{path: path, family: familyProperty})
	}
	for _, path := range dataFilePaths {
		fields = append(fields, comparedField{path: path, family: familyProperty})
	}
	return fields
}

// detailFields are compared at detailed depth only: what the object says.
//
// They are absent rather than declared at standard depth. A field the shallower
// document never produced is absent by depth, and depth on the envelope already
// says so; declaring it unavailable as well would put a reader's decision into
// the comparison twice and would make a standard-depth comparison look like a
// build that cannot read code.
func detailFields() []comparedField {
	fields := []comparedField{
		{path: "code.origin", family: familyContent},
		{path: "code.text", family: familyContent},
		{path: "code.arguments", family: familyContent},
	}
	return append(fields, textFields()...)
}

// comparedFields is the ordered field set for one depth. The order is the order
// findings report changes in, so it is fixed here rather than derived from a
// map.
func comparedFields(depth designstate.Depth) []comparedField {
	fields := standardFields()
	if depth.Detailed() {
		fields = append(fields, detailFields()...)
	}
	for index := range fields {
		if fields[index].availabilityPath == "" {
			fields[index].availabilityPath = fields[index].path
		}
	}
	return fields
}

// groupedLeafPaths enumerates a settings type's leaf members as contract paths.
//
// The rule is one level: a struct member of the root is a group and is walked
// into; everything below it is a leaf, whatever its type. That is exactly the
// shape both settings types have - VariableSettings is eight groups of scalars
// and references, DataFile is scalars and one ordered slice - and deriving the
// list from the types rather than listing it means a member added to the
// contract is compared the day it exists.
func groupedLeafPaths(root reflect.Type, prefix string) []string {
	var paths []string
	var walk func(reflect.Type, string, bool)
	walk = func(current reflect.Type, at string, top bool) {
		for current.Kind() == reflect.Pointer {
			current = current.Elem()
		}
		if current.Kind() != reflect.Struct {
			return
		}
		for _, field := range reflect.VisibleFields(current) {
			if !field.IsExported() {
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			path := at + name
			member := field.Type
			for member.Kind() == reflect.Pointer {
				member = member.Elem()
			}
			if top && member.Kind() == reflect.Struct {
				walk(member, path+".", false)
				continue
			}
			paths = append(paths, path)
		}
	}
	walk(root, prefix, true)
	sort.Strings(paths)
	return paths
}

var (
	variableSettingsPaths = groupedLeafPaths(reflect.TypeOf(designstate.VariableSettings{}), "variable_settings.")
	dataFilePaths         = groupedLeafPaths(reflect.TypeOf(designstate.DataFile{}), "data_file.")
)

// groupedLeafValue reads one leaf path out of a settings value.
//
// A nil root, or a nil group inside it, yields nil for every leaf beneath it,
// which is the contract's own reading: an unstated member that no declaration
// covers means the object does not carry that setting. Two nils therefore
// compare equal, and that is a real agreement about a real emptiness.
func groupedLeafValue(root reflect.Value, path, prefix string) any {
	members := strings.Split(strings.TrimPrefix(path, prefix), ".")
	current := root
	for _, member := range members {
		for current.Kind() == reflect.Pointer {
			if current.IsNil() {
				return nil
			}
			current = current.Elem()
		}
		if current.Kind() != reflect.Struct {
			return nil
		}
		next, ok := fieldByJSONName(current, member)
		if !ok {
			return nil
		}
		current = next
	}
	for current.Kind() == reflect.Pointer {
		if current.IsNil() {
			return nil
		}
		current = current.Elem()
	}
	if !current.IsValid() {
		return nil
	}
	if current.Kind() == reflect.Slice && current.IsNil() {
		return nil
	}
	return current.Interface()
}

func fieldByJSONName(target reflect.Value, name string) (reflect.Value, bool) {
	structType := target.Type()
	for _, field := range reflect.VisibleFields(structType) {
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if tag == name {
			return target.FieldByIndex(field.Index), true
		}
	}
	return reflect.Value{}, false
}
