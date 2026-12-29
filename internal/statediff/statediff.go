// Package statediff compares two design-state documents.
//
// It is the one diff engine for the shared design-state contract.
// Both CLIs answer in one vocabulary, so one engine can compare any two
// documents in that vocabulary.
//
// Everything here is a pure function over two designstate.DesignState values.
// There is no I/O, no flag, and no command: a caller hands over two documents,
// two judgements, and gets a result.
//
// # The two judgements the engine refuses to make for you
//
// A design state carries no lineage identifier and no statement about how its
// population was scoped, deliberately, because neither is a fact about the
// design. Both are facts about which two documents somebody chose to compare,
// and getting either wrong produces a confident and entirely wrong answer.
//
// Lineage decides whether an OI means the same object on both sides. It does
// within one repository lineage - a database and the packages built from it -
// and it means nothing across unrelated repositories, whose OI spaces collide
// freely. Pairing two unrelated repositories by OI would silently compare a
// variable with a page.
//
// Population decides whether an object only one side holds is a difference. It
// is when both documents scope the same population, and it is not when they
// scope differently: a repository document is an application closure and a
// package additionally carries functions, rules, queues, styles, locales, and
// paper types that were never in it. Reporting those as added would report
// hundreds of changes that nobody made.
//
// Both are required options with no default, and Compare refuses a zero value
// rather than assuming one. An assumption in a default is an assumption nobody
// reads.
//
// # Availability decides comparability, per object
//
// This is the rule the whole contract exists to enforce, and the engine applies
// it before every single field comparison. A field either document declares
// unavailable - because the source type cannot carry it, or because this build
// does not read it yet - is not-comparable. It is never unchanged. Two documents
// that never looked at a field agree about nothing, and a diff that reported
// otherwise would be worse than no diff. Source-type absence is still recorded,
// but it is outside the achievable ceiling; not-decoded and not-stated remain
// real gaps within it.
//
// Resolution is per object and not per document, through
// designstate.ObjectFieldAvailability, because availability genuinely varies
// inside one document: from the same package a Message's wording resolves
// available and a Page's resolves not-decoded.
//
// # Which is why the summary leads with comparability
//
// Most fields are declared away by the repository side - code, data_file,
// last_edit, and every variable setting but three - so a real cross-source run
// classifies most fields not-comparable. That is correct and honest, and it
// creates the failure mode this package is most careful about: a
// mostly-not-comparable diff must never read as a mostly-unchanged one.
//
// So Summary leads with a Verdict and a Comparability block rather than with the
// change counts, the verdict distinguishes "nothing differed" from "nothing
// differed among the fields that could be compared", Comparability.Fields says
// per contract path how many objects were compared and how many were not and who
// declared them away, and Headline states all of it in one sentence that any
// renderer printing the summary prints too.
package statediff

import (
	"encoding/json"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// SchemaVersion is the compatibility boundary for a stored diff. It is
// deliberately independent of the design-state contract's own version: a diff is
// its own document kind and the two evolve for different reasons.
const SchemaVersion = 2

// Kind names the document so a stored result identifies itself rather than being
// inferred from the fields that happen to be present.
const Kind = "design_state_diff"

// The classifications a comparison reports.
//
// Every one of them is a statement about one object. NotComparable is the one
// that carries weight here: it is what both kinds of declared unavailability
// produce, and it is never collapsed into Unchanged.
const (
	// Added is an object the right document holds and the left does not.
	Added = "added"
	// Removed is an object the left document holds and the right does not.
	Removed = "removed"
	// Moved is a paired object whose placements in the hierarchy differ. It
	// requires hierarchy on both sides; see comparePosition.
	Moved = "moved"
	// PropertyChanged is a paired object whose identity, ownership, settings, or
	// data-file mapping differ.
	PropertyChanged = "property-changed"
	// ContentChanged is a paired object whose code or wording differ. It outranks
	// PropertyChanged, because content is the stronger statement.
	ContentChanged = "content-changed"
	// Unchanged is a paired object where everything comparable agreed. It does
	// not mean everything agreed: see the finding's own field counts, which say
	// how much of it could be compared at all.
	Unchanged = "unchanged"
	// NotComparable is a paired object where nothing at all could be compared, or
	// a group of same-named objects no pairing can resolve.
	NotComparable = "not-comparable"
)

// The sides an unpaired object or a one-sided declaration can sit on.
const (
	SideLeft  = "left"
	SideRight = "right"
	SideBoth  = "both"
	// SideComparison is a field both documents filled that the comparison itself
	// refuses, because comparing the two values would report a difference nobody
	// can act on. That is a code body whose two sides state different
	// origins, or the attributes of a data file's mappings when only one document
	// names any. It is kept apart from the declared states because it is the
	// engine's rule rather than a producer's limit, and closing it is a different
	// piece of work.
	SideComparison = "comparison"
)

// How a pair was formed, carried on the finding so a stored result states its
// own pairing rather than relying on the reader knowing the tool version.
const (
	// PairedByIdentity is the contract's primary key, (object_type, oi). It is
	// what makes a rename reportable as a property change rather than as a
	// removal plus an addition.
	PairedByIdentity = "identity"
	// PairedByName is the fallback for an object absent on one side by OI, and
	// the only rule available across unrelated lineages.
	PairedByName = "name"
)

// PairingRule names the rule set a whole comparison ran under.
const (
	PairingIdentityThenName = "identity_then_name"
	PairingNameOnly         = "name"
)

// Lineage is the caller's judgement about whether an OI names the same object in
// both documents.
//
// The contract carries no lineage identifier on purpose, because there is no
// fact in either source that settles it. What the caller has to reason from is
// the two source blocks: two repository documents naming one profile are one
// repository; a repository document and a package document are one lineage when
// the package was built from that repository, which the operator knows and the
// file does not say; two documents from unrelated databases are not, however
// alike their contents look.
type Lineage string

const (
	// SameLineage permits pairing by (object_type, oi). A database and the
	// packages built from it, or two states of one database.
	SameLineage Lineage = "same-lineage"
	// UnrelatedLineage forbids it. The OI spaces of two unrelated repositories
	// collide freely, so pairing falls back to object type and name.
	UnrelatedLineage Lineage = "unrelated-lineage"
)

// Population is the caller's judgement about whether an object only one side
// holds is a difference or merely outside the other document's scope.
type Population string

const (
	// SamePopulation means both documents set out to describe the same set of
	// objects, so an object only one side holds was added or removed. Two states
	// of one application, or two packages of it.
	SamePopulation Population = "same-population"
	// IntersectingPopulations means they did not, so an object only one side
	// holds is out of population and is counted rather than reported as a
	// change. A repository application closure against a package inventory is
	// the case this exists for: the package carries support objects that were
	// never in the closure, and the closure carries classes a package spells
	// differently.
	IntersectingPopulations Population = "intersecting-populations"
)

// Options carry the two required judgements and what the caller wants emitted.
type Options struct {
	// Lineage and Population have no defaults. Compare refuses a zero value for
	// either, because both change the answer and neither can be read off the
	// documents.
	Lineage    Lineage
	Population Population

	// PackageArtifactPair says both inputs are package files or saved package
	// reports, not design-state documents exported from packages. Only that pair
	// may use matching package digests as proof of byte identity.
	PackageArtifactPair bool

	// Depth is a ceiling on the comparison, not a promise. The effective depth is
	// the weakest of this and the two documents: a field the shallower side never
	// produced is absent by depth rather than by declaration, and comparing it
	// would report every body as absent on both sides and call that agreement.
	// Empty means detailed, which is the ceiling the documents themselves impose.
	Depth designstate.Depth

	// IncludeUnchanged emits a finding per unchanged object. They are always
	// counted; emitting them is opt-in because a design carries hundreds of
	// objects of which a handful changed.
	IncludeUnchanged bool
	// IncludeNotComparableFields lists, per finding, every field that could not
	// be compared and which side declared it. The counts are always present in
	// the finding and in Comparability.Fields; the per-object list is opt-in
	// because it is the largest thing a real run produces.
	IncludeNotComparableFields bool
	// IncludeOutOfPopulation lists the objects only one side holds when the
	// populations only intersect. The counts and the per-type breakdown are
	// always present.
	IncludeOutOfPopulation bool
	// IncludeFullValues carries both sides' whole values on a change that is
	// reported as a delta. The delta is the difference and is always present;
	// the whole values are opt-in because they repeat every unchanged entry on
	// both sides, which on a text-heavy design is most of the document. The two
	// design-state documents remain the complete record of each side.
	IncludeFullValues bool
}

// Change is one differing field, carrying the difference in the contract's own
// shapes rather than as rendered text, so a consumer can act on it.
//
// A scalar or a code body carries both sides whole, as Left and Right. A value
// that is absent on one side is null there. Absent here always means genuinely
// absent, because a field either side declared unavailable never reaches a
// Change: it is a NotComparableField instead.
//
// A list - the runs and blocks of a text stream, a data file's mappings, an
// object's contains - carries a Delta instead: the entries that were removed,
// added, or changed, with one entry of context around them, and the unchanged
// stretches collapsed to a count. Left and Right are then omitted unless
// Options.IncludeFullValues asked for them, because repeating every unchanged
// entry on both sides says nothing the delta does not and on a text-heavy
// design is most of the document.
//
// A short list of scalars - text[].order, code.arguments, position - keeps Left
// and Right whole: "[1,2] -> [1]" is its own best rendering.
type Change struct {
	Field string `json:"field"`
	Left  any    `json:"left"`
	Right any    `json:"right"`
	// Fields names every contract path this change reports for, where the change
	// folds several. A text stream's run delta reports for text[].runs and for
	// each run attribute path that differed on a paired run - font.ref,
	// color.rgb - because a reader wants one list of runs with the font change
	// inside it, not one list per attribute. Absent where the change is one
	// path's own.
	Fields []string `json:"fields,omitempty"`
	// Delta is the difference inside a list, present on a list change only.
	Delta *Delta `json:"delta,omitempty"`
}

// MarshalJSON writes left and right on a scalar change always, null included,
// because null there is the statement that one side has no value; and leaves
// them out of a delta change that does not carry them, because null there would
// read as the same statement and mean the opposite.
func (change Change) MarshalJSON() ([]byte, error) {
	if change.Delta != nil && change.Left == nil && change.Right == nil {
		return json.Marshal(changeWithoutValues{Field: change.Field, Fields: change.Fields, Delta: change.Delta})
	}
	return json.Marshal(changeWithValues{
		Field: change.Field, Left: change.Left, Right: change.Right, Fields: change.Fields, Delta: change.Delta,
	})
}

// JSONSchemaShape declares the wire form MarshalJSON writes, for the schema
// generator: left and right are optional members, present on every scalar
// change and on a delta change only when whole values were requested.
func (Change) JSONSchemaShape() any { return changeJSON{} }

type changeJSON struct {
	Field  string   `json:"field"`
	Left   any      `json:"left,omitempty"`
	Right  any      `json:"right,omitempty"`
	Fields []string `json:"fields,omitempty"`
	Delta  *Delta   `json:"delta,omitempty"`
}

type changeWithValues struct {
	Field  string   `json:"field"`
	Left   any      `json:"left"`
	Right  any      `json:"right"`
	Fields []string `json:"fields,omitempty"`
	Delta  *Delta   `json:"delta,omitempty"`
}

type changeWithoutValues struct {
	Field  string   `json:"field"`
	Fields []string `json:"fields,omitempty"`
	Delta  *Delta   `json:"delta,omitempty"`
}

// The kinds of list a Delta describes. The kind tells a renderer how to spell an
// entry; the shape of the operations is the same for all three.
const (
	// DeltaRuns is a text stream's runs, aligned by what each run says: its kind,
	// its literal characters, or the variable it names.
	DeltaRuns = "runs"
	// DeltaBlocks is a text stream's paragraph blocks, aligned by their whole
	// value.
	DeltaBlocks = "blocks"
	// DeltaEntries is any other list of records, aligned by each record reduced
	// the way the comparison reduces it.
	DeltaEntries = "entries"
)

// The operations a Delta is made of.
const (
	// OpEqual is a stretch of entries that agree, collapsed to a count.
	OpEqual = "equal"
	// OpContext is one unchanged entry kept beside a change so a reader can
	// place it. It carries the entry's identity, not its attributes.
	OpContext = "context"
	OpRemoved = "removed"
	OpAdded   = "added"
	// OpChanged is a paired entry whose members differ. It carries the entry's
	// identity and only the members that differ.
	OpChanged = "changed"
)

// Delta is the difference inside a list, as the operations that turn the left
// list into the right one.
//
// It is computed once, by the engine, and every rendering reads it: the JSON
// carries it, the text report and the review page spell it. One alignment
// therefore answers for all of them, which is what stops a font removal being
// reported at one index and the run it belonged to at another.
type Delta struct {
	Kind string `json:"kind"`
	// LeftCount and RightCount are the list lengths. LeftAbsent and RightAbsent
	// say that a side carried no list at all rather than an empty one.
	LeftCount   int  `json:"left_count"`
	RightCount  int  `json:"right_count"`
	LeftAbsent  bool `json:"left_absent,omitempty"`
	RightAbsent bool `json:"right_absent,omitempty"`
	Removed     int  `json:"removed"`
	Added       int  `json:"added"`
	Changed     int  `json:"changed"`
	// Ops are the operations in list order.
	Ops []DeltaOp `json:"ops"`
}

// DeltaOp is one operation of a Delta.
type DeltaOp struct {
	Op string `json:"op"`
	// Count is set on an equal stretch.
	Count int `json:"count,omitempty"`
	// LeftIndex and RightIndex are the entry's positions in the two lists,
	// whichever sides carry it. Where a text stream is compared box by box they
	// are positions within the box and Box is the box ordinal.
	LeftIndex  *int   `json:"left_index,omitempty"`
	RightIndex *int   `json:"right_index,omitempty"`
	Box        *int64 `json:"box,omitempty"`
	// Value is the entry: whole on a removal or an addition, reduced to its
	// identity on context and on a change.
	Value any `json:"value,omitempty"`
	// Changes are the differing members of a changed entry, each as a Change
	// whose Field is the member's path within the entry.
	Changes []Change `json:"changes,omitempty"`
}

// NotComparableField is one field that could not be compared, and why.
//
// Both states mean the same thing to the comparison and are kept apart anyway,
// because they mean different things to whoever reads the result: not-in-source
// is permanent and not-decoded is a build that has not caught up yet.
type NotComparableField struct {
	Field string `json:"field"`
	// Side is which document declared it: left, right, or both.
	Side string `json:"side"`
	// LeftState and RightState are the resolved availability states. One of them
	// is "available" when only the other side declared the path.
	LeftState  designstate.Availability `json:"left_state"`
	RightState designstate.Availability `json:"right_state"`
	// Reason is the declaring document's own prose. It is not parsed.
	Reason string `json:"reason,omitempty"`
}

// Finding is one object-level result.
//
// A paired object produces one finding. An ambiguous group of same-named objects
// produces one finding for the whole group rather than one per object, because
// one row per object would say the same thing repeatedly and still answer
// nothing.
type Finding struct {
	Classification string `json:"classification"`
	ObjectType     string `json:"object_type"`
	// Name is the right document's name where there is one, so a finding reads
	// as the state being moved to. A rename is visible as the identity.name
	// change and in LeftName.
	Name string `json:"name"`
	// LeftName is set only when the two sides name the object differently.
	LeftName string `json:"left_name,omitempty"`
	OI       int64  `json:"oi,omitempty"`
	PairedBy string `json:"paired_by,omitempty"`
	// Side is set on an unpaired finding: left for removed, right for added.
	Side string `json:"side,omitempty"`
	// LeftCount and RightCount are set on a group finding and say how many
	// objects it covers on each side.
	LeftCount  int    `json:"left_count,omitempty"`
	RightCount int    `json:"right_count,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// ComparedFields and NotComparableFields are how much of this object the
	// comparison could see. They are always present, including on an unchanged
	// finding, because "unchanged" over two comparable fields and "unchanged"
	// over forty are not the same statement.
	ComparedFields      int `json:"compared_fields"`
	NotComparableFields int `json:"not_comparable_fields"`
	// Changes are every differing field. On a group finding they are the fields
	// whose transition is the same under every possible pairing.
	Changes []Change `json:"changes,omitempty"`
	// ChangedFields names every field that differs across a group, including
	// those Changes cannot state a single transition for. Group findings only.
	ChangedFields []string `json:"changed_fields,omitempty"`
	// NotComparable lists the fields that could not be compared. Populated only
	// when Options.IncludeNotComparableFields is set.
	NotComparable []NotComparableField `json:"not_comparable,omitempty"`
	// Placements is where the object sits in the hierarchy, from whichever
	// document carries one. Absent where neither does, and on a group finding.
	Placements *Placements `json:"placements,omitempty"`
}

// Placements is where one object sits in a document's hierarchy.
//
// It exists so a rendering can show a change where a designer would look for
// it - under its document and section - rather than in a flat list sorted by
// object type. It is read off the nodes one side already carries and claims
// nothing the position comparison does not: a repository-to-package diff shows
// the repository's placements and still reports position as not comparable.
//
// A reusable object is placed many times - a footer paragraph sits in every
// document of an application - so the list is bounded and Count says how many
// placements there are in all. Paths are in document order.
type Placements struct {
	// Side is the document the placements were read from: left where it carries
	// hierarchy, right otherwise.
	Side  string      `json:"side"`
	Count int         `json:"count"`
	Paths []Placement `json:"paths"`
}

// Placement is one position: the node's order in its document and the path of
// its ancestors, outermost first. The object itself is not repeated at the end.
type Placement struct {
	Order int64                     `json:"order"`
	Path  []designstate.PathElement `json:"path"`
}

// placementBudget bounds Placements.Paths. Eight is more than any rendering
// shows and less than a footer paragraph's twenty documents, which Count states.
const placementBudget = 8

// FieldCoverage is one contract path's share of the comparison.
//
// This table is the answer to "what fraction of the comparison was actually
// possible", at the granularity a reader can act on. A row with Compared 0 and a
// non-zero NotComparable says a whole field family was never looked at, and Reason
// says by whom and why in the declaring document's own words.
//
// The four NotComparable* members are disjoint and sum to NotComparable.
type FieldCoverage struct {
	Field string `json:"field"`
	// Compared is the number of objects where the field was compared, and
	// Changed how many of those differed.
	Compared int `json:"compared"`
	Changed  int `json:"changed"`

	NotComparable      int `json:"not_comparable"`
	NotComparableLeft  int `json:"not_comparable_left"`
	NotComparableRight int `json:"not_comparable_right"`
	NotComparableBoth  int `json:"not_comparable_both"`
	// NotInSource is the subset of NotComparable where at least one side
	// declares that the source type cannot carry the field. It is excluded from
	// the achievable denominator, but remains part of the contract total.
	NotInSource int `json:"not_in_source"`
	// NotComparableByRule is the engine's own refusals rather than a document's
	// declaration. See SideComparison.
	NotComparableByRule int `json:"not_comparable_by_rule"`

	// Reason is the first declaration encountered for this path, kept so the
	// table explains itself without a second lookup.
	Reason string `json:"reason,omitempty"`
}

// Comparability is how much of the comparison was possible. It sits at the top
// of the summary rather than beside the change counts, because it is the member
// that stops a mostly-not-comparable result reading as a mostly-unchanged one.
type Comparability struct {
	// ComparedFields and NotComparableFields count object-field comparisons
	// across every paired object.
	ComparedFields      int `json:"compared_fields"`
	NotComparableFields int `json:"not_comparable_fields"`
	// ContractTotalFields is every paired object-field outcome, including fields
	// outside the source's expressive boundary.
	ContractTotalFields int `json:"contract_total_fields"`
	// AchievableFields excludes only outcomes where a participating source
	// declares not-in-source. Not-decoded, not-stated, and engine-rule refusals
	// remain here because they are real comparison gaps.
	AchievableFields int `json:"achievable_fields"`
	// FieldCoveragePercent is ComparedFields over ContractTotalFields, rounded.
	// It keeps the original contract-total number visible.
	FieldCoveragePercent int `json:"field_coverage_percent"`
	// AchievableFieldCoveragePercent is ComparedFields over AchievableFields,
	// rounded. It is the headline coverage against what the two sources can
	// express for this pairing.
	AchievableFieldCoveragePercent int `json:"achievable_field_coverage_percent"`

	// ComparedObjects is the paired objects where at least one field could be
	// compared, and NotComparableObjects the paired objects where none could.
	ComparedObjects       int `json:"compared_objects"`
	NotComparableObjects  int `json:"not_comparable_objects"`
	ObjectCoveragePercent int `json:"object_coverage_percent"`

	// Fields is the per-path breakdown, ordered by path.
	Fields []FieldCoverage `json:"fields"`
}

// Verdict is the one-line answer, and it exists so that "nothing changed" and
// "almost nothing could be compared" cannot be confused by a consumer that reads
// only one member.
type Verdict string

const (
	// VerdictDifferencesFound means something that could be compared differed.
	VerdictDifferencesFound Verdict = "differences-found"
	// VerdictNoDifferences means nothing differed, every achievable field was
	// comparable, and no contract field family was entirely unobserved. Exact
	// package byte identity is the exception to the last condition: it proves the
	// two inputs agree independently of what their shared projection omits.
	// Fields outside a source's expressive boundary remain outside the achievable
	// denominator. This is the only verdict that may be read as "these two agree".
	VerdictNoDifferences Verdict = "no-differences-found"
	// VerdictNoDifferencesAmongComparable means nothing differed among the fields
	// that could be compared, and some could not. It is deliberately not spelled
	// as agreement.
	VerdictNoDifferencesAmongComparable Verdict = "no-differences-among-comparable-fields"
	// VerdictNothingComparable means no field of any object was comparable, so
	// the result says nothing about the design at all.
	VerdictNothingComparable Verdict = "nothing-comparable"
)

// Summary is the whole result in counts.
//
// Verdict, Headline, and Comparability come first on purpose. The change counts
// below them are meaningless without the coverage above them, and a summary that
// put Unchanged first would invite exactly the misreading this engine is built
// to prevent.
type Summary struct {
	Verdict Verdict `json:"verdict"`
	// Headline states the verdict, the population, the changes, and the coverage
	// in one sentence, so any renderer that prints the summary prints the
	// coverage too and cannot accidentally print only the change counts.
	Headline      string        `json:"headline"`
	Comparability Comparability `json:"comparability"`

	Added           int `json:"added"`
	Removed         int `json:"removed"`
	Moved           int `json:"moved"`
	PropertyChanged int `json:"property_changed"`
	ContentChanged  int `json:"content_changed"`
	Unchanged       int `json:"unchanged"`
	// NotComparable counts objects, not findings: an ambiguous group contributes
	// every object on both of its sides.
	NotComparable int `json:"not_comparable"`
	// OutOfPopulation counts the objects only one side holds when the caller said
	// the two populations only intersect. They are not changes and are never
	// counted as added or removed.
	OutOfPopulation int `json:"out_of_population"`
}

// Changed reports whether anything that could be compared differed. It is
// deliberately not the negation of "unchanged": a result with no changes and no
// coverage is not agreement, and Verdict is what says so.
func (s Summary) Changed() bool {
	return s.Added+s.Removed+s.Moved+s.PropertyChanged+s.ContentChanged > 0
}

// Gates reports whether a --fail-on-change caller should treat this result as a
// failure. It lives here so that both CLIs ask one question rather than each
// spelling the rule out, which is how the two came to disagree with the
// workflows that call them.
//
// Three things gate: something comparable differed, the two documents disagree
// about what they describe, or nothing was comparable at all.
//
// The last is the one worth stating. A result that compared no field of any
// object says nothing about the design, and passing a pipeline on it would be
// passing on a comparison that never happened.
//
// The middle one is here because a subject difference is reported as a
// difference and must therefore be gated as one. It is deliberately not folded
// into the object counts or the verdict: it is a difference between two
// comparisons rather than between two objects, and the summary keeps saying so.
//
// What does not gate is a comparison that was possible in part and found no
// difference in that part. Source-type absence is outside the achievable
// ceiling, so a package compared with itself can reach VerdictNoDifferences;
// not-decoded and not-stated gaps remain inside the ceiling and keep the
// comparison partial.
//
// The partial coverage is not thereby hidden. Every rendering leads with the
// verdict and with the fraction that was comparable, and a caller that wants the
// stricter reading has the verdict itself to test.
func (r Result) Gates() bool {
	return r.Summary.Changed() ||
		len(r.SubjectChanges) > 0 ||
		r.Summary.Verdict == VerdictNothingComparable
}

// PopulationCount is one object type's share of the objects only one side holds.
type PopulationCount struct {
	ObjectType string `json:"object_type"`
	LeftOnly   int    `json:"left_only"`
	RightOnly  int    `json:"right_only"`
	// NotInSource is the objects of this class that the other document's source
	// declares it cannot carry at all. They are one-sided like the other two
	// counts and are neither of them: the class is outside that source's boundary
	// rather than absent from its population.
	NotInSource int `json:"not_in_source,omitempty"`
}

// PopulationReport says what the two documents held and how much of it the two
// had in common, so an intersection that collapses is visible as a number rather
// than as a diff full of nothing.
type PopulationReport struct {
	Mode         Population `json:"mode"`
	LeftObjects  int        `json:"left_objects"`
	RightObjects int        `json:"right_objects"`
	Paired       int        `json:"paired"`
	LeftOnly     int        `json:"left_only"`
	RightOnly    int        `json:"right_only"`
	// NotInSource is every object that is one-sided because the other document's
	// source cannot carry its class at all. It is separate from the two counts
	// above so a reader can see a boundary of the source type rather than a
	// population difference, and it is excluded from OutOfPopulation.
	NotInSource int `json:"not_in_source,omitempty"`
	// ByObjectType is the one-sided remainder per class, ordered by class. It is
	// always present, because "the package holds objects the closure does not" is
	// only actionable once you know which classes they are.
	ByObjectType []PopulationCount `json:"by_object_type,omitempty"`
	// LeftOnlyObjects and RightOnlyObjects list the out-of-population objects
	// themselves, when Options.IncludeOutOfPopulation is set and the populations
	// only intersect. Where the populations are the same these objects are
	// findings instead.
	LeftOnlyObjects  []designstate.Identity `json:"left_only_objects,omitempty"`
	RightOnlyObjects []designstate.Identity `json:"right_only_objects,omitempty"`
}

// Side describes one input and everything about it that limits the comparison.
type Side struct {
	Source      designstate.Source   `json:"source"`
	Subject     designstate.Identity `json:"subject"`
	Depth       designstate.Depth    `json:"depth"`
	Coverage    designstate.Coverage `json:"coverage"`
	ToolVersion string               `json:"tool_version,omitempty"`
	ObjectCount int                  `json:"object_count"`
	NodeCount   int                  `json:"node_count"`
}

// Result is the whole comparison.
type Result struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`

	Left  Side `json:"left"`
	Right Side `json:"right"`

	// Depth is the depth the comparison actually ran at, which is the weakest of
	// the requested depth and the two documents.
	Depth designstate.Depth `json:"depth"`
	// Lineage and Population are the caller's judgements, recorded so a stored
	// result states the assumptions it was produced under.
	Lineage     Lineage    `json:"lineage"`
	Population  Population `json:"population"`
	PairingRule string     `json:"pairing_rule"`

	// SubjectChanges are differences between what the two documents say they are
	// about. They are reported apart from the object findings because a subject
	// difference is a difference between two comparisons, not between two
	// objects.
	SubjectChanges []Change `json:"subject_changes"`

	PopulationReport PopulationReport `json:"population_report"`
	Summary          Summary          `json:"summary"`
	// Limits are everything that held the comparison back, in prose, including
	// every field family neither side could compare at all. A consumer that reads
	// nothing else should read this.
	Limits   []string  `json:"limits,omitempty"`
	Findings []Finding `json:"findings"`
}

// Compare compares two design-state documents.
//
// It validates both first and refuses rather than repairing: a stored state
// outlives the run that produced it, and a diff has no other way to tell a
// well-formed document from a plausible one.
//
// It also refuses an unstated Lineage or Population. Those two judgements change
// the answer, nothing in either document settles them, and a default would be an
// assumption nobody reads.
func Compare(left, right designstate.DesignState, options Options) (Result, error) {
	switch options.Lineage {
	case SameLineage, UnrelatedLineage:
	default:
		return Result{}, fmt.Errorf("lineage %q: state %s or %s. "+
			"An oi names the same object in both documents only within one repository lineage - a database and the "+
			"packages built from it - and nothing in either document settles that, so the engine will not assume it",
			options.Lineage, SameLineage, UnrelatedLineage)
	}
	switch options.Population {
	case SamePopulation, IntersectingPopulations:
	default:
		return Result{}, fmt.Errorf("population %q: state %s or %s. "+
			"Whether an object only one side holds was removed or was merely never in the other document's scope is a "+
			"fact about which two documents you chose, not about the design",
			options.Population, SamePopulation, IntersectingPopulations)
	}
	if err := designstate.Validate(left); err != nil {
		return Result{}, fmt.Errorf("left document: %w", err)
	}
	if err := designstate.Validate(right); err != nil {
		return Result{}, fmt.Errorf("right document: %w", err)
	}
	// The scope is the population, so it is checked before anything is compared.
	// Two documents of one scope compare normally; a scoped document against a
	// whole-application one, or against another scope, is refused rather than
	// reported as removals.
	if !left.Scope.Matches(right.Scope) {
		return Result{}, ScopeMismatchError{Left: left.Scope, Right: right.Scope}
	}

	// Normalizing is what makes the result a property of the two designs rather
	// than of the order the two producers happened to walk their sources in. It
	// runs on copies: a design state is passed by value but its collections are
	// not, and a comparison that reordered its caller's documents would be a side
	// effect nobody asked for in a function whose whole contract is that it has
	// none.
	left, right = normalizedCopy(left), normalizedCopy(right)

	requested := options.Depth
	if requested == "" {
		requested = designstate.DepthDetailed
	}
	depth := requested.Weaker(left.Depth).Weaker(right.Depth)

	result := Result{
		SchemaVersion:  SchemaVersion,
		Kind:           Kind,
		Left:           describeSide(left),
		Right:          describeSide(right),
		Depth:          depth,
		Lineage:        options.Lineage,
		Population:     options.Population,
		PairingRule:    PairingIdentityThenName,
		SubjectChanges: []Change{},
		Findings:       []Finding{},
	}
	if options.Lineage == UnrelatedLineage {
		result.PairingRule = PairingNameOnly
	}

	engine := &engine{left: left, right: right, depth: depth, options: options}
	engine.compareSubjects(&result)
	engine.run(&result)
	engine.limits(&result, requested)
	return result, nil
}

// normalizedCopy clones the collections Normalize sorts and then sorts the
// clone. Everything below those - a paragraph block, a run, a mapping - keeps
// body order and is never reordered, so it is shared rather than copied.
func normalizedCopy(state designstate.DesignState) designstate.DesignState {
	state.Availability = append([]designstate.FieldAvailability(nil), state.Availability...)

	nodes := append([]designstate.Node(nil), state.Nodes...)
	for index := range nodes {
		nodes[index].Properties = append([]designstate.Property(nil), nodes[index].Properties...)
		nodes[index].Availability = append([]designstate.FieldAvailability(nil), nodes[index].Availability...)
	}
	state.Nodes = nodes

	objects := append([]designstate.Object(nil), state.Objects...)
	for index := range objects {
		objects[index].Properties = append([]designstate.Property(nil), objects[index].Properties...)
		objects[index].Availability = append([]designstate.FieldAvailability(nil), objects[index].Availability...)
		objects[index].Contains = append([]designstate.Containment(nil), objects[index].Contains...)
		objects[index].Text = append([]designstate.TextBox(nil), objects[index].Text...)
	}
	state.Objects = objects

	designstate.Normalize(&state)
	return state
}

func describeSide(state designstate.DesignState) Side {
	return Side{
		Source:      state.Source,
		Subject:     state.Subject,
		Depth:       state.Depth,
		Coverage:    state.Coverage,
		ToolVersion: state.ToolVersion,
		ObjectCount: len(state.Objects),
		NodeCount:   len(state.Nodes),
	}
}
