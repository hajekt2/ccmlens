package statediff

import (
	"reflect"
	"sort"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Computing the difference inside a list.
//
// Before this file a list was compared as one value and reported as two whole
// values, and the renderer re-derived the difference from them. That put the
// alignment in the wrong place twice over. The JSON carried every unchanged
// entry on both sides, which on a text-heavy design was most of the document;
// and a text stream's thirteen attribute lists were each aligned on their own,
// so a removed run reported its font at one index and its wording at another,
// because sixteen identical fonts align to the last one and sixteen distinct
// literals do not.
//
// So the alignment is made here, once, by the engine, and carried as a Delta:
// the removed, added and changed entries with one entry of context beside them
// and the unchanged stretches collapsed to a count. Every rendering reads the
// same Delta, and the run's font and its wording cannot disagree about which
// run it was.
//
// Three kinds of list share one shape. A text stream's runs are aligned by what
// each run says, a text stream's blocks by their whole value, and any other
// list of records - a data file's mappings, an object's contains - by each
// record reduced the way the comparison reduces it, so that a mapping whose
// variable was renamed is not a changed mapping. The kind only tells a renderer
// how to spell an entry.

// deltaContext is how many unchanged entries are kept beside a change. One on
// each side places a run in its sentence; a patch's two would print the
// neighbours' neighbours, which for runs that are whole sentences is too much.
const deltaContext = 1

// listSide is one side of a list comparison, prepared for alignment: the
// document's own entries, the key each is aligned by, and where each sits.
type listSide struct {
	entries []any
	keys    []string
	// indexes are the positions a DeltaOp reports: within the box where the list
	// is grouped by text box, flat otherwise. boxes carries the box ordinal per
	// entry where grouped and is nil otherwise.
	indexes []int
	boxes   []int64
	absent  bool
}

// deltaSpec is what differs between the three kinds of list.
type deltaSpec struct {
	kind string
	// identity reduces an entry for a context or changed operation. Nil means the
	// whole entry.
	identity func(entry any) any
	// pairable says whether a removal and an addition in the same gap may be
	// reported as one changed entry. The positions index the two sides.
	pairable func(left, right listSide, leftPos, rightPos int) bool
	// changes names the differing members of two paired entries.
	changes func(left, right any) []Change
	// changesOnEqual applies changes to two entries the alignment called equal
	// as well. A run's key is what it says and its font is a member, so equal
	// runs may still differ; a record's key is its whole reduced value, so two
	// equal records differ only in a reference's spelling, which is not a change.
	changesOnEqual bool
}

// rawOp is one alignment step before context and collapsing are applied.
type rawOp struct {
	op          string
	left, right int
	changes     []Change
}

// buildDelta aligns two sides and states the difference between them.
func buildDelta(left, right listSide, spec deltaSpec) Delta {
	operations := align(left.keys, right.keys)
	raw := pairRawOps(operations, left, right, spec)

	delta := Delta{
		Kind:        spec.kind,
		LeftCount:   len(left.entries),
		RightCount:  len(right.entries),
		LeftAbsent:  left.absent,
		RightAbsent: right.absent,
	}
	for _, operation := range raw {
		switch operation.op {
		case OpRemoved:
			delta.Removed++
		case OpAdded:
			delta.Added++
		case OpChanged:
			delta.Changed++
		}
	}

	// An equal step within deltaContext of a change is context; the rest
	// collapse to a count.
	changed := make([]bool, len(raw))
	for index, operation := range raw {
		changed[index] = operation.op != OpEqual
	}
	isContext := func(index int) bool {
		for distance := 1; distance <= deltaContext; distance++ {
			if index-distance >= 0 && changed[index-distance] {
				return true
			}
			if index+distance < len(raw) && changed[index+distance] {
				return true
			}
		}
		return false
	}

	ops := make([]DeltaOp, 0, len(raw))
	equalRun := 0
	flush := func() {
		if equalRun > 0 {
			ops = append(ops, DeltaOp{Op: OpEqual, Count: equalRun})
			equalRun = 0
		}
	}
	for index, operation := range raw {
		if operation.op == OpEqual && !isContext(index) {
			equalRun++
			continue
		}
		flush()
		op := DeltaOp{Op: operation.op}
		if operation.op == OpEqual {
			op.Op = OpContext
		}
		if operation.left >= 0 {
			op.LeftIndex = intPointer(left.indexes[operation.left])
			if left.boxes != nil {
				op.Box = int64Pointer(left.boxes[operation.left])
			}
		}
		if operation.right >= 0 {
			op.RightIndex = intPointer(right.indexes[operation.right])
			if op.Box == nil && right.boxes != nil {
				op.Box = int64Pointer(right.boxes[operation.right])
			}
		}
		switch op.Op {
		case OpRemoved:
			op.Value = left.entries[operation.left]
		case OpAdded:
			op.Value = right.entries[operation.right]
		case OpChanged:
			op.Value = identityOf(spec, right.entries[operation.right])
			op.Changes = operation.changes
		default:
			op.Value = identityOf(spec, left.entries[operation.left])
		}
		ops = append(ops, op)
	}
	flush()
	delta.Ops = ops
	return delta
}

func identityOf(spec deltaSpec, entry any) any {
	if spec.identity == nil {
		return entry
	}
	return spec.identity(entry)
}

// pairRawOps turns the alignment into operations: an equal step whose members
// differ becomes a change, and a removal and an addition in the same gap become
// a change where the spec allows, so a run whose one word was edited reports as
// one changed run rather than as a removal and an unrelated addition.
func pairRawOps(operations []alignOp, left, right listSide, spec deltaSpec) []rawOp {
	var raw []rawOp
	for index := 0; index < len(operations); {
		operation := operations[index]
		if operation.kind == opEqual {
			step := rawOp{op: OpEqual, left: operation.left, right: operation.right}
			if spec.changesOnEqual && spec.changes != nil {
				if changes := spec.changes(left.entries[operation.left], right.entries[operation.right]); len(changes) > 0 {
					step.op, step.changes = OpChanged, changes
				}
			}
			raw = append(raw, step)
			index++
			continue
		}
		var removed, added []int
		for ; index < len(operations) && operations[index].kind != opEqual; index++ {
			if operations[index].kind == opRemoved {
				removed = append(removed, operations[index].left)
				continue
			}
			added = append(added, operations[index].right)
		}
		longest := len(removed)
		if len(added) > longest {
			longest = len(added)
		}
		for position := 0; position < longest; position++ {
			if position < len(removed) && position < len(added) &&
				(spec.pairable == nil || spec.pairable(left, right, removed[position], added[position])) {
				step := rawOp{op: OpChanged, left: removed[position], right: added[position]}
				if spec.changes != nil {
					step.changes = spec.changes(left.entries[removed[position]], right.entries[added[position]])
				}
				raw = append(raw, step)
				continue
			}
			if position < len(removed) {
				raw = append(raw, rawOp{op: OpRemoved, left: removed[position], right: -1})
			}
			if position < len(added) {
				raw = append(raw, rawOp{op: OpAdded, left: -1, right: added[position]})
			}
		}
	}
	return raw
}

func intPointer(value int) *int       { return &value }
func int64Pointer(value int64) *int64 { return &value }

// --- lists of records -----------------------------------------------------

// recordList reports whether a compared value is a list of records, which is
// what gets a Delta. A list of scalars - text[].order, code.arguments, position
// - is not: it is short, and "[1,2] -> [1]" says it better than operations do.
func recordList(value any) bool {
	if value == nil {
		return false
	}
	typed := reflect.TypeOf(value)
	if typed.Kind() != reflect.Slice {
		return false
	}
	element := typed.Elem()
	for element.Kind() == reflect.Pointer {
		element = element.Elem()
	}
	return element.Kind() == reflect.Struct
}

// entriesDelta states the difference between two lists of records, aligned by
// each record's reduced key so that a reference whose target did not change is
// not a changed record.
func (e *engine) entriesDelta(left, right any, byID bool) Delta {
	return buildDelta(e.entriesSide(left, byID), e.entriesSide(right, byID), deltaSpec{
		kind: DeltaEntries,
		changes: func(leftEntry, rightEntry any) []Change {
			return e.recordMemberChanges(leftEntry, rightEntry, byID)
		},
	})
}

// recordMemberChanges is memberChanges with the engine's reference rule applied
// to each member: a member that is a reference compares by what it identifies,
// under the mode the whole list settled on, so a mapping whose path changed
// while its variable was merely renamed reports the path and not the variable.
func (e *engine) recordMemberChanges(left, right any, byID bool) []Change {
	leftMembers, leftOK := canonicalValue(left).(map[string]any)
	rightMembers, rightOK := canonicalValue(right).(map[string]any)
	if !leftOK || !rightOK {
		return memberChanges(left, right)
	}
	var changes []Change
	for _, key := range unionKeys(leftMembers, rightMembers) {
		leftValue, rightValue := leftMembers[key], rightMembers[key]
		if leftRef, rightRef, bothRefs := refMembers(leftValue, rightValue); bothRefs {
			if e.refKey(leftRef.ObjectType, leftRef.Name, leftRef.OI, byID) ==
				e.refKey(rightRef.ObjectType, rightRef.Name, rightRef.OI, byID) {
				continue
			}
		} else if encodeEntry(leftValue) == encodeEntry(rightValue) {
			continue
		}
		changes = append(changes, Change{Field: key, Left: leftValue, Right: rightValue})
	}
	sort.SliceStable(changes, func(first, second int) bool { return changes[first].Field < changes[second].Field })
	return changes
}

// refMembers reads two canonical members as references where both are one: an
// object whose keys are a subset of object_type, name, and oi.
func refMembers(left, right any) (designstate.Ref, designstate.Ref, bool) {
	leftRef, leftOK := refMember(left)
	rightRef, rightOK := refMember(right)
	return leftRef, rightRef, leftOK && rightOK
}

func refMember(value any) (designstate.Ref, bool) {
	members, ok := value.(map[string]any)
	if !ok || len(members) == 0 {
		return designstate.Ref{}, false
	}
	for key := range members {
		switch key {
		case "object_type", "name", "oi":
		default:
			return designstate.Ref{}, false
		}
	}
	ref := refFromMap(members)
	return *ref, true
}

func (e *engine) entriesSide(value any, byID bool) listSide {
	side := listSide{absent: value == nil}
	if value == nil {
		return side
	}
	list := reflect.ValueOf(value)
	for index := 0; index < list.Len(); index++ {
		entry := list.Index(index)
		// One entry is keyed as a one-element list of its own type, so that the
		// reduction the comparison already applies to the whole list applies to
		// the entry.
		single := reflect.MakeSlice(list.Type(), 1, 1)
		single.Index(0).Set(entry)
		side.entries = append(side.entries, entry.Interface())
		side.keys = append(side.keys, e.compareKey(single.Interface(), byID))
		side.indexes = append(side.indexes, index)
	}
	return side
}

// memberChanges names the members of two records that differ, by their JSON
// names, which is the form a consumer and a renderer both read them in.
func memberChanges(left, right any) []Change {
	leftMembers, leftOK := canonicalValue(left).(map[string]any)
	rightMembers, rightOK := canonicalValue(right).(map[string]any)
	if !leftOK || !rightOK {
		if encodeEntry(left) == encodeEntry(right) {
			return nil
		}
		return []Change{{Field: "", Left: left, Right: right}}
	}
	var changes []Change
	for _, key := range unionKeys(leftMembers, rightMembers) {
		if encodeEntry(leftMembers[key]) == encodeEntry(rightMembers[key]) {
			continue
		}
		changes = append(changes, Change{Field: key, Left: leftMembers[key], Right: rightMembers[key]})
	}
	sort.SliceStable(changes, func(first, second int) bool { return changes[first].Field < changes[second].Field })
	return changes
}

// --- placements -----------------------------------------------------------

// placementRef is one node's position, kept by the engine for the finding it
// belongs to.
type placementRef struct {
	order int64
	path  []designstate.PathElement
}

// indexPlacementPaths groups every node's order and ancestor path under the key
// an object is looked up by, sorted by document order, for Finding.Placements.
// It is built only for a side whose coverage states hierarchy.
func indexPlacementPaths(state designstate.DesignState) map[placementIndexKey][]placementRef {
	if !state.Coverage.Hierarchy() {
		return nil
	}
	index := make(map[placementIndexKey][]placementRef, len(state.Nodes))
	for _, node := range state.Nodes {
		key := placementLookupKey(node.Identity)
		index[key] = append(index[key], placementRef{order: node.Order, path: ancestorsOf(node)})
	}
	for _, refs := range index {
		sort.SliceStable(refs, func(first, second int) bool { return refs[first].order < refs[second].order })
	}
	return index
}

// ancestorsOf is a node's path without the node itself. The repository
// projection spells a path down to and including the node it places, and a
// placement is the way to it, so the last element is dropped where it is the
// node.
func ancestorsOf(node designstate.Node) []designstate.PathElement {
	path := node.Path
	if len(path) == 0 {
		return path
	}
	last := path[len(path)-1]
	if last.ObjectType != node.Identity.ObjectType {
		return path
	}
	if (last.OI != 0 && last.OI == node.Identity.OI) || (last.OI == 0 && last.Name == node.Identity.Name) {
		return path[:len(path)-1]
	}
	return path
}

// placementsFor reads one object's placements, from the left document where it
// carries hierarchy and from the right otherwise. Nil where neither does, or
// where the object is placed nowhere.
func (e *engine) placementsFor(leftIdentity, rightIdentity *designstate.Identity) *Placements {
	for _, candidate := range []struct {
		side     string
		index    map[placementIndexKey][]placementRef
		identity *designstate.Identity
	}{
		{SideLeft, e.placementPathsLeft, leftIdentity},
		{SideRight, e.placementPathsRight, rightIdentity},
	} {
		if candidate.index == nil || candidate.identity == nil {
			continue
		}
		refs := candidate.index[placementLookupKey(*candidate.identity)]
		if len(refs) == 0 {
			continue
		}
		placements := &Placements{Side: candidate.side, Count: len(refs)}
		for index, ref := range refs {
			if index >= placementBudget {
				break
			}
			placements.Paths = append(placements.Paths, Placement{Order: ref.order, Path: ref.path})
		}
		return placements
	}
	return nil
}
