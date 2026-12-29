package statediff

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// engine holds the two documents and everything derived once for the whole run.
type engine struct {
	left, right designstate.DesignState
	depth       designstate.Depth
	options     Options
	fields      []comparedField

	// position is resolved once at document scope, because "nodes" is a document
	// path and because whether hierarchy exists at all is a property of the pair
	// of documents rather than of one object.
	positionLeft, positionRight designstate.FieldAvailability
	positionComparable          bool
	// The node indexes behind the position comparison, built only where position
	// is comparable at all. See values.go.
	placementsLeft, placementsRight map[placementIndexKey][]string
	// The node paths behind Finding.Placements, built for each side that carries
	// hierarchy. They are read whatever the other side carries, because a
	// placement is a fact about one document and the comparison of positions is
	// a different question with its own gate above.
	placementPathsLeft, placementPathsRight map[placementIndexKey][]placementRef

	coverage map[string]*FieldCoverage

	// sharedVariables names variables that resolve uniquely to the same OI on
	// both sides of a same-lineage comparison. It is the only authority used to
	// collapse a library-qualified code reference to its local variable name.
	sharedVariables map[string]int64
	// variableTypesLeft and variableTypesRight are the element data type each
	// document states for a variable name, the member that decides how the
	// compiler spells a compared literal. See code.go.
	variableTypesLeft, variableTypesRight map[string]string

	// boundaryLeft and boundaryRight are the object classes each document
	// declares its own source cannot carry. They take objects out of the one-sided
	// remainder, so they are resolved once and kept for the limits that explain
	// every count they moved.
	boundaryLeft, boundaryRight map[string]designstate.ObjectTypeAvailability
}

// fieldOutcome is what one field comparison produced.
type fieldOutcome struct {
	field         comparedField
	comparable    bool
	changed       bool
	notInSource   bool
	changes       []Change
	notComparable NotComparableField
}

func (e *engine) run(result *Result) {
	e.fields = comparedFields(e.depth)
	e.coverage = map[string]*FieldCoverage{}
	e.indexSharedVariables()
	e.indexVariableTypes()
	e.resolvePosition()
	e.placementPathsLeft = indexPlacementPaths(e.left)
	e.placementPathsRight = indexPlacementPaths(e.right)

	pairs := e.pairObjects()
	summary := Summary{}
	findings := make([]Finding, 0, len(pairs.pairs))

	for _, item := range pairs.pairs {
		finding := e.comparePair(item)
		summary.Comparability.ComparedFields += finding.ComparedFields
		summary.Comparability.NotComparableFields += finding.NotComparableFields
		if finding.ComparedFields > 0 {
			summary.Comparability.ComparedObjects++
		} else {
			summary.Comparability.NotComparableObjects++
		}
		count(&summary, finding.Classification, 1)
		if finding.Classification == Unchanged && !e.options.IncludeUnchanged {
			continue
		}
		findings = append(findings, finding)
	}

	for _, group := range pairs.groups {
		finding := e.compareGroup(group)
		summary.NotComparable += len(group.left) + len(group.right)
		summary.Comparability.NotComparableObjects += len(group.left) + len(group.right)
		findings = append(findings, finding)
	}

	// A class one document's source cannot carry is outside that source's
	// boundary rather than part of the one-sided remainder. A package flattens a
	// design, so a repository's library components, per-colour named colours,
	// search keys and flow targets have no class in it at all, and counting each
	// one as left-only reports the package's boundary as the design's population.
	e.boundaryLeft = objectTypeBoundaries(e.left)
	e.boundaryRight = objectTypeBoundaries(e.right)
	leftSplit := splitBoundary(e.left.Objects, pairs.leftOnly, e.boundaryRight)
	rightSplit := splitBoundary(e.right.Objects, pairs.rightOnly, e.boundaryLeft)

	population := PopulationReport{
		Mode:         e.options.Population,
		LeftObjects:  len(e.left.Objects),
		RightObjects: len(e.right.Objects),
		Paired:       len(pairs.pairs),
		LeftOnly:     len(leftSplit.indices),
		RightOnly:    len(rightSplit.indices),
	}
	population.ByObjectType = populationByType(e.left, leftSplit, e.right, rightSplit)
	for _, row := range population.ByObjectType {
		population.NotInSource += row.NotInSource
	}

	switch e.options.Population {
	case SamePopulation:
		for _, index := range leftSplit.indices {
			finding := unpairedFinding(e.left.Objects[index], Removed, SideLeft)
			finding.Placements = e.placementsFor(&e.left.Objects[index].Identity, nil)
			findings = append(findings, finding)
			summary.Removed++
		}
		for _, index := range rightSplit.indices {
			finding := unpairedFinding(e.right.Objects[index], Added, SideRight)
			finding.Placements = e.placementsFor(nil, &e.right.Objects[index].Identity)
			findings = append(findings, finding)
			summary.Added++
		}
	default:
		summary.OutOfPopulation = population.LeftOnly + population.RightOnly
		if e.options.IncludeOutOfPopulation {
			for _, index := range leftSplit.indices {
				population.LeftOnlyObjects = append(population.LeftOnlyObjects, e.left.Objects[index].Identity)
			}
			for _, index := range rightSplit.indices {
				population.RightOnlyObjects = append(population.RightOnlyObjects, e.right.Objects[index].Identity)
			}
		}
	}

	summary.Comparability.Fields = e.coverageRows()
	summary.Comparability.ContractTotalFields =
		summary.Comparability.ComparedFields + summary.Comparability.NotComparableFields
	for _, row := range summary.Comparability.Fields {
		summary.Comparability.AchievableFields += row.Compared + row.NotComparable - row.NotInSource
	}
	summary.Comparability.FieldCoveragePercent = percent(
		summary.Comparability.ComparedFields,
		summary.Comparability.ContractTotalFields)
	summary.Comparability.AchievableFieldCoveragePercent = percent(
		summary.Comparability.ComparedFields,
		summary.Comparability.AchievableFields)
	summary.Comparability.ObjectCoveragePercent = percent(
		summary.Comparability.ComparedObjects,
		summary.Comparability.ComparedObjects+summary.Comparability.NotComparableObjects)
	summary.Verdict = verdictOf(summary, e.left.Source, e.right.Source, e.options.PackageArtifactPair)
	summary.Headline = headline(summary, population)

	sortFindings(findings)
	result.Findings = findings
	result.PopulationReport = population
	result.Summary = summary
}

// resolvePosition settles once whether position can be compared at all.
//
// It requires hierarchy on both sides: coverage that claims it and a "nodes"
// path neither document declares away. A package publishes no hierarchy and says
// so, so a repository-to-package diff reports position as not-comparable rather
// than as moved or as unchanged - which is the whole point, because "unchanged"
// there would assert that nothing moved in a comparison that never looked.
func (e *engine) resolvePosition() {
	e.positionLeft = e.left.FieldAvailability("nodes")
	e.positionRight = e.right.FieldAvailability("nodes")
	if !e.left.Coverage.Hierarchy() {
		e.positionLeft = designstate.FieldAvailability{
			Path: "nodes", State: designstate.NotInSource,
			Reason: "the document's coverage is " + string(e.left.Coverage) + ", which states no hierarchy",
		}
	}
	if !e.right.Coverage.Hierarchy() {
		e.positionRight = designstate.FieldAvailability{
			Path: "nodes", State: designstate.NotInSource,
			Reason: "the document's coverage is " + string(e.right.Coverage) + ", which states no hierarchy",
		}
	}
	e.positionComparable = e.positionLeft.State.Comparable() && e.positionRight.State.Comparable()
	// Indexing a document a comparison will never consult would be work done for
	// nothing, and a repository-to-package diff is exactly that case.
	if e.positionComparable {
		byID := e.options.Lineage == SameLineage
		e.placementsLeft = indexPlacements(e.left, byID)
		e.placementsRight = indexPlacements(e.right, byID)
	}
}

// comparePair compares one paired object, availability first, every time.
func (e *engine) comparePair(item pair) Finding {
	leftObject, rightObject := e.left.Objects[item.left], e.right.Objects[item.right]
	outcomes := e.compareObjects(leftObject, rightObject)

	finding := Finding{
		ObjectType: leftObject.Identity.ObjectType,
		Name:       rightObject.Identity.Name,
		OI:         firstOI(leftObject.Identity.OI, rightObject.Identity.OI),
		PairedBy:   item.by,
	}
	if leftObject.Identity.Name != rightObject.Identity.Name {
		finding.LeftName = leftObject.Identity.Name
	}
	finding.Placements = e.placementsFor(&leftObject.Identity, &rightObject.Identity)

	changedFamilies := map[family]bool{}
	for _, outcome := range outcomes {
		e.record(outcome)
		if !outcome.comparable {
			finding.NotComparableFields++
			if e.options.IncludeNotComparableFields {
				finding.NotComparable = append(finding.NotComparable, outcome.notComparable)
			}
			continue
		}
		finding.ComparedFields++
		if !outcome.changed {
			continue
		}
		changedFamilies[outcome.field.family] = true
		finding.Changes = append(finding.Changes, outcome.changes...)
	}
	finding.Classification = classify(finding.ComparedFields, changedFamilies)
	if finding.Classification == NotComparable {
		finding.Reason = fmt.Sprintf(
			"no field of this object could be compared: %d of them are declared unavailable by one document or both",
			finding.NotComparableFields)
	}
	return finding
}

// classify turns the field outcomes into one word.
//
// The precedence is the shared contract's order - not-comparable, moved,
// content, property - so that both source paths classify the same field
// outcomes without a source-specific re-derivation. Nothing is lost by
// the collapse: every differing field is in Changes whatever the classification
// says, including the position.
func classify(comparedFields int, changed map[family]bool) string {
	switch {
	case comparedFields == 0:
		return NotComparable
	case changed[familyPosition]:
		return Moved
	case changed[familyContent]:
		return ContentChanged
	case changed[familyProperty]:
		return PropertyChanged
	default:
		return Unchanged
	}
}

// compareObjects walks the field set for one pair.
func (e *engine) compareObjects(leftObject, rightObject designstate.Object) []fieldOutcome {
	// The text box grouping is settled before any wording is read. Where either
	// document declares the box ordinal unavailable the boxes are not comparable
	// and the flat run sequence is, so the comparison is of the wording rather
	// than of how the wording was packed. The same applies when both documents
	// carry an ordinal but the ordinals differ: the difference belongs to
	// text[].order, and grouping the runs would report that one boundary mismatch
	// again as a difference in every run property.
	grouped := e.left.ObjectFieldAvailability(leftObject, textBoxOrderPath).State.Comparable() &&
		e.right.ObjectFieldAvailability(rightObject, textBoxOrderPath).State.Comparable()
	if grouped && encodeValue(wordingValue(leftObject, textBoxOrderPath, false)) !=
		encodeValue(wordingValue(rightObject, textBoxOrderPath, false)) {
		grouped = false
	}

	// Whether the two code bodies state different origins is settled before the
	// walk rather than during it, so that no field's outcome depends on where it
	// happens to sit in the field order.
	originsDiffer := e.codeOriginsDiffer(leftObject, rightObject)

	outcomes := make([]fieldOutcome, 0, len(e.fields))
	// The wording leaves are resolved here with every other field and compared
	// afterwards, stream by stream, because the unit of comparison is the run
	// and not the leaf: see wording.go. wordingLeaves records, per stream, which
	// leaves both sides can compare, and deferred remembers where each leaf's
	// outcome sits so the stream comparison can fill it in.
	wordingLeaves := map[string]map[string]bool{}
	deferred := map[string]int{}
	for _, field := range e.fields {
		outcome := fieldOutcome{field: field}
		leftState, rightState := e.resolve(field, leftObject, rightObject)
		outcome.notInSource = leftState.State == designstate.NotInSource || rightState.State == designstate.NotInSource
		if !leftState.State.Comparable() || !rightState.State.Comparable() {
			outcome.notComparable = notComparableField(field.path, leftState, rightState)
			outcomes = append(outcomes, outcome)
			continue
		}
		// Two bodies of different origins are not comparable as text. A
		// reconstructed body and an authored one can differ in whitespace and in
		// the shape of an expression without differing in meaning, so reporting
		// the difference would report something nobody can act on - and the
		// difference that can be acted on is already reported as code.origin.
		if originsDiffer && (field.path == "code.text" || field.path == "code.arguments") {
			outcome.notComparable = NotComparableField{
				Field: field.path, Side: SideComparison,
				LeftState: leftState.State, RightState: rightState.State,
				Reason: "the two bodies state different origins, so one is authored source and the other a reconstruction of a compiled form; the difference is reported as code.origin",
			}
			outcomes = append(outcomes, outcome)
			continue
		}
		outcome.comparable = true
		if stream, leaf, isWording := streamOf(field.path); isWording && field.path != textBoxOrderPath {
			if wordingLeaves[stream.root] == nil {
				wordingLeaves[stream.root] = map[string]bool{}
			}
			wordingLeaves[stream.root][leaf] = true
			deferred[field.path] = len(outcomes)
			outcomes = append(outcomes, outcome)
			continue
		}
		outcome.changes = e.compareOne(field, leftObject, rightObject, grouped)
		outcome.changed = len(outcome.changes) > 0
		outcomes = append(outcomes, outcome)
		if field.path == "data_file.mappings" && attributesOnOneSide(leftObject.DataFile, rightObject.DataFile) {
			outcomes = append(outcomes, attributesNotCompared(leftState, rightState))
		}
	}
	for _, stream := range wordingStreams {
		comparable := wordingLeaves[stream.root]
		if len(comparable) == 0 {
			continue
		}
		// The composed stream is never grouped: both producers publish the
		// composition as one box, so there is no boundary to keep. Either side
		// declaring a stream partial makes both sides' literal runs compare
		// without their whitespace, because the declaration is the one
		// machine-readable statement that one source's wording carries no word
		// boundaries; on the composed stream it also states which runs carry no
		// position. See wording.go.
		partial := partialSides{
			left:  e.left.ObjectFieldAvailability(leftObject, stream.root).State == designstate.Partial,
			right: e.right.ObjectFieldAvailability(rightObject, stream.root).State == designstate.Partial,
		}
		result := e.compareWording(stream, leftObject, rightObject, comparable,
			grouped && stream.root == designstate.PathText, partial)
		for leaf := range comparable {
			index := deferred[stream.root+"[]."+leaf]
			outcomes[index].changed = result.changedLeaves[leaf]
		}
		// Each change is carried by the first leaf it reports for whose outcome
		// changed - the leaf it is named for where that one did, else one of the
		// attributes it folds - so that a change is never attached to an outcome
		// the finding will not read.
		for _, change := range result.changes {
			for _, path := range append([]string{change.Field}, change.Fields...) {
				carrier, ok := deferred[path]
				if ok && outcomes[carrier].changed {
					outcomes[carrier].changes = append(outcomes[carrier].changes, change)
					break
				}
			}
		}
	}
	return outcomes
}

// codeOriginsDiffer reports whether the two objects state different code
// origins, which is what makes their bodies uncomparable as text. An origin
// either document declares away settles nothing, so the bodies stay comparable
// and the declaration is reported where it belongs.
func (e *engine) codeOriginsDiffer(leftObject, rightObject designstate.Object) bool {
	if !e.depth.Detailed() || leftObject.Code == nil || rightObject.Code == nil {
		// One side carrying no body at all is a difference rather than a
		// disagreement about representation, and the fields report it as one.
		return false
	}
	if !e.left.ObjectFieldAvailability(leftObject, "code.origin").State.Comparable() ||
		!e.right.ObjectFieldAvailability(rightObject, "code.origin").State.Comparable() {
		return false
	}
	return leftObject.Code.Origin != rightObject.Code.Origin
}

// resolve is the central rule: an object-relative path on both sides, own scope
// first and the document second, and both unavailable states meaning
// not-comparable.
func (e *engine) resolve(field comparedField, leftObject, rightObject designstate.Object) (
	designstate.FieldAvailability, designstate.FieldAvailability) {

	if field.documentScope {
		return e.positionLeft, e.positionRight
	}
	return e.left.ObjectFieldAvailability(leftObject, field.availabilityPath),
		e.right.ObjectFieldAvailability(rightObject, field.availabilityPath)
}

// compareOne compares one comparable field and returns its changes, which is
// empty when the two agree.
func (e *engine) compareOne(field comparedField, leftObject, rightObject designstate.Object, grouped bool) []Change {
	switch {
	case field.path == positionField:
		leftKeys := placementKeys(e.placementsLeft, leftObject.Identity)
		rightKeys := placementKeys(e.placementsRight, rightObject.Identity)
		if encodeValue(leftKeys) == encodeValue(rightKeys) {
			return nil
		}
		return []Change{{Field: positionField, Left: leftKeys, Right: rightKeys}}
	case field.path == "properties":
		return compareProperties(leftObject, rightObject)
	case field.path == "code.text":
		if e.codeTextsEquivalent(leftObject, rightObject) {
			return nil
		}
		return e.changeIfDifferent(field.path, objectValue(leftObject, field.path), objectValue(rightObject, field.path))
	case field.path == "data_file.mappings":
		left, right := mappingsAtOneFidelity(leftObject.DataFile, rightObject.DataFile)
		return e.changeIfDifferent(field.path, left, right)
	case field.path == textBoxOrderPath:
		return e.changeIfDifferent(field.path, wordingValue(leftObject, field.path, grouped),
			wordingValue(rightObject, field.path, grouped))
	default:
		return e.changeIfDifferent(field.path, objectValue(leftObject, field.path), objectValue(rightObject, field.path))
	}
}

// mappingsAtOneFidelity returns the mappings of both files. A document written
// before the attribute of a mapping was read, or by a package reader that could
// not read it, names no attribute at all. Its mappings then compare without one,
// because the other side's attributes are not a change of the design.
func mappingsAtOneFidelity(left, right *designstate.DataFile) (any, any) {
	if !attributesOnOneSide(left, right) {
		return mappingsValue(left), mappingsValue(right)
	}
	return withoutAttributes(left.Mappings), withoutAttributes(right.Mappings)
}

// attributesOnOneSide reports whether both files hold mappings and only one of
// them names an attribute anywhere.
func attributesOnOneSide(left, right *designstate.DataFile) bool {
	return left != nil && right != nil && len(left.Mappings) > 0 && len(right.Mappings) > 0 &&
		namesAttribute(left.Mappings) != namesAttribute(right.Mappings)
}

// attributesNotCompared is the outcome that says so. Without it a pair whose
// mappings agree in everything else would count as complete agreement.
func attributesNotCompared(left, right designstate.FieldAvailability) fieldOutcome {
	return fieldOutcome{
		field: comparedField{path: designstate.PathDataFileMappingAttribute},
		notComparable: NotComparableField{
			Field: designstate.PathDataFileMappingAttribute, Side: SideComparison,
			LeftState: left.State, RightState: right.State,
			Reason: "only one document names an XML attribute in the mappings of this file, so the mappings were compared without their attributes",
		},
	}
}

func mappingsValue(file *designstate.DataFile) any {
	return objectValue(designstate.Object{DataFile: file}, "data_file.mappings")
}

func namesAttribute(mappings []designstate.DataFileMapping) bool {
	return slices.ContainsFunc(mappings, func(mapping designstate.DataFileMapping) bool { return mapping.Attribute != "" })
}

func withoutAttributes(mappings []designstate.DataFileMapping) []designstate.DataFileMapping {
	stripped := slices.Clone(mappings)
	for index := range stripped {
		stripped[index].Attribute = ""
	}
	return stripped
}

// changeIfDifferent compares by the reduced key and reports the documents' own
// values, so a reference whose target did not change is not a difference and a
// consumer still sees both spellings of one that did.
//
// A list of records is reported as a Delta rather than as two whole lists, with
// the whole lists beside it only where Options.IncludeFullValues asked; a
// scalar, a body, and a short list of scalars are reported whole.
func (e *engine) changeIfDifferent(field string, left, right any) []Change {
	byID := e.refMode(left, right)
	if e.compareKey(left, byID) == e.compareKey(right, byID) {
		return nil
	}
	if recordList(left) || recordList(right) {
		delta := e.entriesDelta(left, right, byID)
		change := Change{Field: field, Delta: &delta}
		if e.options.IncludeFullValues {
			change.Left, change.Right = left, right
		}
		return []Change{change}
	}
	return []Change{{Field: field, Left: left, Right: right}}
}

// compareProperties compares the properties both objects carry under one name.
//
// Properties are an open name-value bag precisely because the set differs by
// object type and neither source enumerates it exhaustively, which the contract
// states. A name only one side carries is therefore not evidence that the other
// side's object lacks it, and intersecting is the only reading the contract
// supports. The changes are reported per name, which is finer than the path the
// availability was resolved at, so a reader sees which property moved rather
// than that some property did.
func compareProperties(leftObject, rightObject designstate.Object) []Change {
	byName := make(map[string]string, len(leftObject.Properties))
	for _, property := range leftObject.Properties {
		byName[property.Name] = property.Value
	}
	var changes []Change
	for _, property := range rightObject.Properties {
		value, shared := byName[property.Name]
		if !shared || value == property.Value {
			continue
		}
		changes = append(changes, Change{Field: "properties." + property.Name, Left: value, Right: property.Value})
	}
	sort.SliceStable(changes, func(first, second int) bool {
		return changes[first].Field < changes[second].Field
	})
	return changes
}

// identical reports whether two objects agree on everything comparable, and how
// many fields that was. It is what lets a duplicate-name group cancel.
func (e *engine) identical(leftIndex, rightIndex int) (bool, int) {
	outcomes := e.compareObjects(e.left.Objects[leftIndex], e.right.Objects[rightIndex])
	compared := 0
	for _, outcome := range outcomes {
		if !outcome.comparable {
			continue
		}
		if outcome.changed {
			return false, compared
		}
		compared++
	}
	return true, compared
}

// compareGroup describes a duplicate group no pairing can resolve, as one
// finding for the whole group.
//
// Emitting one row per object would say the same thing repeatedly and still
// answer nothing. What can be stated without a pairing is stated instead: equal
// counts prove that nothing in the group was added or removed, and a field whose
// distinct values differ between the sides differs under every possible pairing,
// so it is named.
func (e *engine) compareGroup(group ambiguousGroup) Finding {
	finding := Finding{
		Classification: NotComparable,
		ObjectType:     group.objectType,
		Name:           group.name,
		Side:           SideBoth,
		LeftCount:      len(group.left),
		RightCount:     len(group.right),
	}
	if len(group.left) == len(group.right) {
		finding.Reason = fmt.Sprintf(
			"%d objects on each side share this object type and name and none of them match; the counts prove that none was added or removed, but the object-to-object mapping is not provable",
			len(group.left))
	} else {
		finding.Reason = fmt.Sprintf(
			"%d left and %d right objects share this object type and name and none of them match, so no pairing is provable",
			len(group.left), len(group.right))
	}

	for _, field := range e.fields {
		if field.path == positionField || field.path == "properties" {
			continue
		}
		leftRaw, leftComparable := e.groupValues(e.left, group.left, field)
		rightRaw, rightComparable := e.groupValues(e.right, group.right, field)
		if !leftComparable || !rightComparable {
			continue
		}
		// The reference mode is settled across the whole group, not per value, so
		// the two sides are keyed by the same member.
		byID := e.options.Lineage == SameLineage && allNumbered(leftRaw) && allNumbered(rightRaw)
		leftValues, rightValues := e.distinct(leftRaw, byID), e.distinct(rightRaw, byID)
		if encodedSet(leftValues) == encodedSet(rightValues) {
			continue
		}
		finding.ChangedFields = append(finding.ChangedFields, field.path)
		if len(leftValues) == 1 && len(rightValues) == 1 {
			finding.Changes = append(finding.Changes, Change{
				Field: field.path, Left: leftValues[0].value, Right: rightValues[0].value,
			})
		}
	}
	return finding
}

type distinctValue struct {
	encoded string
	value   any
}

// encodedSet renders a group's distinct values as one comparable key. The
// distinct values are compared by their encodings rather than as structs,
// because a struct of unexported members encodes to nothing and would make every
// group look alike.
func encodedSet(values []distinctValue) string {
	encodings := make([]string, 0, len(values))
	for _, value := range values {
		encodings = append(encodings, value.encoded)
	}
	return encodeValue(encodings)
}

// groupValues collects one field's values across a group, and reports whether
// every object in the group could state it. A group where one object declares
// the field away has no single answer, so the field is left out rather than
// compared against a partial set.
func (e *engine) groupValues(state designstate.DesignState, indexes []int, field comparedField) ([]any, bool) {
	values := make([]any, 0, len(indexes))
	for _, index := range indexes {
		object := state.Objects[index]
		if !state.ObjectFieldAvailability(object, field.availabilityPath).State.Comparable() {
			return nil, false
		}
		if isWordingPath(field.path) {
			values = append(values, wordingValue(object, field.path, false))
			continue
		}
		values = append(values, objectValue(object, field.path))
	}
	return values, true
}

// distinct keys a group's values and collapses the repeats, so a field the whole
// group agrees on is one value however many objects hold it.
func (e *engine) distinct(values []any, byID bool) []distinctValue {
	seen := map[string]struct{}{}
	var out []distinctValue
	for _, value := range values {
		encoded := e.compareKey(value, byID)
		if _, repeated := seen[encoded]; repeated {
			continue
		}
		seen[encoded] = struct{}{}
		out = append(out, distinctValue{encoded: encoded, value: value})
	}
	sort.SliceStable(out, func(first, second int) bool { return out[first].encoded < out[second].encoded })
	return out
}

func allNumbered(values []any) bool {
	for _, value := range values {
		if !allRefsNumbered(value) {
			return false
		}
	}
	return true
}

func unpairedFinding(object designstate.Object, classification, side string) Finding {
	return Finding{
		Classification: classification,
		ObjectType:     object.Identity.ObjectType,
		Name:           object.Identity.Name,
		OI:             object.Identity.OI,
		Side:           side,
	}
}

// notComparableField records which document refused the field and why.
func notComparableField(path string, left, right designstate.FieldAvailability) NotComparableField {
	entry := NotComparableField{
		Field: path, LeftState: left.State, RightState: right.State,
	}
	switch {
	case !left.State.Comparable() && !right.State.Comparable():
		entry.Side = SideBoth
		entry.Reason = left.Reason
	case !left.State.Comparable():
		entry.Side = SideLeft
		entry.Reason = left.Reason
	default:
		entry.Side = SideRight
		entry.Reason = right.Reason
	}
	return entry
}

// record accumulates one field outcome into the per-path coverage table.
func (e *engine) record(outcome fieldOutcome) {
	row, ok := e.coverage[outcome.field.path]
	if !ok {
		row = &FieldCoverage{Field: outcome.field.path}
		e.coverage[outcome.field.path] = row
	}
	if outcome.comparable {
		row.Compared++
		if outcome.changed {
			row.Changed++
		}
		return
	}
	row.NotComparable++
	if outcome.notInSource {
		row.NotInSource++
	}
	switch outcome.notComparable.Side {
	case SideLeft:
		row.NotComparableLeft++
	case SideRight:
		row.NotComparableRight++
	case SideComparison:
		row.NotComparableByRule++
	default:
		row.NotComparableBoth++
	}
	if row.Reason == "" {
		row.Reason = outcome.notComparable.Reason
	}
}

func (e *engine) coverageRows() []FieldCoverage {
	rows := make([]FieldCoverage, 0, len(e.coverage))
	for _, row := range e.coverage {
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(first, second int) bool { return rows[first].Field < rows[second].Field })
	return rows
}

func count(summary *Summary, classification string, by int) {
	switch classification {
	case Added:
		summary.Added += by
	case Removed:
		summary.Removed += by
	case Moved:
		summary.Moved += by
	case PropertyChanged:
		summary.PropertyChanged += by
	case ContentChanged:
		summary.ContentChanged += by
	case Unchanged:
		summary.Unchanged += by
	case NotComparable:
		summary.NotComparable += by
	}
}

// boundarySplit is one document's one-sided remainder after the classes the
// other document's source cannot carry are taken out of it.
type boundarySplit struct {
	// indices are the objects that stay one-sided.
	indices []int
	// counts is how many objects of each declared class were taken out.
	counts map[string]int
}

// objectTypeBoundaries resolves the object classes a document declares its own
// source cannot carry.
//
// A declaration is honoured only where the document's own population does not
// contradict it: a document that holds an object of a class it calls absent has
// proved the class reachable in its source, and trusting the declaration over its
// own objects would take those objects out of the comparison. Only not-in-source
// counts, because that is the state that says the source type cannot carry the
// class; a not-decoded class is a gap in this build and stays out of population.
func objectTypeBoundaries(state designstate.DesignState) map[string]designstate.ObjectTypeAvailability {
	if len(state.ObjectTypeAvailability) == 0 {
		return nil
	}
	held := make(map[string]struct{}, len(state.Objects))
	for _, object := range state.Objects {
		held[object.Identity.ObjectType] = struct{}{}
	}
	boundaries := make(map[string]designstate.ObjectTypeAvailability, len(state.ObjectTypeAvailability))
	for _, entry := range state.ObjectTypeAvailability {
		if entry.State != designstate.NotInSource {
			continue
		}
		if _, ok := held[entry.ObjectType]; ok {
			continue
		}
		boundaries[entry.ObjectType] = entry
	}
	return boundaries
}

// splitBoundary divides one side's one-sided remainder by the other document's
// declared boundary. An object whose class the other source cannot carry is not a
// remainder of the population; it is outside that source's boundary.
func splitBoundary(objects []designstate.Object, indices []int,
	declared map[string]designstate.ObjectTypeAvailability) boundarySplit {

	if len(declared) == 0 {
		return boundarySplit{indices: indices}
	}
	split := boundarySplit{indices: make([]int, 0, len(indices))}
	for _, index := range indices {
		entry, ok := declared[objects[index].Identity.ObjectType]
		if !ok {
			split.indices = append(split.indices, index)
			continue
		}
		if split.counts == nil {
			split.counts = map[string]int{}
		}
		split.counts[entry.ObjectType]++
	}
	return split
}

func populationByType(left designstate.DesignState, leftSplit boundarySplit,
	right designstate.DesignState, rightSplit boundarySplit) []PopulationCount {

	counts := map[string]*PopulationCount{}
	get := func(objectType string) *PopulationCount {
		row, ok := counts[objectType]
		if !ok {
			row = &PopulationCount{ObjectType: objectType}
			counts[objectType] = row
		}
		return row
	}
	for _, index := range leftSplit.indices {
		get(left.Objects[index].Identity.ObjectType).LeftOnly++
	}
	for _, index := range rightSplit.indices {
		get(right.Objects[index].Identity.ObjectType).RightOnly++
	}
	for objectType, count := range leftSplit.counts {
		get(objectType).NotInSource += count
	}
	for objectType, count := range rightSplit.counts {
		get(objectType).NotInSource += count
	}
	rows := make([]PopulationCount, 0, len(counts))
	for _, row := range counts {
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(first, second int) bool { return rows[first].ObjectType < rows[second].ObjectType })
	return rows
}

// sortFindings imposes one total order, so the same pair of documents always
// produces byte-identical output. It is the contract's own object order - type,
// then name, then oi - with the classification and side as tiebreaks, so a diff
// reads in the same sequence as the documents it came from.
func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(first, second int) bool {
		left, right := findings[first], findings[second]
		if left.ObjectType != right.ObjectType {
			return left.ObjectType < right.ObjectType
		}
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		if left.OI != right.OI {
			return left.OI < right.OI
		}
		if left.Classification != right.Classification {
			return left.Classification < right.Classification
		}
		return left.Side < right.Side
	})
}

func firstOI(values ...int64) int64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

// percent rounds half up to the nearest whole percent, except at the two ends, where
// rounding would say something the numbers do not.
//
// A coverage of 100 means every field was compared and a coverage of 0 means
// none was, and both are read that way: "100% of the achievable fields" is the
// sentence that lets a reader stop worrying about what was left out. Ordinary
// rounding breaks that promise exactly where it costs most - a result just under
// the whole would print as 100% while some comparisons never happened - so a
// result short of the whole reports 99 and a result above nothing reports 1.
func percent(part, whole int) int {
	if whole <= 0 {
		return 0
	}
	rounded := (part*200 + whole) / (whole * 2)
	if rounded >= 100 && part < whole {
		return 99
	}
	if rounded <= 0 && part > 0 {
		return 1
	}
	return rounded
}

func isWordingPath(path string) bool {
	return strings.HasPrefix(path, designstate.PathText) ||
		strings.HasPrefix(path, designstate.PathComposedText)
}
