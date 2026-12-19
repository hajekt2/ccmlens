package statediff

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Rendering a Delta for review.
//
// The engine has already decided what changed; this file only spells it. Every
// line is one entry, marked the way a patch marks a line - "-" removed, "+"
// added, "~" changed, " " context - and an unchanged stretch is one line saying
// how long it is. A run is spelled as what it says, with its font and colour
// after it where the whole run is shown; a changed run shows only the members
// that differ, and an edited literal shows the edit inside the sentence rather
// than the sentence twice.

const (
	// runTextWidth bounds the characters of one run on one line. Long enough for
	// a sentence, short enough that the attributes after it stay on the line.
	runTextWidth = 90
	// inlineDiffShare is the largest fraction of tokens an inline edit may touch
	// and still be shown inline. Past it, or where no word survives the edit, the
	// two sentences are shown whole, because an inline diff of a rewritten
	// sentence is unreadable.
	inlineDiffShare = 0.75
	// deltaLineBudget bounds the entry lines one delta may print.
	deltaLineBudget = 16
)

// deltaDetail renders one delta change.
func deltaDetail(change Change) ChangeDetail {
	delta := change.Delta
	noun, nouns := deltaNouns(delta.Kind)
	parts := []string{}
	for _, part := range []struct {
		count int
		word  string
	}{{delta.Removed, "removed"}, {delta.Added, "added"}, {delta.Changed, "changed"}} {
		if part.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", part.count, part.word))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "no "+noun+" differs")
	}
	summary := fmt.Sprintf("%s -> %s; %s",
		describeSize(delta.LeftCount, noun, nouns, delta.LeftAbsent),
		describeSize(delta.RightCount, noun, nouns, delta.RightAbsent),
		strings.Join(parts, ", "))
	if attributed := attributedLeaves(change); attributed != "" {
		summary += " (" + attributed + ")"
	}
	return ChangeDetail{Field: change.Field, Summary: summary, Lines: deltaLines(delta)}
}

func deltaNouns(kind string) (string, string) {
	switch kind {
	case DeltaRuns:
		return "run", "runs"
	case DeltaBlocks:
		return "block", "blocks"
	default:
		return "entry", "entries"
	}
}

// attributedLeaves names the run attributes a runs delta reports for, short:
// "font.ref, font.weight". The run list itself is the change's own field and is
// not repeated.
func attributedLeaves(change Change) string {
	var names []string
	for _, path := range change.Fields {
		if path == change.Field {
			continue
		}
		if _, leaf, ok := streamOf(path); ok {
			names = append(names, strings.TrimPrefix(leaf, "runs[]."))
		}
	}
	return strings.Join(names, ", ")
}

// deltaLines spells the operations, folding consecutive changed entries that
// carry the same member changes into one line, because a designer changes the
// font of a span and not of one run at a time.
func deltaLines(delta *Delta) []string {
	var lines []string
	ops := delta.Ops
	for index := 0; index < len(ops); {
		op := ops[index]
		if op.Op == OpChanged && delta.Kind == DeltaRuns && !touchesWording(op) {
			end := index
			for end+1 < len(ops) && ops[end+1].Op == OpChanged && !touchesWording(ops[end+1]) &&
				encodeEntry(ops[end+1].Changes) == encodeEntry(op.Changes) && sameBox(ops[end+1], op) {
				end++
			}
			if end > index {
				lines = append(lines, fmt.Sprintf("~%s  %d runs: %s",
					spanLabel(op, ops[end]), end-index+1, memberChangeText(op.Changes)))
				index = end + 1
				continue
			}
		}
		lines = append(lines, opLine(delta.Kind, op))
		index++
	}
	if len(lines) <= deltaLineBudget {
		return lines
	}
	return append(lines[:deltaLineBudget:deltaLineBudget], fmt.Sprintf(
		"... %s not shown here; the JSON document lists every one",
		pluralize(len(lines)-deltaLineBudget, "more line", "more lines")))
}

func touchesWording(op DeltaOp) bool {
	for _, change := range op.Changes {
		switch change.Field {
		case "kind", "text", "variable":
			return true
		}
	}
	return false
}

func sameBox(a, b DeltaOp) bool {
	switch {
	case a.Box == nil && b.Box == nil:
		return true
	case a.Box == nil || b.Box == nil:
		return false
	default:
		return *a.Box == *b.Box
	}
}

func opLine(kind string, op DeltaOp) string {
	switch op.Op {
	case OpEqual:
		_, nouns := deltaNouns(kind)
		return fmt.Sprintf("   ... %s", pluralize(op.Count, strings.TrimSuffix(nouns, "s")+" unchanged", nouns+" unchanged"))
	case OpRemoved:
		return "-" + opLabel(op) + "  " + wholeEntry(kind, op.Value)
	case OpAdded:
		return "+" + opLabel(op) + "  " + wholeEntry(kind, op.Value)
	case OpChanged:
		return "~" + opLabel(op) + "  " + changedEntry(kind, op)
	default:
		// Context is unchanged, so one index places it; the shift the change
		// beside it caused is the change's own to report.
		return " " + opLabel(DeltaOp{LeftIndex: op.LeftIndex, Box: op.Box}) + "  " + identityEntry(kind, op.Value)
	}
}

// opLabel is the entry's position: "[7]", "[7->6]" where it moved, "[2.3]"
// where the list is grouped by box.
func opLabel(op DeltaOp) string {
	position := func(index *int) string {
		if index == nil {
			return ""
		}
		if op.Box != nil {
			return fmt.Sprintf("%d.%d", *op.Box, *index)
		}
		return strconv.Itoa(*index)
	}
	left, right := position(op.LeftIndex), position(op.RightIndex)
	switch {
	case left == "":
		return "[" + right + "]"
	case right == "" || left == right:
		return "[" + left + "]"
	default:
		return "[" + left + "->" + right + "]"
	}
}

func spanLabel(first, last DeltaOp) string {
	index := func(op DeltaOp) *int {
		if op.LeftIndex != nil {
			return op.LeftIndex
		}
		return op.RightIndex
	}
	from, to := index(first), index(last)
	if from == nil || to == nil {
		return opLabel(first)
	}
	if first.Box != nil {
		return fmt.Sprintf("[%d.%d..%d]", *first.Box, *from, *to)
	}
	return fmt.Sprintf("[%d..%d]", *from, *to)
}

// wholeEntry spells an entry that is shown whole: a run with its attributes, a
// block as its non-default members, a record as its canonical form.
func wholeEntry(kind string, value any) string {
	switch kind {
	case DeltaRuns:
		run, ok := runValue(value)
		if !ok {
			return renderCanonical(canonicalValue(value), valueWidth)
		}
		text := runText(run)
		if attributes := runAttributesText(run); attributes != "" {
			text += "   " + attributes
		}
		return text
	case DeltaBlocks:
		return blockText(canonicalValue(value))
	default:
		return renderCanonical(canonicalValue(value), valueWidth)
	}
}

func identityEntry(kind string, value any) string {
	switch kind {
	case DeltaRuns:
		if run, ok := runValue(value); ok {
			return runText(run)
		}
	case DeltaBlocks:
		return blockText(canonicalValue(value))
	}
	return renderCanonical(canonicalValue(value), valueWidth)
}

// changedEntry spells a changed entry: its identity, then the members that
// differ. An edited literal is shown with the edit inside it.
func changedEntry(kind string, op DeltaOp) string {
	if kind == DeltaRuns {
		if run, ok := runValue(op.Value); ok {
			var rest []Change
			head := runText(run)
			for _, change := range op.Changes {
				if change.Field == "text" {
					left, _ := change.Left.(string)
					right, _ := change.Right.(string)
					if inline, ok := inlineTextDiff(left, right); ok {
						head = run.Kind + " " + inline
						continue
					}
				}
				rest = append(rest, change)
			}
			if len(rest) == 0 {
				return head
			}
			return head + ": " + memberChangeText(rest)
		}
	}
	return memberChangeText(op.Changes)
}

// memberChangeText spells member changes as "name: left -> right; ...".
func memberChangeText(changes []Change) string {
	parts := make([]string, 0, len(changes))
	for _, change := range changes {
		left := renderCanonical(canonicalValue(change.Left), valueWidth)
		right := renderCanonical(canonicalValue(change.Right), valueWidth)
		if change.Field == "font.ref" || change.Field == "variable" || change.Field == "color.named_color" {
			left, right = refText(change.Left), refText(change.Right)
		}
		if change.Field == "" {
			parts = append(parts, left+" -> "+right)
			continue
		}
		parts = append(parts, change.Field+": "+left+" -> "+right)
	}
	return strings.Join(parts, "; ")
}

// --- runs -----------------------------------------------------------------

// runValue reads a run out of a delta value, which is a TextRun from the engine
// and a canonical map from a decoded document.
func runValue(value any) (designstate.TextRun, bool) {
	switch typed := value.(type) {
	case designstate.TextRun:
		return typed, true
	case *designstate.TextRun:
		if typed == nil {
			return designstate.TextRun{}, false
		}
		return *typed, true
	}
	members, ok := canonicalValue(value).(map[string]any)
	if !ok {
		return designstate.TextRun{}, false
	}
	run := designstate.TextRun{}
	run.Kind, _ = members["kind"].(string)
	run.Text, _ = members["text"].(string)
	if variable, ok := members["variable"].(map[string]any); ok {
		run.Variable = refFromMap(variable)
	}
	if font, ok := members["font"].(map[string]any); ok {
		run.Font = &designstate.Font{}
		if ref, ok := font["ref"].(map[string]any); ok {
			if parsed := refFromMap(ref); parsed != nil {
				run.Font.Ref = *parsed
			}
		}
		run.Font.Family, _ = font["family"].(string)
		run.Font.PointSizePT, _ = font["point_size_pt"].(string)
		run.Font.Style, _ = font["style"].(string)
		run.Font.Decoration, _ = font["decoration"].(string)
		run.Font.Weight = numberFromMap(font, "weight")
	}
	if color, ok := members["color"].(map[string]any); ok {
		run.Color = &designstate.Color{}
		run.Color.Kind, _ = color["kind"].(string)
		if rgb, ok := color["rgb"].(map[string]any); ok {
			run.Color.RGB = &designstate.RGB{Red: numberFromMap(rgb, "red"), Green: numberFromMap(rgb, "green"), Blue: numberFromMap(rgb, "blue")}
		}
		if cmyk, ok := color["cmyk"].(map[string]any); ok {
			run.Color.CMYK = &designstate.CMYK{Cyan: numberFromMap(cmyk, "cyan"), Magenta: numberFromMap(cmyk, "magenta"),
				Yellow: numberFromMap(cmyk, "yellow"), Black: numberFromMap(cmyk, "black")}
		}
		if named, ok := color["named_color"].(map[string]any); ok {
			run.Color.NamedColor = refFromMap(named)
		}
	}
	return run, true
}

func refFromMap(members map[string]any) *designstate.Ref {
	ref := &designstate.Ref{OI: numberFromMap(members, "oi")}
	ref.ObjectType, _ = members["object_type"].(string)
	ref.Name, _ = members["name"].(string)
	return ref
}

func numberFromMap(members map[string]any, key string) int64 {
	switch typed := members[key].(type) {
	case float64:
		return int64(typed)
	case int64:
		return typed
	case int:
		return int64(typed)
	}
	if number, ok := members[key].(interface{ Int64() (int64, error) }); ok {
		if value, err := number.Int64(); err == nil {
			return value
		}
	}
	return 0
}

// runText spells what a run says: literal "…" or variable Name.
func runText(run designstate.TextRun) string {
	switch run.Kind {
	case designstate.RunVariable:
		return "variable " + refText(run.Variable)
	default:
		kind := run.Kind
		if kind == "" {
			kind = "run"
		}
		return kind + " " + clip(strconv.Quote(run.Text), runTextWidth)
	}
}

// refText spells a reference by its name, falling back to its id, whichever
// side stated it.
func refText(value any) string {
	var ref *designstate.Ref
	switch typed := value.(type) {
	case *designstate.Ref:
		ref = typed
	case designstate.Ref:
		ref = &typed
	case map[string]any:
		ref = refFromMap(typed)
	default:
		if members, ok := canonicalValue(value).(map[string]any); ok {
			ref = refFromMap(members)
		}
	}
	switch {
	case ref == nil:
		return "null"
	case ref.Name != "":
		return ref.Name
	case ref.OI != 0:
		return fmt.Sprintf("%s #%d", ref.ObjectType, ref.OI)
	default:
		return "(unnamed)"
	}
}

// runAttributesText spells a run's font and colour compactly: "Arial 10pt normal
// 400, rgb(0,0,0)". Members the run does not carry are left out.
func runAttributesText(run designstate.TextRun) string {
	var parts []string
	if run.Font != nil {
		var font []string
		if run.Font.Family != "" {
			font = append(font, run.Font.Family)
		} else if run.Font.Ref.Name != "" {
			font = append(font, run.Font.Ref.Name)
		}
		if run.Font.PointSizePT != "" {
			font = append(font, strings.TrimSuffix(run.Font.PointSizePT, "pt")+"pt")
		}
		if run.Font.Style != "" {
			font = append(font, run.Font.Style)
		}
		if run.Font.Weight != 0 {
			font = append(font, strconv.FormatInt(run.Font.Weight, 10))
		}
		if run.Font.Decoration != "" && run.Font.Decoration != "none" {
			font = append(font, run.Font.Decoration)
		}
		if len(font) > 0 {
			parts = append(parts, strings.Join(font, " "))
		}
	}
	if run.Color != nil {
		switch {
		case run.Color.RGB != nil:
			parts = append(parts, fmt.Sprintf("rgb(%d,%d,%d)", run.Color.RGB.Red, run.Color.RGB.Green, run.Color.RGB.Blue))
		case run.Color.CMYK != nil:
			parts = append(parts, fmt.Sprintf("cmyk(%d,%d,%d,%d)", run.Color.CMYK.Cyan, run.Color.CMYK.Magenta,
				run.Color.CMYK.Yellow, run.Color.CMYK.Black))
		case run.Color.NamedColor != nil:
			parts = append(parts, "named "+refText(run.Color.NamedColor))
		case run.Color.Kind != "":
			parts = append(parts, run.Color.Kind)
		}
	}
	return strings.Join(parts, ", ")
}

// --- blocks ---------------------------------------------------------------

// blockText spells a paragraph block as its members that say something:
// align=left line_spacing=single list_type=none space_after=80. Zero
// measurements and the unit are left out, because they are every block.
func blockText(value any) string {
	members, ok := value.(map[string]any)
	if !ok {
		return renderCanonical(value, valueWidth)
	}
	var parts []string
	for _, key := range unionKeys(members, nil) {
		if key == "unit" {
			continue
		}
		member := members[key]
		switch typed := member.(type) {
		case string:
			if typed == "" {
				continue
			}
			parts = append(parts, key+"="+typed)
		case nil:
			continue
		default:
			rendered := renderCanonical(member, valueWidth)
			if rendered == "0" {
				continue
			}
			parts = append(parts, key+"="+rendered)
		}
	}
	if len(parts) == 0 {
		return "(defaults)"
	}
	return strings.Join(parts, " ")
}

// --- inline text diff -----------------------------------------------------

// inlineTextDiff shows an edit inside the sentence: removed words in [-...-],
// added words in {+...+}. It declines when the edit touches more than
// inlineDiffShare of the words, and the caller shows both sentences whole.
func inlineTextDiff(left, right string) (string, bool) {
	leftTokens, rightTokens := tokenize(left), tokenize(right)
	operations := align(leftTokens, rightTokens)
	changedTokens, total, sharedWords := 0, len(operations), 0
	for _, operation := range operations {
		if operation.kind != opEqual {
			changedTokens++
			continue
		}
		if strings.TrimSpace(leftTokens[operation.left]) != "" {
			sharedWords++
		}
	}
	if total == 0 || sharedWords == 0 || float64(changedTokens)/float64(total) > inlineDiffShare {
		return "", false
	}
	var out strings.Builder
	out.WriteString("\"")
	for index := 0; index < len(operations); {
		operation := operations[index]
		if operation.kind == opEqual {
			out.WriteString(escapeInline(leftTokens[operation.left]))
			index++
			continue
		}
		var removed, added strings.Builder
		for ; index < len(operations) && operations[index].kind != opEqual; index++ {
			if operations[index].kind == opRemoved {
				removed.WriteString(leftTokens[operations[index].left])
				continue
			}
			added.WriteString(rightTokens[operations[index].right])
		}
		if removed.Len() > 0 {
			out.WriteString("[-" + escapeInline(removed.String()) + "-]")
		}
		if added.Len() > 0 {
			out.WriteString("{+" + escapeInline(added.String()) + "+}")
		}
	}
	out.WriteString("\"")
	return clip(out.String(), runTextWidth*2), true
}

// tokenize splits a sentence into words and the spaces between them, so an edit
// of one word is one token and a joined or split word still aligns.
func tokenize(text string) []string {
	var tokens []string
	var current strings.Builder
	currentSpace := false
	for _, r := range text {
		space := unicode.IsSpace(r)
		if current.Len() > 0 && space != currentSpace {
			tokens = append(tokens, current.String())
			current.Reset()
		}
		current.WriteRune(r)
		currentSpace = space
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}

// escapeInline keeps control characters visible inside an inline diff, the way
// a quoted run does, without re-quoting the whole.
func escapeInline(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}
