package statediff

import (
	"sort"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Pairing.
//
// (object_type, oi) first, then name for the objects that are left. An OI is
// unique per object type and not globally, so the pair is the key and the OI
// alone is not.
// Pairing by OI is the main prize of the whole contract: it is what makes a
// rename reportable as a property change rather than as a removal plus an
// addition. It is also the step that is wrong by construction across unrelated
// repository lineages, whose OI spaces collide freely, which is why the caller
// has to state the lineage and why UnrelatedLineage skips this step entirely.

type objectKey struct {
	objectType string
	oi         int64
}

type nameKey struct {
	objectType string
	name       string
}

type pair struct {
	left, right int
	by          string
}

// ambiguousGroup is a set of objects sharing one type and name that no pairing
// can resolve. It is reported as one finding for the whole group rather than as
// a guess where a package repeats a single rule name.
type ambiguousGroup struct {
	objectType string
	name       string
	left       []int
	right      []int
}

type pairing struct {
	pairs     []pair
	leftOnly  []int
	rightOnly []int
	groups    []ambiguousGroup
}

// pairObjects runs the two steps in order and reports what is left over.
func (e *engine) pairObjects() pairing {
	var result pairing
	leftTaken := make([]bool, len(e.left.Objects))
	rightTaken := make([]bool, len(e.right.Objects))

	if e.options.Lineage == SameLineage {
		leftByOI := identityIndex(e.left)
		rightByOI := identityIndex(e.right)
		for _, key := range sortedObjectKeys(leftByOI, rightByOI) {
			lefts, rights := leftByOI[key], rightByOI[key]
			if len(lefts) == 1 && len(rights) == 1 {
				result.pairs = append(result.pairs, pair{left: lefts[0], right: rights[0], by: PairedByIdentity})
				leftTaken[lefts[0]], rightTaken[rights[0]] = true, true
				continue
			}
			// The contract says an object appears once per document per
			// (object_type, oi), so this cannot happen in a valid pair of
			// documents. It is reported rather than assumed away, because the
			// alternative is silently pairing one of them and losing the other.
			group := ambiguousGroup{objectType: key.objectType, name: e.left.Objects[lefts[0]].Identity.Name}
			for _, index := range lefts {
				group.left = append(group.left, index)
				leftTaken[index] = true
			}
			for _, index := range rights {
				group.right = append(group.right, index)
				rightTaken[index] = true
			}
			result.groups = append(result.groups, group)
		}
	}

	leftByName := nameIndex(e.left, leftTaken)
	rightByName := nameIndex(e.right, rightTaken)
	for _, key := range sortedNameKeys(leftByName, rightByName) {
		lefts, rights := leftByName[key], rightByName[key]
		if len(lefts) == 1 && len(rights) == 1 {
			result.pairs = append(result.pairs, pair{left: lefts[0], right: rights[0], by: PairedByName})
			leftTaken[lefts[0]], rightTaken[rights[0]] = true, true
			continue
		}
		// Inside a duplicate group, objects that compare identical cancel each
		// other. Any pairing among identical objects gives the same answer, so
		// this is a resolution rather than a guess - it is what turns twelve
		// same-named rules of which one changed into eleven unchanged objects and
		// one change. An object whose fields are all uncomparable cannot cancel:
		// two objects nobody read are not evidence of agreement.
		leftLeft, rightLeft, cancelled := e.cancelIdentical(lefts, rights)
		for _, cancelledPair := range cancelled {
			result.pairs = append(result.pairs, cancelledPair)
			leftTaken[cancelledPair.left], rightTaken[cancelledPair.right] = true, true
		}
		switch {
		case len(leftLeft) == 1 && len(rightLeft) == 1:
			result.pairs = append(result.pairs, pair{left: leftLeft[0], right: rightLeft[0], by: PairedByName})
			leftTaken[leftLeft[0]], rightTaken[rightLeft[0]] = true, true
		case len(leftLeft) == 0 || len(rightLeft) == 0:
			// One side is exhausted, so what is left is one-sided and needs no
			// pairing decision. It stays untaken and falls through to the
			// leftovers below, where the population judgement decides whether it
			// is a change or out of scope.
		default:
			group := ambiguousGroup{objectType: key.objectType, name: key.name}
			for _, index := range leftLeft {
				group.left = append(group.left, index)
				leftTaken[index] = true
			}
			for _, index := range rightLeft {
				group.right = append(group.right, index)
				rightTaken[index] = true
			}
			result.groups = append(result.groups, group)
		}
	}

	for index := range e.left.Objects {
		if !leftTaken[index] {
			result.leftOnly = append(result.leftOnly, index)
		}
	}
	for index := range e.right.Objects {
		if !rightTaken[index] {
			result.rightOnly = append(result.rightOnly, index)
		}
	}
	return result
}

// cancelIdentical pairs the objects that compare identical on both sides of a
// duplicate group and returns the leftovers.
//
// The cancelled objects come back as ordinary pairs rather than as a count, so
// each of them reports as the unchanged object it is, with its own identity,
// instead of as an anonymous tally.
func (e *engine) cancelIdentical(lefts, rights []int) ([]int, []int, []pair) {
	consumed := make(map[int]bool, len(rights))
	var leftLeft []int
	var cancelled []pair
	for _, leftIndex := range lefts {
		matched := -1
		for _, rightIndex := range rights {
			if consumed[rightIndex] {
				continue
			}
			same, compared := e.identical(leftIndex, rightIndex)
			if same && compared > 0 {
				matched = rightIndex
				break
			}
		}
		if matched < 0 {
			leftLeft = append(leftLeft, leftIndex)
			continue
		}
		consumed[matched] = true
		cancelled = append(cancelled, pair{left: leftIndex, right: matched, by: PairedByName})
	}
	var rightLeft []int
	for _, rightIndex := range rights {
		if !consumed[rightIndex] {
			rightLeft = append(rightLeft, rightIndex)
		}
	}
	return leftLeft, rightLeft, cancelled
}

// identityIndex indexes a document by the contract's pairing key, skipping any
// object whose OI is absent or declared unavailable. A zero there is not an id,
// and a document that says so must not have its zeros collide into one key.
func identityIndex(state designstate.DesignState) map[objectKey][]int {
	indexed := map[objectKey][]int{}
	for index, object := range state.Objects {
		if object.Identity.OI == 0 {
			continue
		}
		if !state.ObjectFieldAvailability(object, "identity.oi").State.Comparable() {
			continue
		}
		key := objectKey{object.Identity.ObjectType, object.Identity.OI}
		indexed[key] = append(indexed[key], index)
	}
	return indexed
}

func nameIndex(state designstate.DesignState, taken []bool) map[nameKey][]int {
	indexed := map[nameKey][]int{}
	for index, object := range state.Objects {
		if taken[index] {
			continue
		}
		key := nameKey{object.Identity.ObjectType, object.Identity.Name}
		indexed[key] = append(indexed[key], index)
	}
	return indexed
}

func sortedObjectKeys(left, right map[objectKey][]int) []objectKey {
	var keys []objectKey
	for key := range left {
		if len(right[key]) > 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(first, second int) bool {
		if keys[first].objectType != keys[second].objectType {
			return keys[first].objectType < keys[second].objectType
		}
		return keys[first].oi < keys[second].oi
	})
	return keys
}

func sortedNameKeys(left, right map[nameKey][]int) []nameKey {
	var keys []nameKey
	for key := range left {
		if len(right[key]) > 0 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(first, second int) bool {
		if keys[first].objectType != keys[second].objectType {
			return keys[first].objectType < keys[second].objectType
		}
		return keys[first].name < keys[second].name
	})
	return keys
}
