package statediff

import (
	"strconv"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// fontRefEquivalent accepts either spelling of the same effective font: the
// same OI, or the same format-rendered font name. Packager canonicalizes
// duplicate FONT rows, so an unchanged run can name a different OI while still
// resolving to the same family, size, style, and weight carried beside this
// reference; and a repository resolves a FONT row to its facename where a
// package renders the published label for the same row.
func fontRefEquivalent(a, b *designstate.Ref) bool {
	switch {
	case a == nil || b == nil:
		return a == nil && b == nil
	case a.ObjectType != b.ObjectType:
		return false
	case a.OI != 0 && b.OI != 0 && a.OI == b.OI:
		return true
	default:
		return a.Name != "" && a.Name == b.Name
	}
}

// Comparing a reference by what it identifies, not by how it is spelled.
//
// A Ref is an identity without a version, used where one object points at
// another, and what it states is which object. Under one repository lineage that
// is the oi, and the name beside it is a label the two producers render
// separately.
//
// Comparing the whole reference makes every reference to a renamed object report
// as a change of the referring object, which is wrong twice over. It is wrong on
// a genuine rename - a paragraph whose wording is untouched would report as
// content-changed because a variable it names was renamed, and the rename is
// already reported on the variable itself. And it is wrong on the two sources'
// known disagreement about font names: a repository resolves a FONT row to its
// facename and a package renders the published report label, so a paragraph's
// runs could report as changed wording while pointing at the same font object at
// the same oi.
// So a reference is reduced to what identifies its target before comparison, by
// the same lineage judgement that decides the pairing. Under an unrelated
// lineage the oi means nothing and the name is all there is, which is the same
// fallback and the same reason. The reported value stays the document's own
// reference, so a consumer still sees both spellings.

// Which member identifies the target is decided per comparison rather than per
// reference, because it has to be a member both documents state.
//
// The two sources do not always state the same one. A repository resolves a
// run's font to the FONT row's oi; a package names the font object from its
// catalog and publishes no id for it. Keying the first by oi and the second by
// name would compare two different questions and report a difference on every
// run that carries a font. So the mode is the weaker of the two values: by oi
// when every reference on both sides carries one, and by name otherwise.

// refKey reduces one reference to what identifies its target, in the mode the
// pair of values settled on.
func (e *engine) refKey(objectType, name string, oi int64, byID bool) string {
	if byID {
		return objectType + "#" + strconv.FormatInt(oi, 10)
	}
	return objectType + ":" + name
}

// refMode reports whether two values may be compared by object id. It requires
// the lineage that makes an id mean anything and an id on every reference both
// values carry.
func (e *engine) refMode(left, right any) bool {
	return e.options.Lineage == SameLineage && allRefsNumbered(left) && allRefsNumbered(right)
}

// allRefsNumbered reports whether every reference a value carries states an
// object id. A value with no reference in it is vacuously true, which is what
// makes the mode irrelevant where it does not apply.
func allRefsNumbered(value any) bool {
	numbered := func(ref *designstate.Ref) bool { return ref == nil || ref.OI != 0 }
	all := func(refs []*designstate.Ref) bool {
		for _, ref := range refs {
			if !numbered(ref) {
				return false
			}
		}
		return true
	}
	switch typed := value.(type) {
	case designstate.Ref:
		return typed.OI != 0
	case *designstate.Ref:
		return numbered(typed)
	case []*designstate.Ref:
		return all(typed)
	case [][]*designstate.Ref:
		for _, box := range typed {
			if !all(box) {
				return false
			}
		}
		return true
	case []designstate.TextRun:
		return allRunsNumbered(typed)
	case [][]designstate.TextRun:
		for _, box := range typed {
			if !allRunsNumbered(box) {
				return false
			}
		}
		return true
	case []designstate.Containment:
		for _, item := range typed {
			if item.Ref.OI == 0 {
				return false
			}
		}
		return true
	case []designstate.DataFileMapping:
		for _, item := range typed {
			if !numbered(item.Variable) {
				return false
			}
		}
		return true
	}
	return true
}

func allRunsNumbered(runs []designstate.TextRun) bool {
	for _, run := range runs {
		if run.Variable != nil && run.Variable.OI == 0 {
			return false
		}
	}
	return true
}

// compareKey encodes a value for equality with every reference it carries
// reduced.
//
// The type switch names exactly the shapes the engine's own projections produce.
// Anything else falls through to plain canonical encoding, so a contract member
// this does not know is compared as it stands rather than silently skipped.
func (e *engine) compareKey(value any, byID bool) string {
	switch typed := value.(type) {
	case designstate.Ref:
		return e.refKey(typed.ObjectType, typed.Name, typed.OI, byID)
	case *designstate.Ref:
		return encodeValue(e.reduceRef(typed, byID))
	case []*designstate.Ref:
		return encodeValue(e.reduceRefs(typed, byID))
	case [][]*designstate.Ref:
		grouped := make([][]*string, 0, len(typed))
		for _, box := range typed {
			grouped = append(grouped, e.reduceRefs(box, byID))
		}
		return encodeValue(grouped)
	case []designstate.TextRun:
		return encodeValue(e.reduceRuns(typed, byID))
	case [][]designstate.TextRun:
		grouped := make([][]reducedRun, 0, len(typed))
		for _, box := range typed {
			grouped = append(grouped, e.reduceRuns(box, byID))
		}
		return encodeValue(grouped)
	case []designstate.Containment:
		reduced := make([]reducedContainment, 0, len(typed))
		for _, item := range typed {
			reduced = append(reduced, reducedContainment{Order: item.Order, Ref: e.refKey(
				item.Ref.ObjectType, item.Ref.Name, item.Ref.OI, byID)})
		}
		return encodeValue(reduced)
	case []designstate.DataFileMapping:
		reduced := make([]reducedMapping, 0, len(typed))
		for _, item := range typed {
			reduced = append(reduced, reducedMapping{
				Path: item.Path, Attribute: item.Attribute, Variable: e.reduceRef(item.Variable, byID),
				Layout: item.Layout, Begin: item.Begin, Length: item.Length,
			})
		}
		return encodeValue(reduced)
	}
	return encodeValue(value)
}

func (e *engine) reduceRef(ref *designstate.Ref, byID bool) *string {
	if ref == nil {
		return nil
	}
	key := e.refKey(ref.ObjectType, ref.Name, ref.OI, byID)
	return &key
}

func (e *engine) reduceRefs(refs []*designstate.Ref, byID bool) []*string {
	reduced := make([]*string, 0, len(refs))
	for _, ref := range refs {
		reduced = append(reduced, e.reduceRef(ref, byID))
	}
	return reduced
}

type reducedRun struct {
	Kind     string  `json:"kind"`
	Text     string  `json:"text,omitempty"`
	Variable *string `json:"variable,omitempty"`
}

func (e *engine) reduceRuns(runs []designstate.TextRun, byID bool) []reducedRun {
	reduced := make([]reducedRun, 0, len(runs))
	for _, run := range runs {
		reduced = append(reduced, reducedRun{Kind: run.Kind, Text: run.Text, Variable: e.reduceRef(run.Variable, byID)})
	}
	return reduced
}

type reducedContainment struct {
	Order int64  `json:"order"`
	Ref   string `json:"ref"`
}

type reducedMapping struct {
	Path      string  `json:"path"`
	Attribute string  `json:"attribute,omitempty"`
	Variable  *string `json:"variable,omitempty"`
	Layout    *int64  `json:"layout,omitempty"`
	Begin     *int64  `json:"begin,omitempty"`
	Length    *int64  `json:"length,omitempty"`
}
