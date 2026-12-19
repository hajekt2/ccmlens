package statediff

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Reading a field's value out of an object.
//
// Every value here is the contract's own shape rather than rendered text, so a
// Change carries something a consumer can act on. The wording paths are read in
// wording.go, where a text stream is compared run by run.

// objectValue reads one non-wording field out of an object.
//
// properties is absent here on purpose: it is an open name-value bag whose two
// sides are intersected by name rather than compared as a value, so it has its
// own comparison. See compareProperties.
func objectValue(object designstate.Object, path string) any {
	switch path {
	case "identity.name":
		return object.Identity.Name
	case "identity.version":
		return object.Identity.Version
	case "owner":
		if object.Owner == nil {
			return nil
		}
		return *object.Owner
	case "last_edit":
		if object.LastEdit == "" {
			return nil
		}
		return object.LastEdit
	case "contains":
		if len(object.Contains) == 0 {
			return nil
		}
		return object.Contains
	case "code.origin":
		if object.Code == nil {
			return nil
		}
		return object.Code.Origin
	case "code.text":
		if object.Code == nil {
			return nil
		}
		return object.Code.Text
	case "code.arguments":
		if object.Code == nil || len(object.Code.Arguments) == 0 {
			return nil
		}
		return object.Code.Arguments
	}
	if strings.HasPrefix(path, "variable_settings.") {
		return groupedLeafValue(settingsValue(object), path, "variable_settings.")
	}
	if strings.HasPrefix(path, "data_file.") {
		return groupedLeafValue(dataFileValue(object), path, "data_file.")
	}
	return nil
}

// encodeValue renders a value as canonical JSON for equality.
//
// Nothing compared here is a Go map, so the encoding is deterministic. A value
// that cannot encode gets a distinct marker rather than silently comparing
// equal to another one that also failed.
func encodeValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("!encode-error:%v", err)
	}
	return string(encoded)
}

// An object's positions in the hierarchy, as sorted rendered paths.
//
// Within one lineage a path element is keyed by its OI where it has one, so that
// renaming an ancestor does not report every object beneath it as moved. Where
// no OI is available, and across unrelated lineages where an OI names nothing in
// common, the key falls back to the name - the same fallback the pairing uses
// and for the same reason.
//
// The lookup is indexed rather than scanned. Position is compared once per
// paired object and again for every candidate a duplicate-name group tries, so
// walking the node list per lookup made the comparison cost objects times nodes
// - on a repository-to-repository diff, which is the one case where hierarchy is
// comparable on both sides and therefore the one case where node lists are
// largest. The index is built once per document and answers each lookup with one
// map read.

// placementIndexKey is how a node is found from an object's identity. It carries
// the name only where there is no OI to carry instead, which is what keeps the
// two arms of the old predicate - match by id, or match by name among the nodes
// that have no id - from collapsing into one another.
type placementIndexKey struct {
	objectType string
	oi         int64
	name       string
}

func placementLookupKey(identity designstate.Identity) placementIndexKey {
	if identity.OI != 0 {
		return placementIndexKey{objectType: identity.ObjectType, oi: identity.OI}
	}
	return placementIndexKey{objectType: identity.ObjectType, name: identity.Name}
}

// indexPlacements groups every node's rendered path under the key the objects
// that could name it will look it up by. Each bucket is sorted here, once,
// rather than at every lookup.
//
// byID says whether a path may be rendered with its ancestors' object ids. It
// is the lineage judgement, and it has to reach this far down: an ancestor's OI
// identifies the same object in both documents only within one repository
// lineage, so rendering it across unrelated lineages would report every placed
// object as moved because its ancestors happen to be numbered differently. That
// is the same reason pairing falls back to names, applied to the other place an
// id is read.
func indexPlacements(state designstate.DesignState, byID bool) map[placementIndexKey][]string {
	index := make(map[placementIndexKey][]string, len(state.Nodes))
	for _, node := range state.Nodes {
		key := placementLookupKey(node.Identity)
		index[key] = append(index[key], placementKey(node, byID))
	}
	for _, keys := range index {
		sort.Strings(keys)
	}
	return index
}

// placementKeys reads one object's placements out of a built index. The returned
// slice is the index's own and is never modified: it is encoded for comparison
// and carried into a Change that is only ever serialized.
func placementKeys(index map[placementIndexKey][]string, identity designstate.Identity) []string {
	return index[placementLookupKey(identity)]
}

func placementKey(node designstate.Node, byID bool) string {
	var parts []string
	for _, element := range node.Path {
		part := element.ObjectType + ":"
		if byID && element.OI != 0 {
			part += "#" + strconv.FormatInt(element.OI, 10)
		} else {
			part += element.Name
		}
		if element.Seq != 0 {
			part += "/" + strconv.FormatInt(element.Seq, 10)
		}
		parts = append(parts, part)
	}
	key := strings.Join(parts, " > ")
	if node.Seq != 0 {
		key += " @" + strconv.FormatInt(node.Seq, 10)
	}
	return key
}

// settingsValue and dataFileValue hand the reflective reader a typed nil rather
// than an untyped one where the object carries no settings, so it can walk the
// type and report nil per leaf instead of having nothing to walk.
func settingsValue(object designstate.Object) reflect.Value {
	return reflect.ValueOf(object.VariableSettings)
}

func dataFileValue(object designstate.Object) reflect.Value {
	return reflect.ValueOf(object.DataFile)
}
