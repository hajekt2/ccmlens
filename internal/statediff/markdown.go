package statediff

import (
	"fmt"
	"strings"
)

// The review rendering.
//
// This is the diff as a page somebody reads before approving a deployment, and
// it is the same document the text rendering is, in the format a pull request,
// a wiki, and a build artifact all take. It adds no second implementation: the
// header comes from Summarize, exactly as the text and the table do, and every
// changed field comes from DescribeChange, so a difference reads identically in
// all three and a change to the rendering changes all three.
//
// It follows the same order of attention the text rendering does. The verdict,
// what it means, the coverage, and the change counts come first and together,
// then what the differences are in, then the limits, and the findings last. A
// reader who stops after the first four lines has the answer and its size.
//
// The HTML review page in html.go is the same document again for a browser,
// with the findings as a tree; it shares every function this file uses and adds
// an escape of its own and nothing else.

// FormatMarkdown renders a whole diff as a Markdown review document.
func FormatMarkdown(result Result) string {
	var out strings.Builder
	rendered := Summarize(result)

	out.WriteString("# Exstream design state diff\n\n")
	for _, line := range []struct{ label, value string }{
		{"verdict", rendered.Verdict},
		{"meaning", rendered.Meaning},
		{"coverage", rendered.Coverage},
		{"changes", rendered.Changes},
	} {
		fmt.Fprintf(&out, "**%s:** %s\n\n", line.label, escapeMarkdown(line.value))
	}
	fmt.Fprintf(&out, "> %s\n", escapeMarkdown(rendered.Headline))

	out.WriteString("\n## Inputs\n\n")
	writeMarkdownTable(&out,
		[]string{"Side", "Subject", "Source", "Depth", "Coverage", "Objects", "Nodes"},
		markdownSideRow("left", result.Left), markdownSideRow("right", result.Right))
	fmt.Fprintf(&out, "\ndepth %s; lineage %s; population %s; pairing %s\n",
		result.Depth, result.Lineage, result.Population, result.PairingRule)

	population := result.PopulationReport
	fmt.Fprintf(&out, "\n## Population\n\npaired %d; left only %d; right only %d",
		population.Paired, population.LeftOnly, population.RightOnly)
	if population.NotInSource > 0 {
		fmt.Fprintf(&out, "; %d outside the other source's boundary", population.NotInSource)
	}
	out.WriteString("\n")
	if len(population.ByObjectType) > 0 {
		out.WriteString("\n")
		boundary := population.NotInSource > 0
		header := []string{"Object type", "Left only", "Right only"}
		if boundary {
			header = append(header, "Not in source")
		}
		rows := make([][]string, 0, len(population.ByObjectType))
		for _, row := range population.ByObjectType {
			cells := []string{row.ObjectType,
				fmt.Sprintf("%d", row.LeftOnly), fmt.Sprintf("%d", row.RightOnly)}
			if boundary {
				cells = append(cells, fmt.Sprintf("%d", row.NotInSource))
			}
			rows = append(rows, cells)
		}
		writeMarkdownTable(&out, header, rows...)
	}

	if changed := ChangedFields(result); len(changed) > 0 {
		out.WriteString("\n## What the differences are in\n\n")
		rows := make([][]string, 0, len(changed))
		for _, row := range changed {
			rows = append(rows, []string{codeSpan(row.Field),
				fmt.Sprintf("%d", row.Changed), fmt.Sprintf("%d", row.Compared)})
		}
		writeMarkdownTable(&out, []string{"Field", "Changed", "Compared"}, rows...)
	}

	out.WriteString("\n## Limits\n\n")
	if len(result.Limits) == 0 {
		out.WriteString("None: every field of every paired object was compared.\n")
	}
	for _, limit := range result.Limits {
		fmt.Fprintf(&out, "- %s\n", escapeMarkdown(limit))
	}

	if len(result.SubjectChanges) > 0 {
		out.WriteString("\n## Subject\n\n")
		for _, change := range result.SubjectChanges {
			writeMarkdownChange(&out, DescribeChange(change))
		}
	}

	fmt.Fprintf(&out, "\n## Findings (%d)\n", len(result.Findings))
	if len(result.Findings) == 0 {
		out.WriteString("\nNone emitted.\n")
	}
	writeMarkdownFindingTree(&out, ArrangeFindings(result.Findings))
	return out.String()
}

// writeMarkdownFindingTree arranges the findings as the text rendering does,
// see tree.go, in the depth a page can hold: one heading per document or page
// the hierarchy places a finding under, a breadcrumb on each finding for the
// rest of its path, and one heading per object type for what nothing places.
func writeMarkdownFindingTree(out *strings.Builder, tree FindingTree) {
	for _, root := range tree.Placed {
		// The root is the application; the headings are what it holds. An
		// application placed under nothing still gets its own heading.
		if len(root.Children) == 0 && len(root.Findings) > 0 {
			fmt.Fprintf(out, "\n### %s\n", escapeMarkdown(ElementText(root.Element)))
			for _, placed := range root.Findings {
				writeMarkdownFinding(out, placed.Finding, "", placed.More)
			}
			continue
		}
		for _, placed := range root.Findings {
			writeMarkdownFinding(out, placed.Finding, ElementText(root.Element), placed.More)
		}
		for _, child := range root.Children {
			fmt.Fprintf(out, "\n### %s\n", escapeMarkdown(ElementText(child.Element)))
			writeMarkdownBranch(out, child, ElementText(root.Element)+" > "+ElementText(child.Element))
		}
	}
	if len(tree.Placed) > 0 && len(tree.Unplaced) > 0 {
		out.WriteString("\nThe objects below are placed nowhere in the hierarchy either document carries.\n")
	}
	for _, group := range tree.Unplaced {
		fmt.Fprintf(out, "\n### %s (%s)\n", escapeMarkdown(group.ObjectType), escapeMarkdown(group.Counts))
		for _, finding := range group.Findings {
			writeMarkdownFinding(out, finding, "", 0)
		}
	}
}

// writeMarkdownBranch writes every finding beneath a node, each with the
// breadcrumb from the root to its parent.
func writeMarkdownBranch(out *strings.Builder, node *TreeNode, crumb string) {
	for _, placed := range node.Findings {
		writeMarkdownFinding(out, placed.Finding, crumb, placed.More)
	}
	for _, child := range node.Children {
		writeMarkdownBranch(out, child, crumb+" > "+ElementText(child.Element))
	}
}

func markdownSideRow(side string, value Side) []string {
	source := string(value.Source.Type)
	switch {
	case value.Source.Profile != "":
		source += fmt.Sprintf(" profile=%s mode=%s", value.Source.Profile, value.Source.Mode)
	case value.Source.File != "":
		source += fmt.Sprintf(" file=%s", value.Source.File)
	}
	if build := PackageBuildText(value.Source.Build); build != "" {
		source += "; " + build
	}
	return []string{side,
		fmt.Sprintf("%s %s", value.Subject.ObjectType, value.Subject.Name),
		source, string(value.Depth), string(value.Coverage),
		fmt.Sprintf("%d", value.ObjectCount), fmt.Sprintf("%d", value.NodeCount)}
}

func writeMarkdownFinding(out *strings.Builder, finding Finding, crumb string, morePlacements int) {
	fmt.Fprintf(out, "\n#### %s %s %s\n\n", finding.Classification, finding.ObjectType, codeSpan(finding.Name))
	if crumb != "" {
		placed := "Placed in " + escapeMarkdown(crumb)
		if morePlacements > 0 {
			placed += fmt.Sprintf(" (+%s)", pluralize(morePlacements, "more placement", "more placements"))
		}
		fmt.Fprintf(out, "%s.\n\n", placed)
	}

	facts := []string{fmt.Sprintf("compared %d fields, %d not comparable", finding.ComparedFields, finding.NotComparableFields)}
	if finding.LeftName != "" {
		facts = append(facts, "was named "+codeSpan(finding.LeftName))
	}
	if finding.OI != 0 {
		facts = append(facts, fmt.Sprintf("oi %d", finding.OI))
	}
	if finding.PairedBy != "" {
		facts = append(facts, "paired by "+finding.PairedBy)
	}
	if finding.Side != "" {
		facts = append(facts, "held by the "+finding.Side+" document only")
	}
	if finding.LeftCount != 0 || finding.RightCount != 0 {
		facts = append(facts, fmt.Sprintf("%d left and %d right objects", finding.LeftCount, finding.RightCount))
	}
	fmt.Fprintf(out, "%s.\n", strings.Join(facts, "; "))
	if finding.Reason != "" {
		fmt.Fprintf(out, "\n%s\n", escapeMarkdown(finding.Reason))
	}

	detail := DescribeFinding(finding)
	for _, change := range detail.Changes {
		writeMarkdownChange(out, change)
	}
	if note := detail.Note(); note != "" {
		fmt.Fprintf(out, "\n%s\n", escapeMarkdown(note))
	}
	for _, field := range finding.ChangedFields {
		fmt.Fprintf(out, "\n**%s** differs under every possible pairing.\n", codeSpan(field))
	}
	if len(finding.NotComparable) > 0 {
		out.WriteString("\nNot comparable:\n\n")
		for _, entry := range finding.NotComparable {
			fmt.Fprintf(out, "- %s: %s (%s/%s)\n", codeSpan(entry.Field), entry.Side, entry.LeftState, entry.RightState)
		}
	}
}

// writeMarkdownChange prints one changed field: its summary as prose, and the
// difference inside it as a fenced block, which is where a patch belongs and
// where a value cannot be mangled by Markdown's own syntax.
func writeMarkdownChange(out *strings.Builder, change ChangeDetail) {
	// The summary is a value statement rather than prose - it carries brackets,
	// quotes, and arrows straight out of the data - so it is a code span rather
	// than escaped text, which would render "[1,2] -> [1]" as backslashes.
	fmt.Fprintf(out, "\n**%s** - %s\n", codeSpan(change.Field), codeSpan(change.Summary))
	if len(change.Lines) == 0 {
		return
	}
	out.WriteString("\n")
	writeFence(out, change.Lines, fenceLanguage(change.Lines))
}

// fenceLanguage marks a patch as one, so a reader gets the colouring a patch
// gets. A delta's entry lines carry the same first-column marks and get it too;
// the older whole-entry lines are not a patch and are not claimed to be.
func fenceLanguage(lines []string) string {
	if len(lines) == 0 {
		return "text"
	}
	if strings.HasPrefix(lines[0], "@@ ") {
		return "diff"
	}
	for _, line := range lines {
		for _, prefix := range []string{"-[", "+[", "~["} {
			if strings.HasPrefix(line, prefix) {
				return "diff"
			}
		}
	}
	return "text"
}

// --- Markdown mechanics ---------------------------------------------------
//
// Every string that reaches this file is design data: an object name, a field
// path, a code line. None of it may be allowed to end a fence, close a code
// span, or become a table column, so the delimiters are chosen against the
// content rather than assumed.

// writeFence writes a fenced block whose fence is longer than the longest run of
// backticks inside it, which is what CommonMark requires and what keeps a body
// containing a fence from ending the block early.
func writeFence(out *strings.Builder, lines []string, language string) {
	longest := 0
	for _, line := range lines {
		run := 0
		for _, r := range line {
			if r == '`' {
				run++
				if run > longest {
					longest = run
				}
				continue
			}
			run = 0
		}
	}
	length := longest + 1
	if length < 3 {
		length = 3
	}
	fence := strings.Repeat("`", length)
	fmt.Fprintf(out, "%s%s\n", fence, language)
	for _, line := range lines {
		out.WriteString(line + "\n")
	}
	out.WriteString(fence + "\n")
}

// codeSpan wraps a value in a code span whose delimiter is longer than any
// backtick run inside it, padding with spaces where the value itself starts or
// ends with a backtick.
func codeSpan(value string) string {
	if value == "" {
		return "(none)"
	}
	longest, run := 0, 0
	for _, r := range value {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
			continue
		}
		run = 0
	}
	delimiter := strings.Repeat("`", longest+1)
	padded := value
	if strings.HasPrefix(value, "`") || strings.HasSuffix(value, "`") {
		padded = " " + value + " "
	}
	return delimiter + strings.ReplaceAll(padded, "\n", " ") + delimiter
}

// escapeMarkdown neutralizes the characters that would turn prose into markup.
// It is deliberately narrow: the strings it guards are the engine's own
// sentences, which carry brackets and underscores from contract paths.
func escapeMarkdown(text string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`,
		"[", `\[`, "]", `\]`, "<", `\<`, "|", `\|`, "\n", " ")
	return replacer.Replace(text)
}

func writeMarkdownTable(out *strings.Builder, columns []string, rows ...[]string) {
	fmt.Fprintf(out, "| %s |\n", strings.Join(columns, " | "))
	fmt.Fprintf(out, "|%s\n", strings.Repeat(" --- |", len(columns)))
	for _, row := range rows {
		cells := make([]string, 0, len(row))
		for _, cell := range row {
			cells = append(cells, markdownCell(cell))
		}
		fmt.Fprintf(out, "| %s |\n", strings.Join(cells, " | "))
	}
}

// markdownCell keeps a value inside its column. A pipe would open a new one and
// a newline would end the row, and both appear in design data.
func markdownCell(value string) string {
	if value == "" {
		return " "
	}
	replacer := strings.NewReplacer("|", `\|`, "\n", " ", "\r", " ")
	return replacer.Replace(value)
}
