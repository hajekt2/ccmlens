package statediff

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Saying how much of the comparison was possible, in three places that a
// consumer cannot all miss.
//
// This is a correctness requirement rather than presentation. Most fields
// are declared away by the repository side - code, data_file, last_edit, and
// every variable setting but three - so a real cross-source run classifies most
// fields not-comparable. That is the honest answer, and it creates one specific
// way to be badly wrong: reporting a comparison that never happened as agreement.
//
// So the same fact is stated three ways, at three levels of effort:
//
//  1. Verdict, for a consumer that reads one member. It distinguishes "nothing
//     differed" from "nothing differed among the fields that could be compared",
//     and neither of the two can be spelled as the other.
//  2. Headline, for a consumer that prints the summary. It carries the coverage
//     in the same sentence as the change counts, so a renderer cannot print the
//     changes without printing what fraction they are of.
//  3. Comparability.Fields and Limits, for a consumer that wants to act. They
//     say which field families were never compared, on how many objects, and in
//     whose words.

// verdictOf collapses the summary into the one answer that cannot be misread.
//
// A not-in-source field remains outside the achievable denominator, but an
// entire field family that the comparison never observed still prevents
// agreement between distinct artifacts. Exact package byte identity overrides
// the decoded verdict only when the caller confirms both inputs are package files
// or saved reports.
func verdictOf(summary Summary, left, right designstate.Source, packageArtifactPair bool) Verdict {
	switch {
	case packageArtifactPair && summary.Comparability.ComparedFields > 0 && samePackageArtifact(left, right):
		return VerdictNoDifferences
	case summary.Comparability.ComparedFields == 0:
		return VerdictNothingComparable
	case summary.Changed():
		return VerdictDifferencesFound
	case summary.Comparability.AchievableFields > summary.Comparability.ComparedFields ||
		summary.NotComparable > 0 ||
		(entireFieldFamilyUnobserved(summary.Comparability.Fields) && !samePackageArtifact(left, right)):
		return VerdictNoDifferencesAmongComparable
	default:
		return VerdictNoDifferences
	}
}

func entireFieldFamilyUnobserved(fields []FieldCoverage) bool {
	for _, field := range fields {
		if field.Compared == 0 && field.NotComparable > 0 {
			return true
		}
	}
	return false
}

func samePackageArtifact(left, right designstate.Source) bool {
	return left.Type == designstate.SourcePackage &&
		right.Type == designstate.SourcePackage &&
		left.SHA256 == right.SHA256 &&
		validSHA256(left.SHA256) && validSHA256(right.SHA256)
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// headline states the population, the changes, and the coverage in one sentence.
//
// The coverage clause is not optional and is never dropped when it is complete,
// because a sentence that carries it only sometimes teaches a reader to stop
// looking for it.
func headline(summary Summary, population PopulationReport) string {
	var parts []string

	paired := fmt.Sprintf("paired %d of %d left and %d right objects",
		population.Paired, population.LeftObjects, population.RightObjects)
	if summary.OutOfPopulation > 0 {
		paired += fmt.Sprintf(", with %d outside the other document's population", summary.OutOfPopulation)
	}
	if population.NotInSource > 0 {
		paired += fmt.Sprintf(", and %d of a class the other document's source cannot carry", population.NotInSource)
	}
	parts = append(parts, paired)

	changes := changeClause(summary)
	parts = append(parts, changes)

	coverage := fmt.Sprintf("%d of %d achievable field comparisons were possible (%d%%); %d of %d contract field comparisons were possible (%d%%)",
		summary.Comparability.ComparedFields,
		summary.Comparability.AchievableFields,
		summary.Comparability.AchievableFieldCoveragePercent,
		summary.Comparability.ComparedFields,
		summary.Comparability.ContractTotalFields,
		summary.Comparability.FieldCoveragePercent)
	switch summary.Verdict {
	case VerdictNothingComparable:
		coverage += ", so this result says nothing about the design"
	case VerdictNoDifferencesAmongComparable:
		coverage += ", so this is agreement about that fraction and not about the design"
	}
	parts = append(parts, coverage)

	return strings.Join(parts, "; ") + "."
}

func changeClause(summary Summary) string {
	var counted []string
	for _, item := range []struct {
		count int
		label string
	}{
		{summary.Added, "added"},
		{summary.Removed, "removed"},
		{summary.Moved, "moved"},
		{summary.ContentChanged, "content-changed"},
		{summary.PropertyChanged, "property-changed"},
	} {
		if item.count > 0 {
			counted = append(counted, fmt.Sprintf("%d %s", item.count, item.label))
		}
	}
	if len(counted) == 0 {
		return fmt.Sprintf("no differences among %d unchanged and %d not-comparable objects",
			summary.Unchanged, summary.NotComparable)
	}
	return strings.Join(counted, ", ") +
		fmt.Sprintf(", against %d unchanged and %d not-comparable objects", summary.Unchanged, summary.NotComparable)
}

// limits records everything that held the comparison back, in prose.
//
// It records the same honest limits the unified contract requires: a field family neither
// side could compare at all is named here, with the count and the declaring
// document's own words. A consumer that reads nothing but this list still learns
// that its diff never looked at any code body.
func (e *engine) limits(result *Result, requested designstate.Depth) {
	var reasons []string

	// A depth the documents forced down is a limit on the comparison, not a
	// silent downgrade: the caller asked for content to be compared and it was
	// not. The reason names no side, because a document at standard depth may be
	// the cause or may merely match a shallower partner, and each side's own
	// depth is already reported.
	if requested.Detailed() && !result.Depth.Detailed() {
		reasons = append(reasons,
			"a detailed comparison was requested and ran at standard depth, because at least one document carries no code and no wording")
	}
	if e.options.Lineage == UnrelatedLineage {
		reasons = append(reasons,
			"the two documents were declared unrelated lineages, so object ids were not used to pair and a renamed object reads as one removal and one addition")
	}
	// One structural property that takes down several contract paths is stated
	// once, before anything else it explains. Where it does not apply, position
	// keeps its own line.
	grouped := e.structuralGap(result, &reasons)
	if !e.positionComparable && !grouped["position"] {
		reasons = append(reasons, "position is not comparable: "+positionReason(e.positionLeft, e.positionRight))
	}
	if e.options.Population == IntersectingPopulations && result.Summary.OutOfPopulation > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%d objects are held by one document and not the other and were counted as out of population rather than as added or removed, because the two documents were declared to scope different populations",
			result.Summary.OutOfPopulation))
	}
	// A boundary is a class, not a field: it explains why a whole class of the
	// design is one-sided, so it is stated once per class with the declaring
	// document's own words rather than once per object.
	for _, row := range result.PopulationReport.ByObjectType {
		if row.NotInSource == 0 {
			continue
		}
		line := fmt.Sprintf("%d %s objects are outside the other document's source boundary, which declares the class not-in-source",
			row.NotInSource, row.ObjectType)
		if reason := e.boundaryReason(row.ObjectType); reason != "" {
			line += ": " + reason
		}
		reasons = append(reasons, line)
	}

	var outside []string
	for _, row := range result.Summary.Comparability.Fields {
		if row.NotInSource == 0 {
			continue
		}
		if row.NotInSource == row.NotComparable {
			outside = append(outside, row.Field)
			continue
		}
		outside = append(outside, fmt.Sprintf("%s (%d of %d field comparisons)",
			row.Field, row.NotInSource, row.NotComparable))
	}
	if len(outside) > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%s are outside the achievable ceiling where a participating source declares them not-in-source; this pairing cannot compare those field instances",
			strings.Join(outside, ", ")))
	}

	// The field families nobody could compare. This is the one that matters most
	// on a cross-source run.
	for _, row := range result.Summary.Comparability.Fields {
		if row.Compared > 0 || row.NotComparable == 0 {
			continue
		}
		if grouped[row.Field] {
			continue
		}
		line := fmt.Sprintf("%s was compared on none of %d objects", row.Field, row.NotComparable)
		switch {
		case row.NotComparableBoth == row.NotComparable:
			line += ", declared unavailable by both documents"
		case row.NotComparableLeft == row.NotComparable:
			line += ", declared unavailable by the left document"
		case row.NotComparableRight == row.NotComparable:
			line += ", declared unavailable by the right document"
		}
		if row.Reason != "" {
			line += ": " + row.Reason
		}
		reasons = append(reasons, line)
	}

	if objects := result.Summary.Comparability.NotComparableObjects; objects > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"%d objects had no comparable field at all, so nothing is known about whether they changed", objects))
	}
	for _, finding := range result.Findings {
		if finding.Classification == NotComparable && finding.LeftCount+finding.RightCount > 0 {
			reasons = append(reasons, fmt.Sprintf("%s %q: %s", finding.ObjectType, finding.Name, finding.Reason))
		}
	}
	result.Limits = reasons
}

// boundaryReason reports the declaring document's own words for one class it
// cannot carry, so a limit line names the cause rather than the count alone.
func (e *engine) boundaryReason(objectType string) string {
	if entry, ok := e.boundaryRight[objectType]; ok {
		return entry.Reason
	}
	if entry, ok := e.boundaryLeft[objectType]; ok {
		return entry.Reason
	}
	return ""
}

func positionReason(left, right designstate.FieldAvailability) string {
	switch {
	case !left.State.Comparable() && !right.State.Comparable():
		return "neither document carries a comparable hierarchy (" + left.Reason + ")"
	case !left.State.Comparable():
		return "the left document carries no comparable hierarchy (" + left.Reason + ")"
	case !right.State.Comparable():
		return "the right document carries no comparable hierarchy (" + right.Reason + ")"
	default:
		return "no reason recorded"
	}
}

// compareSubjects compares what the two documents say they are about.
//
// It is reported apart from the object findings because a subject difference is
// a difference between two comparisons rather than between two objects: a
// package document whose overview names no application reports the package file
// as its subject, and comparing that with an application would report a change
// that is a property of the reader.
func (e *engine) compareSubjects(result *Result) {
	left, right := e.left.Subject, e.right.Subject
	if left.ObjectType != right.ObjectType {
		result.SubjectChanges = append(result.SubjectChanges, Change{
			Field: "subject.object_type", Left: left.ObjectType, Right: right.ObjectType,
		})
		return
	}
	for _, member := range []struct {
		path        string
		left, right any
	}{
		{"subject.name", left.Name, right.Name},
		{"subject.oi", left.OI, right.OI},
		{"subject.version", left.Version, right.Version},
	} {
		// An OI names the same object in both documents only within one
		// repository lineage. Across unrelated ones the two subjects are numbered
		// independently, so comparing the numbers reports a difference that is a
		// property of the two OI spaces rather than of the two designs - the same
		// rule the pairing and the placement keys already apply, applied to the
		// one identity that is not an object.
		if member.path == "subject.oi" && e.options.Lineage != SameLineage {
			continue
		}
		if !e.left.FieldAvailability(member.path).State.Comparable() ||
			!e.right.FieldAvailability(member.path).State.Comparable() {
			continue
		}
		result.SubjectChanges = append(result.SubjectChanges, e.changeIfDifferent(member.path, member.left, member.right)...)
	}
}

// hierarchyPaths are the three contract paths that exist only where a document
// carries object-to-object edges. They are listed together because they are
// three expressions of one structural property, not three independent fields.
var hierarchyPaths = []string{"position", "owner", "contains"}

// structuralGap reports one underlying limitation once instead of reporting
// each contract path it takes down.
//
// A package publishes no object-to-object edge at all. Its document says so
// three times, because the contract has three paths that need one: position
// needs nodes, owner needs a parent rather than the user name the catalog row
// holds, and contains needs a child list no package has been found to write. A
// reader met three limit lines and had to work out for themselves that they
// were one fact, described as if they were three problems.
// Those fields remain visible in the contract-total denominator. The achievable
// denominator separately excludes only the rows where a participating source
// declares not-in-source, while undecoded and not-stated rows remain real gaps.
//
// The grouping is evidence-driven rather than asserted. It fires only where a
// document actually declares nodes unavailable - which is what makes hierarchy
// the common cause - and only for paths that were wholly uncomparable. Anything
// else falls through to the per-family lines below, so a repository-to-
// repository run, where these three fail for unrelated reasons, is unaffected.
func (e *engine) structuralGap(result *Result, reasons *[]string) map[string]bool {
	if e.positionComparable {
		return nil
	}
	var clause string
	switch {
	case !e.positionLeft.State.Comparable() && !e.positionRight.State.Comparable():
		clause = "Neither document carries object-to-object edges"
	case !e.positionLeft.State.Comparable():
		clause = "The left document carries no object-to-object edges"
	default:
		clause = "The right document carries no object-to-object edges"
	}

	group := map[string]bool{}
	var counted int
	for _, path := range hierarchyPaths {
		for _, row := range result.Summary.Comparability.Fields {
			if row.Field != path || row.Compared > 0 || row.NotComparable == 0 {
				continue
			}
			group[path] = true
			counted += row.NotComparable
		}
	}
	// One path grouped with itself is not a group, and saying so would only add
	// a layer of prose over the line that already exists.
	if len(group) < 2 {
		return nil
	}

	var paths []string
	for _, path := range hierarchyPaths {
		if group[path] {
			paths = append(paths, path)
		}
	}
	total := result.Summary.Comparability.NotComparableFields
	line := fmt.Sprintf(
		"%s, so %s were all not comparable: %d field comparisons, %d%% of the %d that were not possible. This is one structural property and not %d separate gaps",
		clause, strings.Join(paths, ", "), counted, percent(counted, total), total, len(paths))
	if reason := e.positionLeft.Reason; !e.positionLeft.State.Comparable() && reason != "" {
		line += ". Left: " + reason
	}
	if reason := e.positionRight.Reason; !e.positionRight.State.Comparable() && reason != "" {
		line += ". Right: " + reason
	}
	*reasons = append(*reasons, line)
	return group
}
