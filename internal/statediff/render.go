package statediff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Rendering a diff whose coverage is low.
//
// This file exists because an operator comparing two documents can see a change
// count without knowing which fields were comparable. A partial comparison that
// reports only differences would let the reader draw the wrong conclusion twice
// over: that a handful of things changed, and that every other object is known
// to be unchanged.
// So the rule every renderer here obeys, and that RenderedSummary exists to make
// impossible to get wrong: the verdict, the coverage, and the change counts are
// produced together, in that order, and nothing prints one without the others.
// The design CLI's table and the package CLI's text report both start with these
// three lines, so a partial-coverage run cannot be read as "no differences".

// RenderedSummary is the header every rendering of a diff leads with.
//
// It is one type rather than three format-specific helpers so that a renderer
// cannot print the changes and leave the coverage out: obtaining the change line
// means obtaining the other two.
type RenderedSummary struct {
	// Verdict is the verdict word, and Meaning is what it does and does not
	// permit a reader to conclude. Meaning is never empty, including for
	// no-differences-found, because a sentence that appears only sometimes
	// teaches a reader to stop looking for it.
	Verdict string
	Meaning string
	// Coverage states what fraction of the possible comparison happened, in
	// fields and in objects.
	Coverage string
	// Changes is the change counts. It is deliberately the third line.
	Changes string
	// Headline is the engine's own one-sentence statement of all of it.
	Headline string
}

// Summarize builds the header. Every renderer in both CLIs goes through it.
func Summarize(result Result) RenderedSummary {
	summary := result.Summary
	comparability := summary.Comparability
	return RenderedSummary{
		Verdict:  string(summary.Verdict),
		Meaning:  verdictMeaning(summary),
		Coverage: coverageLine(comparability),
		Changes:  changeCounts(summary),
		Headline: summary.Headline,
	}
}

// Lines is the header as ordered "label: value" lines, which is the form both
// the text report and the table rendering start from.
func (rendered RenderedSummary) Lines() []string {
	return []string{
		"verdict: " + rendered.Verdict,
		"meaning: " + rendered.Meaning,
		"coverage: " + rendered.Coverage,
		"changes: " + rendered.Changes,
	}
}

// verdictMeaning says in one sentence what the verdict licenses a reader to
// conclude. The two that are easy to confuse are spelled so that neither can be
// mistaken for the other by someone reading only this line.
func verdictMeaning(summary Summary) string {
	switch summary.Verdict {
	case VerdictNoDifferences:
		return "nothing differed; every achievable field was compared and every field family was observed, " +
			"or the package SHA-256 matched exactly"
	case VerdictNoDifferencesAmongComparable:
		return fmt.Sprintf(
			"nothing differed among the %d%% of achievable field comparisons that were possible, and this is NOT a "+
				"statement that the two designs agree: %d%% of the contract total was compared",
			summary.Comparability.AchievableFieldCoveragePercent,
			summary.Comparability.FieldCoveragePercent)
	case VerdictNothingComparable:
		return "no field of any object could be compared, so this result says nothing about the design"
	default:
		return fmt.Sprintf(
			"something that could be compared differed; %d%% of achievable field comparisons were possible, so this is "+
				"what changed among those and not necessarily everything that changed",
			summary.Comparability.AchievableFieldCoveragePercent)
	}
}

func coverageLine(comparability Comparability) string {
	return fmt.Sprintf("%d of %d achievable field comparisons possible (%d%%); %d of %d contract field comparisons possible (%d%%); %d of %d paired objects had at least one comparable field (%d%%)",
		comparability.ComparedFields,
		comparability.AchievableFields,
		comparability.AchievableFieldCoveragePercent,
		comparability.ComparedFields,
		comparability.ContractTotalFields,
		comparability.FieldCoveragePercent,
		comparability.ComparedObjects,
		comparability.ComparedObjects+comparability.NotComparableObjects,
		comparability.ObjectCoveragePercent)
}

func changeCounts(summary Summary) string {
	return fmt.Sprintf("%d added, %d removed, %d moved, %d content-changed, %d property-changed"+
		" (against %d unchanged, %d not-comparable, %d out-of-population)",
		summary.Added, summary.Removed, summary.Moved, summary.ContentChanged, summary.PropertyChanged,
		summary.Unchanged, summary.NotComparable, summary.OutOfPopulation)
}

// ChangedFieldCount is one contract path's share of the reported differences.
type ChangedFieldCount struct {
	Field    string
	Changed  int
	Compared int
}

// ChangedFields attributes the reported differences to the contract paths they
// came from, largest first.
//
// This is the third thing an operator has to be able to see and the one the
// engine's own limits cannot state: limits names the field families nobody could
// compare, and this names the field families that produced the findings shown.
// It groups the findings by the field path that produced them, so a small list
// of changed paths replaces a long list of individual findings.
//
// It is derived from summary.comparability.fields, which the engine already
// produces, so no engine change is behind it.
func ChangedFields(result Result) []ChangedFieldCount {
	var rows []ChangedFieldCount
	for _, row := range result.Summary.Comparability.Fields {
		if row.Changed == 0 {
			continue
		}
		rows = append(rows, ChangedFieldCount{Field: row.Field, Changed: row.Changed, Compared: row.Compared})
	}
	sort.SliceStable(rows, func(first, second int) bool {
		if rows[first].Changed != rows[second].Changed {
			return rows[first].Changed > rows[second].Changed
		}
		return rows[first].Field < rows[second].Field
	})
	return rows
}

// FormatText renders a whole diff for a human.
//
// The order is the order of a reader's attention, and it is not the order of the
// document: the verdict, what it means, the coverage, and the change counts come
// before anything else, and the findings come last. A reader who stops after
// four lines has the answer and its size; a reader who stops after the limits
// knows what the tool did not look at.
func FormatText(result Result) string {
	var out strings.Builder
	rendered := Summarize(result)

	out.WriteString("Exstream design state diff\n\n")
	for _, line := range rendered.Lines() {
		writeWrapped(&out, "  ", line)
	}
	out.WriteString("\n")
	writeWrapped(&out, "  ", rendered.Headline)

	out.WriteString("\nInputs\n")
	writeSideText(&out, "left", result.Left)
	writeSideText(&out, "right", result.Right)
	fmt.Fprintf(&out, "  depth %s; lineage %s; population %s; pairing %s\n",
		result.Depth, result.Lineage, result.Population, result.PairingRule)

	population := result.PopulationReport
	fmt.Fprintf(&out, "\nPopulation\n  paired %d; left only %d; right only %d",
		population.Paired, population.LeftOnly, population.RightOnly)
	if population.NotInSource > 0 {
		fmt.Fprintf(&out, "; %d outside the other source's boundary", population.NotInSource)
	}
	out.WriteString("\n")
	for _, row := range population.ByObjectType {
		fmt.Fprintf(&out, "    %-24s left only %d, right only %d", row.ObjectType, row.LeftOnly, row.RightOnly)
		if row.NotInSource > 0 {
			fmt.Fprintf(&out, ", not in source %d", row.NotInSource)
		}
		out.WriteString("\n")
	}

	if changed := ChangedFields(result); len(changed) > 0 {
		out.WriteString("\nWhat the differences are in\n")
		for _, row := range changed {
			fmt.Fprintf(&out, "  %-40s %d of %d comparisons differed\n", row.Field, row.Changed, row.Compared)
		}
	}

	// The per-field table is printed for the rows that say something: a field
	// some object could not compare, or one that differed. A row that was
	// compared on every paired object and never differed is the coverage line's
	// own statement repeated, and on a real run that is most of a hundred rows.
	// The JSON carries every row.
	out.WriteString("\nComparability by field\n")
	quiet := 0
	for _, row := range result.Summary.Comparability.Fields {
		if row.NotComparable == 0 && row.Changed == 0 {
			quiet++
			continue
		}
		fmt.Fprintf(&out, "  %-40s compared %d, changed %d, not comparable %d (left %d, right %d, both %d, by rule %d)\n",
			row.Field, row.Compared, row.Changed, row.NotComparable,
			row.NotComparableLeft, row.NotComparableRight, row.NotComparableBoth, row.NotComparableByRule)
	}
	if quiet > 0 {
		fmt.Fprintf(&out, "  %s compared on every paired object and never differed; the JSON document lists each\n",
			pluralize(quiet, "further field was", "further fields were"))
	}

	out.WriteString("\nLimits\n")
	if len(result.Limits) == 0 {
		out.WriteString("  none: every field of every paired object was compared\n")
	}
	for _, limit := range result.Limits {
		writeWrapped(&out, "  - ", limit)
	}

	if len(result.SubjectChanges) > 0 {
		out.WriteString("\nSubject\n")
		for _, change := range result.SubjectChanges {
			writeChangeText(&out, "  ", DescribeChange(change))
		}
	}

	fmt.Fprintf(&out, "\nFindings (%d)\n", len(result.Findings))
	if len(result.Findings) == 0 {
		out.WriteString("  none emitted\n")
	}
	writeFindingTreeText(&out, ArrangeFindings(result.Findings))
	return out.String()
}

// writeFindingTreeText prints the findings where a designer would look for
// them: under their document and section where a side carries hierarchy, and
// grouped by object type where none does. See tree.go.
func writeFindingTreeText(out *strings.Builder, tree FindingTree) {
	for _, root := range tree.Placed {
		writeTreeNodeText(out, root, "  ")
	}
	if len(tree.Placed) > 0 && len(tree.Unplaced) > 0 {
		out.WriteString("\n  Not placed in the hierarchy\n")
	}
	for _, group := range tree.Unplaced {
		indent := "  "
		if len(tree.Placed) > 0 {
			indent = "    "
		}
		fmt.Fprintf(out, "%s%s (%s)\n", indent, group.ObjectType, group.Counts)
		for _, finding := range group.Findings {
			writeFindingText(out, indent+"  ", finding, 0)
		}
	}
}

func writeTreeNodeText(out *strings.Builder, node *TreeNode, indent string) {
	fmt.Fprintf(out, "%s%s\n", indent, ElementText(node.Element))
	for _, placed := range node.Findings {
		writeFindingText(out, indent+"  ", placed.Finding, placed.More)
	}
	for _, child := range node.Children {
		writeTreeNodeText(out, child, indent+"  ")
	}
}

func writeSideText(out *strings.Builder, side string, value Side) {
	fmt.Fprintf(out, "  %-5s %s %q (%s)", side, value.Subject.ObjectType, value.Subject.Name, value.Source.Type)
	if value.Source.Profile != "" {
		fmt.Fprintf(out, " profile=%s mode=%s", value.Source.Profile, value.Source.Mode)
	}
	if value.Source.File != "" {
		fmt.Fprintf(out, " file=%s", value.Source.File)
	}
	fmt.Fprintf(out, " depth=%s coverage=%s objects=%d nodes=%d\n",
		value.Depth, value.Coverage, value.ObjectCount, value.NodeCount)
	if build := PackageBuildText(value.Source.Build); build != "" {
		fmt.Fprintf(out, "        %s\n", build)
	}
}

// PackageBuildText states how a package side was built, or nothing for a side
// that is not a package. It is shown beside the inputs and never compared:
// repackaging unchanged content always moves it.
func PackageBuildText(build *designstate.PackageBuild) string {
	if build == nil {
		return ""
	}
	var parts []string
	if build.ObjectVersion != "" {
		parts = append(parts, fmt.Sprintf("built from %q objects", build.ObjectVersion))
	}
	if build.AsOfDate != "" {
		parts = append(parts, "as of "+build.AsOfDate)
	}
	if build.CreationDate != "" {
		parts = append(parts, "created "+build.CreationDate)
	}
	if build.CreatedBy != "" {
		parts = append(parts, "by "+build.CreatedBy)
	}
	return strings.Join(parts, ", ")
}

// writeFindingText prints one finding at the given indent. morePlacements is
// how many further placements the object has beyond the one it is printed
// under, and is stated on the line so a change to a shared paragraph is not
// read as a change to one document.
func writeFindingText(out *strings.Builder, indent string, finding Finding, morePlacements int) {
	fmt.Fprintf(out, "%s%-16s %-22s %s", indent, finding.Classification, finding.ObjectType, finding.Name)
	if finding.LeftName != "" {
		fmt.Fprintf(out, " (was %q)", finding.LeftName)
	}
	if finding.OI != 0 {
		fmt.Fprintf(out, " oi=%d", finding.OI)
	}
	// Every finding says how much of its object could be seen, because
	// "unchanged over two comparable fields" and "unchanged over forty" are not
	// the same statement.
	fmt.Fprintf(out, " [compared %d, not comparable %d]", finding.ComparedFields, finding.NotComparableFields)
	if morePlacements > 0 {
		fmt.Fprintf(out, " (+%s)", pluralize(morePlacements, "more placement", "more placements"))
	}
	out.WriteString("\n")
	detailIndent := indent + "    "
	if finding.Reason != "" {
		writeWrapped(out, detailIndent, finding.Reason)
	}
	detail := DescribeFinding(finding)
	for _, change := range detail.Changes {
		writeChangeText(out, detailIndent, change)
	}
	if note := detail.Note(); note != "" {
		fmt.Fprintf(out, "%s%s\n", detailIndent, note)
	}
	for _, field := range finding.ChangedFields {
		fmt.Fprintf(out, "%s%s differs under every possible pairing\n", detailIndent, field)
	}
	for _, entry := range finding.NotComparable {
		fmt.Fprintf(out, "%s%s: not comparable (%s: %s/%s)\n",
			detailIndent, entry.Field, entry.Side, entry.LeftState, entry.RightState)
	}
}

// writeChangeText prints one changed field: the summary line, then the
// difference inside the value indented under it. The indentation is what makes a
// patch or an entry list read as belonging to the field above it.
//
// Every rendering of a compared value in both CLIs goes through DescribeChange
// in internal/statediff/detail.go, so a rendered value never prints a pointer
// address and there is one function and no second path.
func writeChangeText(out *strings.Builder, indent string, change ChangeDetail) {
	fmt.Fprintf(out, "%s%s: %s\n", indent, change.Field, change.Summary)
	for _, line := range change.Lines {
		fmt.Fprintf(out, "%s  %s\n", indent, line)
	}
}

// writeWrapped folds a prose line to a fixed width so a terminal does not decide
// where a reason breaks. The continuation is indented to the prefix width, so a
// wrapped limit stays visually one item.
func writeWrapped(out *strings.Builder, prefix, text string) {
	const width = 96
	continuation := strings.Repeat(" ", len(prefix))
	line := prefix
	column := len(prefix)
	first := true
	for _, word := range strings.Fields(text) {
		if !first && column+1+len(word) > width {
			out.WriteString(line + "\n")
			line = continuation + word
			column = len(continuation) + len(word)
			first = false
			continue
		}
		if !first {
			line += " "
			column++
		}
		line += word
		column += len(word)
		first = false
	}
	out.WriteString(line + "\n")
}

// encodeDocument renders a diff as the published JSON document.
func encodeDocument(result Result, compact bool) ([]byte, error) {
	if result.Kind != Kind {
		return nil, fmt.Errorf("encode design state diff: document kind is %q, want %q", result.Kind, Kind)
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(result); err != nil {
		return nil, fmt.Errorf("encode design state diff: %w", err)
	}
	return out.Bytes(), nil
}

// FormatJSON renders the published document as a string, which is the shape both
// CLIs' output writers take.
func FormatJSON(result Result, compact bool) (string, error) {
	encoded, err := encodeDocument(result, compact)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
