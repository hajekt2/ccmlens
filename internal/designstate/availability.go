package designstate

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
)

// Absence is many-valued, and the kinds are not interchangeable.
//
// A missing field can mean that the source type cannot carry it at all, that
// the source carries it but this build does not decode it yet, that this
// particular row never stated it, or that the object genuinely has nothing
// there. Only the last is a fact about the design. The others are facts about
// the reader or about one row, and a diff that treated any of them as emptiness
// would report a difference that does not exist - or, worse, report agreement
// between two documents that never looked at the field.
//
// One state is not an absence at all: Partial says the field's value is
// reported from this source at a reduced fidelity the declaration itself
// names. It compares, because a real value sits under it, and it is on the
// comparison layer to meet the other side at the fidelity both prove - see
// internal/statediff, which normalizes whitespace when either side of a
// wording comparison declares its text partial.
//
// So the diff engine turns every declared absence into not-comparable, a
// partial declaration into a comparison both sides know to be reduced, and
// only a genuine emptiness into a plain comparison, and the contract has to
// make them distinguishable in the serialized form.
//
// # How it is encoded, and why not per value
//
// The obvious encoding wraps every value in {state, value}. It is precise and
// it is unusable: it multiplies the size of a document that already carries
// thousands of fields, and it makes the common case - a field that is simply
// there - the noisy one.
//
// This contract declares absence instead. A document carries an ordered list of
// FieldAvailability entries naming contract paths it could not fill, and every
// path it does not name is available: a value there is real, and no value there
// is a real emptiness. Declarations exist at three scopes - the document, one
// node, one object - because availability genuinely varies per object. A
// Message owner's paragraph formatting is decoded and a Page owner's is not,
// from the same package, so per-document declarations alone would have to
// choose between claiming too much and claiming too little.
//
// The cost of a declarative encoding is that a path could be misspelled and
// mean nothing. Validate closes that: every path is checked against the paths
// the contract types actually define, derived by reflection from those types,
// so a declaration that names nothing is a validation failure rather than a
// silent claim.
type Availability string

const (
	// Available is the implicit state of every path not declared. It may also
	// be declared explicitly, which is how a narrower scope takes a path back
	// out of a broader declaration.
	Available Availability = "available"
	// Partial is presence at reduced fidelity: the source reports the field's
	// value, and something about the way it stores it keeps the report from
	// being the whole truth. The declaration names what the reduction is, and
	// Reason is where it does. A consumer may compare a partial value, but it
	// must read the declaration first: two sources can store the same words at
	// different fidelities, and comparing them raw would report differences
	// that are properties of the storage rather than of the design.
	Partial Availability = "partial"
	// NotInSource is absence of the first kind: this source type cannot carry
	// the field at all. A repository has no container generation; a package has
	// no checkout state.
	NotInSource Availability = "not-in-source"
	// NotDecoded is absence of the second kind: the source carries the field
	// and this build does not read it yet. It is the state a format generation
	// blocker and a record wrapper this build does not read both produce.
	NotDecoded Availability = "not-decoded"
	// NotStated is absence of the third kind: the source carries the field, this
	// build reads it, and this particular row never stated it. It is the state a
	// record that was created but never written produces.
	//
	// It exists because the alternative readings are both false. It is not
	// NotInSource - the column is right there and other rows of the same table
	// fill it - and it is not NotDecoded, because nothing failed to decode. Above
	// all it is not a real emptiness, which is the reading that costs something:
	// an empty column on a row whose edit markers show it was never edited is an
	// unset value rather than a value of nothing, and comparing it against a
	// package that carries the default for it reports a difference where no
	// designer made one.
	//
	// The narrowness is the point. Only a member that has a default may be declared
	// this way, and only on a row whose own edit markers show it was never edited.
	// See internal/exstream/variable_settings.go for the column list this licenses.
	NotStated Availability = "not-stated"
)

// Availabilities is every state a declaration may carry, in the order a reader
// meets them: available first, then the kinds of absence.
//
// It exists so that the states have one list rather than three. Validate checks
// against it, and the schema generator pins the published enum from it. Without
// one list, adding a state to the type would leave
// the schema silently refusing documents that used it.
var Availabilities = []Availability{Available, Partial, NotInSource, NotDecoded, NotStated}

// Comparable reports whether a field in this state may be compared. Every
// declared absence yields not-comparable, never unchanged; partial yields a
// comparison, because the value under it is real.
func (a Availability) Comparable() bool { return a == Available || a == Partial }

// Known reports whether this is a state the contract defines.
func (a Availability) Known() bool {
	for _, known := range Availabilities {
		if a == known {
			return true
		}
	}
	return false
}

// FieldAvailability declares the state of one contract path.
//
// Path is a contract path: JSON member names joined by dots, with "[]" after a
// collection member. A declaration covers the path and everything beneath it,
// so "objects[].text" covers every run and every colour channel under it.
//
// Reason is prose for a human reading the document. It is not parsed, and a
// consumer must branch on State.
type FieldAvailability struct {
	Path   string       `json:"path"`
	State  Availability `json:"state"`
	Reason string       `json:"reason,omitempty"`
}

// ObjectTypeAvailability declares an object class a document's source cannot
// carry at all.
//
// It is the population's counterpart to FieldAvailability. A field declaration
// says one path of one object could not be filled; this says no object of a
// class exists on this side because the source type does not hold that class, so
// an object of it in the other document of a comparison is outside this source's
// boundary rather than an object this document holds alone.
//
// A package is why it is needed. It flattens a design: a library component's
// wording and drawing arrive inside the page that places it and the component
// keeps no class of its own, one Named Colors record replaces the repository's
// one object per colour, and the search keys and flow targets a design names
// never reach the container. Counting every one of those repository objects as
// left-only reports the container's boundary as the design's population.
//
// Reason is prose for a human reading the document. It is not parsed, and a
// consumer must branch on State.
type ObjectTypeAvailability struct {
	ObjectType string       `json:"object_type"`
	State      Availability `json:"state"`
	Reason     string       `json:"reason,omitempty"`
}

// Scope names which set of paths a declaration list is written against.
type Scope string

const (
	// ScopeDocument paths are rooted at the document, so an object's own field
	// is reached as "objects[].variable_settings".
	ScopeDocument Scope = "document"
	// ScopeNode paths are relative to one node: "path", "properties".
	ScopeNode Scope = "node"
	// ScopeObject paths are relative to one object: "variable_settings",
	// "text[].runs[].font.family".
	ScopeObject Scope = "object"
)

// ObjectFieldPrefix and NodeFieldPrefix map a scoped path onto its document
// path, which is what lets an object-scope lookup fall back to the document.
const (
	ObjectFieldPrefix = "objects[]."
	NodeFieldPrefix   = "nodes[]."
)

// FieldAvailability resolves one document path against the document's own
// declarations.
func (d *DesignState) FieldAvailability(path string) FieldAvailability {
	return resolve(d.Availability, path)
}

// ObjectFieldAvailability resolves an object-relative path for one object.
//
// The object's own declarations are consulted first and the document's second,
// so a document-wide statement can be narrowed - or widened - by one object
// without either scope having to know about the other. Within a scope the
// longest matching declaration wins, so a statement about
// "text[].runs[].font.family" beats one about "text".
func (d *DesignState) ObjectFieldAvailability(object Object, path string) FieldAvailability {
	if entry := resolve(object.Availability, path); entry.Path != "" {
		return entry
	}
	return resolve(d.Availability, ObjectFieldPrefix+path)
}

// NodeFieldAvailability resolves a node-relative path for one node, with the
// same two-scope rule as ObjectFieldAvailability.
func (d *DesignState) NodeFieldAvailability(node Node, path string) FieldAvailability {
	if entry := resolve(node.Availability, path); entry.Path != "" {
		return entry
	}
	return resolve(d.Availability, NodeFieldPrefix+path)
}

// resolve returns the longest declaration covering path, or the implicit
// available state with an empty path when none does. An empty Path on the
// result is what says "undeclared": no valid declaration can carry one, because
// the empty string is not a contract path.
func resolve(entries []FieldAvailability, path string) FieldAvailability {
	best := FieldAvailability{State: Available}
	for _, entry := range entries {
		if !covers(entry.Path, path) {
			continue
		}
		if best.Path == "" || len(entry.Path) > len(best.Path) {
			best = entry
		}
	}
	return best
}

// covers reports whether a declaration at declared applies to path. A
// declaration applies to itself and to everything beneath it, where "beneath"
// is a dot for a member and "[]" for a collection's elements.
func covers(declared, path string) bool {
	if declared == "" {
		return false
	}
	if declared == path {
		return true
	}
	return strings.HasPrefix(path, declared+".") || strings.HasPrefix(path, declared+"[]")
}

// Paths returns every declarable contract path in a scope, sorted.
//
// They are derived from the contract types themselves rather than listed, so a
// field added to the contract is declarable the moment it exists and a field
// removed stops being declarable with it. That is the property that makes
// validating a declaration worth doing at all.
func Paths(scope Scope) []string {
	switch scope {
	case ScopeNode:
		return walkPaths(reflect.TypeOf(Node{}))
	case ScopeObject:
		return walkPaths(reflect.TypeOf(Object{}))
	default:
		return walkPaths(reflect.TypeOf(DesignState{}))
	}
}

// pathSets caches the three registries. They are derived from types that cannot
// change at runtime, so deriving them once is enough.
var pathSets sync.Map

func pathSet(scope Scope) map[string]struct{} {
	if set, ok := pathSets.Load(scope); ok {
		return set.(map[string]struct{})
	}
	paths := Paths(scope)
	set := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		set[path] = struct{}{}
	}
	pathSets.Store(scope, set)
	return set
}

// walkPaths enumerates the JSON member paths of a type.
//
// The availability lists themselves are skipped: a declaration about where
// declarations live says nothing, and admitting it would let a document declare
// its own metadata unavailable.
func walkPaths(target reflect.Type) []string {
	var paths []string
	seen := map[string]struct{}{}
	var walk func(reflect.Type, string, []reflect.Type)
	walk = func(current reflect.Type, prefix string, stack []reflect.Type) {
		for current.Kind() == reflect.Pointer {
			current = current.Elem()
		}
		if current.Kind() != reflect.Struct {
			return
		}
		for _, ancestor := range stack {
			if ancestor == current {
				return
			}
		}
		stack = append(stack, current)
		for _, field := range reflect.VisibleFields(current) {
			if !field.IsExported() {
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" || name == "" {
				continue
			}
			if field.Type == reflect.TypeOf([]FieldAvailability(nil)) ||
				field.Type == reflect.TypeOf([]ObjectTypeAvailability(nil)) {
				continue
			}
			path := prefix + name
			if _, ok := seen[path]; !ok {
				seen[path] = struct{}{}
				paths = append(paths, path)
			}
			element := field.Type
			childPrefix := path + "."
			for element.Kind() == reflect.Pointer {
				element = element.Elem()
			}
			if element.Kind() == reflect.Slice {
				element = element.Elem()
				childPrefix = path + "[]."
			}
			walk(element, childPrefix, stack)
		}
	}
	walk(target, "", nil)
	sort.Strings(paths)
	return paths
}

// validateAvailability checks one scope's declarations: known state, known
// path, no path declared twice.
func validateAvailability(entries []FieldAvailability, scope Scope, where string) error {
	known := pathSet(scope)
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if !entry.State.Known() {
			return fmt.Errorf("%s: availability state %q at %q is not one of %s",
				where, entry.State, entry.Path, joinAvailabilities())
		}
		if _, ok := known[entry.Path]; !ok {
			return fmt.Errorf("%s: availability path %q is not a %s path of the contract",
				where, entry.Path, scope)
		}
		if _, ok := seen[entry.Path]; ok {
			return fmt.Errorf("%s: availability path %q is declared twice", where, entry.Path)
		}
		seen[entry.Path] = struct{}{}
	}
	return nil
}

// validateObjectTypeAvailability checks the population counterpart of a field
// declaration: a known state, a named class, and one entry per class.
//
// It does not refuse a document that declares a class it also holds, because
// that is a claim about a source type and a single package can contradict it
// without the class becoming unreachable; the comparison ignores a contradicted
// declaration instead of failing on that package.
func validateObjectTypeAvailability(entries []ObjectTypeAvailability) error {
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.ObjectType == "" {
			return fmt.Errorf("object type availability entry has no object_type")
		}
		if !entry.State.Known() {
			return fmt.Errorf("object type availability at %q: state %q is not one of %s",
				entry.ObjectType, entry.State, joinAvailabilities())
		}
		if _, ok := seen[entry.ObjectType]; ok {
			return fmt.Errorf("object type availability at %q is declared twice", entry.ObjectType)
		}
		seen[entry.ObjectType] = struct{}{}
	}
	return nil
}

// joinAvailabilities renders the known states for an error message.
func joinAvailabilities() string {
	names := make([]string, 0, len(Availabilities))
	for _, state := range Availabilities {
		names = append(names, string(state))
	}
	return strings.Join(names, ", ")
}
