package statediff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Rendering a changed field so a reviewer can see what changed inside it.
//
// A Change carries the contract's own shapes rather than text, which is what
// makes the JSON document actionable and what makes rendering it a separate
// problem.
//
// Every value is canonicalized through JSON before printing: JSON has no
// pointers, sorts map keys, and renders the same bytes every run. What a reviewer needs is the difference, which is what
// DescribeChange produces: a line-level patch for a body, the engine's own
// Delta for a list (describe_delta.go), the differing entries for a list that
// still arrives whole, and the existing left -> right for a scalar.
//
// Two rules hold across all of it. Nothing rendered may be nondeterministic
// between two runs on the same inputs, which is why every value goes through the
// JSON canonical form and why every alignment here is a deterministic algorithm
// with a deterministic fallback. And every rendering is bounded but never
// silently: where output is cut, the cut says so and says how much it cut, and
// the JSON document remains the complete record.

const (
	// valueWidth bounds one rendered value. It is generous enough for a mapping
	// entry or a paragraph block and short enough that a finding row stays one
	// readable line.
	valueWidth = 200
	// diffLineBudget bounds the lines one body diff may print, entryBudget the
	// differing entries one array may print, memberBudget the differing members
	// one entry may print, and changeBudget the fields one finding may print.
	diffLineBudget = 24
	entryBudget    = 12
	memberBudget   = 8
	changeBudget   = 12
	// scalarArrayWidth is how wide a scalar array may be and still be rendered
	// whole. text[].order is [1,2] against [1], and "[1,2] -> [1]" says that
	// better than two entry lines do.
	scalarArrayWidth = 60
	// alignmentBudget caps the quadratic alignment. Beyond it the alignment is
	// positional, which is a worse diff and is still deterministic; an unbounded
	// one on a body of ten thousand lines is neither.
	alignmentBudget = 250000
	// nestingDepth is how far into nested arrays the entry diff descends. The
	// wording paths group runs and blocks one level deep, by text box, and
	// nothing in the contract nests further.
	nestingDepth = 2
	// diffContext is the unchanged lines kept around a changed one, as a patch
	// reader expects.
	diffContext = 2
)

// ChangeDetail is one changed field rendered for review.
//
// Summary is one line and is never empty, so a renderer that prints only
// summaries still prints every changed field. Lines is the breakdown inside the
// value and is empty for a scalar, whose whole story the summary already tells.
type ChangeDetail struct {
	Field string
	// Summary states the change in one line: the two values for a scalar, and
	// the size and shape of the difference for a body or an array.
	Summary string
	// Lines is the difference itself: patch lines for a body, entry lines for an
	// array. Where it was cut, the last line says by how much.
	Lines []string
}

// FindingDetail is one finding's changed fields, bounded.
type FindingDetail struct {
	Changes []ChangeDetail
	// Elided is how many changed fields were not rendered. The JSON document
	// carries every one of them regardless.
	Elided int
}

// Note is the sentence a renderer prints when fields were elided, so the three
// renderings word it identically. It is empty when nothing was elided.
func (detail FindingDetail) Note() string {
	if detail.Elided == 0 {
		return ""
	}
	return fmt.Sprintf("... %s not shown here; the JSON document lists every one",
		pluralize(detail.Elided, "more changed field", "more changed fields"))
}

// DescribeFinding renders every changed field of one finding, up to the cap.
func DescribeFinding(finding Finding) FindingDetail {
	detail := FindingDetail{}
	for index, change := range finding.Changes {
		if index >= changeBudget {
			detail.Elided = len(finding.Changes) - changeBudget
			break
		}
		detail.Changes = append(detail.Changes, DescribeChange(change))
	}
	return detail
}

// DescribeChange renders one changed field.
//
// The shape of the value decides the rendering, not the contract path: a body is
// any string either side spells across more than one line, and an array is any
// array. Keying on the path would mean this file held a second, quieter copy of
// the contract that goes stale the first time a path is added.
func DescribeChange(change Change) ChangeDetail {
	if change.Delta != nil {
		return deltaDetail(change)
	}
	left, right := canonicalValue(change.Left), canonicalValue(change.Right)
	if summary, ok := versionSummary(change.Field, left, right); ok {
		return ChangeDetail{Field: change.Field, Summary: summary}
	}
	if leftText, rightText, ok := textPair(left, right); ok {
		return textDetail(change.Field, leftText, rightText, left == nil, right == nil)
	}
	if leftEntries, rightEntries, ok := arrayPair(left, right); ok {
		return arrayDetail(change.Field, leftEntries, rightEntries, left == nil, right == nil)
	}
	if leftMembers, rightMembers, ok := objectPair(left, right); ok {
		return objectDetail(change.Field, leftMembers, rightMembers)
	}
	return ChangeDetail{
		Field:   change.Field,
		Summary: renderCanonical(left, valueWidth) + " -> " + renderCanonical(right, valueWidth),
	}
}

// versionSummary renders a version change the way an operator writes it,
// 4.00 -> 5.00, rather than as the contract's integer hundredths. The JSON keeps
// the integer; only the rendering converts it.
func versionSummary(field string, left, right any) (string, bool) {
	if field != "identity.version" && field != "subject.version" {
		return "", false
	}
	leftNumber, leftOK := left.(json.Number)
	rightNumber, rightOK := right.(json.Number)
	if !leftOK || !rightOK {
		return "", false
	}
	leftValue, leftErr := leftNumber.Int64()
	rightValue, rightErr := rightNumber.Int64()
	if leftErr != nil || rightErr != nil {
		return "", false
	}
	return designstate.FormatVersion(leftValue) + " -> " + designstate.FormatVersion(rightValue), true
}

// canonicalValue puts a value in its JSON form: strings, json.Number, bool, nil,
// []any, and map[string]any, and nothing else.
//
// This is what removes the pointers. It is also what makes the rendering
// deterministic, because encoding/json sorts map keys and the number form keeps
// the digits the document carries rather than a float's rendering of them.
func canonicalValue(value any) any {
	if value == nil {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("!encode-error:%v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return fmt.Sprintf("!encode-error:%v", err)
	}
	return decoded
}

func renderCanonical(value any, width int) string {
	if value == nil {
		return "null"
	}
	if text, ok := value.(string); ok {
		return clip(strconv.Quote(text), width)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("!encode-error:%v", err)
	}
	return clip(string(encoded), width)
}

// clip cuts at a rune boundary and says how much it cut. Nothing here truncates
// silently: a reader who cannot see the rest has to know there is a rest.
func clip(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	return string(runes[:width]) + fmt.Sprintf("... (%d more characters)", len(runes)-width)
}

// --- bodies --------------------------------------------------------------

// textPair reports two sides that are both text, where at least one spells more
// than one line. An absent side counts as text, so a body that appeared or
// disappeared is rendered as a patch rather than as one enormous scalar.
func textPair(left, right any) (string, string, bool) {
	leftText, leftOK := textValue(left)
	rightText, rightOK := textValue(right)
	if !leftOK || !rightOK {
		return "", "", false
	}
	if !strings.Contains(leftText, "\n") && !strings.Contains(rightText, "\n") {
		return "", "", false
	}
	return leftText, rightText, true
}

func textValue(value any) (string, bool) {
	if value == nil {
		return "", true
	}
	text, ok := value.(string)
	return text, ok
}

// textDetail renders a body as a patch: the changed lines with the unchanged
// lines around them, in the form a reviewer already reads.
func textDetail(field, left, right string, leftAbsent, rightAbsent bool) ChangeDetail {
	leftLines, rightLines := bodyLines(left), bodyLines(right)
	operations := align(leftLines, rightLines)

	var added, removed int
	for _, operation := range operations {
		switch operation.kind {
		case opAdded:
			added++
		case opRemoved:
			removed++
		}
	}
	summary := fmt.Sprintf("%s -> %s; %d removed, %d added",
		describeSize(len(leftLines), "line", "lines", leftAbsent),
		describeSize(len(rightLines), "line", "lines", rightAbsent),
		removed, added)
	return ChangeDetail{Field: field, Summary: summary, Lines: patchLines(operations, leftLines, rightLines)}
}

func bodyLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// patchLines builds unified hunks with diffContext lines of context.
//
// The whole patch is built and then cut, rather than being cut while it is
// built, so the count in the elision line is the exact number of lines a reader
// is not seeing.
func patchLines(operations []alignOp, left, right []string) []string {
	changed := make([]bool, len(operations))
	any := false
	for index, operation := range operations {
		changed[index] = operation.kind != opEqual
		any = any || changed[index]
	}
	if !any {
		return nil
	}

	var lines []string
	for start := 0; start < len(operations); {
		if !changed[start] {
			start++
			continue
		}
		// Grow the hunk over every change within two contexts of the last one, so
		// two nearby edits share a hunk rather than repeating their context.
		begin := start - diffContext
		if begin < 0 {
			begin = 0
		}
		end := start
		for scan := start; scan < len(operations); scan++ {
			if changed[scan] {
				end = scan
				continue
			}
			if scan-end > 2*diffContext {
				break
			}
		}
		stop := end + diffContext
		if stop >= len(operations) {
			stop = len(operations) - 1
		}
		lines = append(lines, hunkHeader(operations[begin:stop+1]))
		for _, operation := range operations[begin : stop+1] {
			lines = append(lines, patchLine(operation, left, right))
		}
		start = stop + 1
	}
	if len(lines) <= diffLineBudget {
		return lines
	}
	return append(lines[:diffLineBudget:diffLineBudget], fmt.Sprintf(
		"... %s not shown here; the JSON document carries both sides in full",
		pluralize(len(lines)-diffLineBudget, "more diff line", "more diff lines")))
}

func hunkHeader(operations []alignOp) string {
	leftStart, leftCount, rightStart, rightCount := 0, 0, 0, 0
	for _, operation := range operations {
		if operation.left >= 0 {
			if leftCount == 0 {
				leftStart = operation.left + 1
			}
			leftCount++
		}
		if operation.right >= 0 {
			if rightCount == 0 {
				rightStart = operation.right + 1
			}
			rightCount++
		}
	}
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@", leftStart, leftCount, rightStart, rightCount)
}

func patchLine(operation alignOp, left, right []string) string {
	switch operation.kind {
	case opRemoved:
		return "-" + displayLine(left[operation.left])
	case opAdded:
		return "+" + displayLine(right[operation.right])
	default:
		return " " + displayLine(left[operation.left])
	}
}

// displayLine quotes a line that carries control characters, so a difference
// that is only a carriage return or a tab is visible rather than being two lines
// that look identical.
func displayLine(text string) string {
	for _, r := range text {
		if r < 0x20 && r != '\t' {
			return strconv.Quote(text)
		}
	}
	return text
}

// --- arrays and objects --------------------------------------------------

func arrayPair(left, right any) ([]any, []any, bool) {
	leftEntries, leftOK := arrayEntries(left)
	rightEntries, rightOK := arrayEntries(right)
	if !leftOK || !rightOK {
		return nil, nil, false
	}
	if left == nil && right == nil {
		return nil, nil, false
	}
	return leftEntries, rightEntries, true
}

func arrayEntries(value any) ([]any, bool) {
	if value == nil {
		return nil, true
	}
	entries, ok := value.([]any)
	return entries, ok
}

func objectPair(left, right any) (map[string]any, map[string]any, bool) {
	leftMembers, leftOK := objectMembers(left)
	rightMembers, rightOK := objectMembers(right)
	if !leftOK || !rightOK || (left == nil && right == nil) {
		return nil, nil, false
	}
	return leftMembers, rightMembers, true
}

func objectMembers(value any) (map[string]any, bool) {
	if value == nil {
		return nil, true
	}
	members, ok := value.(map[string]any)
	return members, ok
}

// arrayDetail reports which entries differ and in what, rather than printing
// both arrays whole.
func arrayDetail(field string, left, right []any, leftAbsent, rightAbsent bool) ChangeDetail {
	// A short array of scalars is its own best rendering: text[].order is [1,2]
	// against [1], and one line says that better than two entry lines do.
	if whole, ok := scalarArray(left, right); ok {
		return ChangeDetail{Field: field, Summary: whole}
	}
	operations := align(encodeEntries(left), encodeEntries(right))
	pairs := pairOperations(operations)

	var changed, added, removed int
	for _, pair := range pairs {
		switch {
		case pair.left >= 0 && pair.right >= 0:
			changed++
		case pair.right >= 0:
			added++
		default:
			removed++
		}
	}
	parts := []string{}
	for _, part := range []struct {
		count int
		word  string
	}{{changed, "changed"}, {added, "added"}, {removed, "removed"}} {
		if part.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", part.count, part.word))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "no entry differs")
	}
	summary := fmt.Sprintf("%s -> %s; %s",
		describeSize(len(left), "entry", "entries", leftAbsent),
		describeSize(len(right), "entry", "entries", rightAbsent),
		strings.Join(parts, ", "))
	return ChangeDetail{Field: field, Summary: summary, Lines: entryLines("", left, right, pairs, 0)}
}

// scalarArray renders two short arrays of scalars whole.
func scalarArray(left, right []any) (string, bool) {
	for _, entries := range [][]any{left, right} {
		for _, entry := range entries {
			switch entry.(type) {
			case []any, map[string]any:
				return "", false
			}
		}
	}
	leftText, rightText := renderCanonical(anyArray(left), scalarArrayWidth), renderCanonical(anyArray(right), scalarArrayWidth)
	if strings.Contains(leftText, "more characters") || strings.Contains(rightText, "more characters") {
		return "", false
	}
	return leftText + " -> " + rightText, true
}

// anyArray keeps a nil slice rendering as null rather than as [], because a
// field that is absent and a field that is empty are different statements.
func anyArray(entries []any) any {
	if entries == nil {
		return nil
	}
	return entries
}

// entryLines renders the differing entries, descending into a nested array once
// so that a wording path grouped by text box reports the box and the entry.
func entryLines(prefix string, left, right []any, pairs []entryPair, depth int) []string {
	var lines []string
	for index, pair := range pairs {
		if index >= entryBudget {
			lines = append(lines, fmt.Sprintf(
				"%s... %s not shown here; the JSON document lists every one",
				indexPrefix(prefix), pluralize(len(pairs)-entryBudget, "more differing entry", "more differing entries")))
			return lines
		}
		label := prefix + entryLabel(pair)
		switch {
		case pair.left < 0:
			lines = append(lines, fmt.Sprintf("%s added: %s", label, renderCanonical(right[pair.right], valueWidth)))
		case pair.right < 0:
			lines = append(lines, fmt.Sprintf("%s removed: %s", label, renderCanonical(left[pair.left], valueWidth)))
		default:
			lines = append(lines, changedEntryLines(label, left[pair.left], right[pair.right], depth)...)
		}
	}
	return lines
}

func indexPrefix(prefix string) string {
	if prefix == "" {
		return ""
	}
	return prefix + " "
}

func changedEntryLines(label string, left, right any, depth int) []string {
	leftMembers, rightMembers, isObject := objectPair(left, right)
	if isObject {
		lines, _ := memberLines(label, leftMembers, rightMembers)
		return lines
	}
	leftEntries, rightEntries, isArray := arrayPair(left, right)
	if isArray && depth+1 < nestingDepth {
		nested := entryLines(label, leftEntries, rightEntries,
			pairOperations(align(encodeEntries(leftEntries), encodeEntries(rightEntries))), depth+1)
		if len(leftEntries) != len(rightEntries) {
			nested = append([]string{fmt.Sprintf("%s %d entries -> %d entries",
				label, len(leftEntries), len(rightEntries))}, nested...)
		}
		return nested
	}
	return []string{fmt.Sprintf("%s %s -> %s", label, renderCanonical(left, valueWidth), renderCanonical(right, valueWidth))}
}

// memberLines names the members of one entry that differ, which is what turns
// three dumped mapping structs into three lines each naming one path. It reports
// how many members differ, including any it did not print.
func memberLines(label string, left, right map[string]any) ([]string, int) {
	var lines []string
	differing := 0
	for _, key := range unionKeys(left, right) {
		leftValue, rightValue := left[key], right[key]
		if encodeEntry(leftValue) == encodeEntry(rightValue) {
			continue
		}
		differing++
		if differing > memberBudget {
			continue
		}
		lines = append(lines, strings.TrimPrefix(fmt.Sprintf("%s %s: %s -> %s", label, key,
			renderCanonical(leftValue, valueWidth), renderCanonical(rightValue, valueWidth)), " "))
	}
	if differing > memberBudget {
		lines = append(lines, strings.TrimPrefix(fmt.Sprintf("%s ... %s differ, not shown here",
			label, pluralize(differing-memberBudget, "more member", "more members")), " "))
	}
	if len(lines) == 0 {
		// Two entries the alignment separated whose members all encode alike is
		// only reachable through a key ordering the canonical form removes, so
		// this states the pair rather than printing nothing.
		lines = append(lines, strings.TrimPrefix(fmt.Sprintf("%s %s -> %s", label,
			renderCanonical(left, valueWidth), renderCanonical(right, valueWidth)), " "))
	}
	return lines, differing
}

// objectDetail renders a changed object field as its differing members.
func objectDetail(field string, left, right map[string]any) ChangeDetail {
	lines, differing := memberLines("", left, right)
	return ChangeDetail{
		Field:   field,
		Summary: pluralize(differing, "member differs", "members differ"),
		Lines:   lines,
	}
}

func unionKeys(left, right map[string]any) []string {
	seen := make(map[string]struct{}, len(left)+len(right))
	for _, members := range []map[string]any{left, right} {
		for key := range members {
			seen[key] = struct{}{}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func entryLabel(pair entryPair) string {
	switch {
	case pair.left < 0:
		return fmt.Sprintf("[%d]", pair.right)
	case pair.right < 0:
		return fmt.Sprintf("[%d]", pair.left)
	case pair.left == pair.right:
		return fmt.Sprintf("[%d]", pair.left)
	default:
		return fmt.Sprintf("[%d->%d]", pair.left, pair.right)
	}
}

func describeSize(count int, singular, plural string, absent bool) string {
	if absent {
		return "absent"
	}
	return pluralize(count, singular, plural)
}

// pluralize keeps the counted nouns readable. A rendering that says "1 lines"
// invites the reader to wonder whether the count is right.
func pluralize(count int, singular, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func encodeEntries(entries []any) []string {
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		keys = append(keys, encodeEntry(entry))
	}
	return keys
}

func encodeEntry(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("!encode-error:%v", err)
	}
	return string(encoded)
}

// --- alignment -----------------------------------------------------------

const (
	opEqual = iota
	opRemoved
	opAdded
)

type alignOp struct {
	kind  int
	left  int
	right int
}

// entryPair is one difference between two arrays: a changed entry carries both
// indexes, an added one only the right, a removed one only the left.
type entryPair struct {
	left  int
	right int
}

// align is a longest-common-subsequence alignment of two key sequences.
//
// It is written here rather than taken from a dependency because it is thirty
// lines, because the repository prefers to own what it depends on for output it
// publishes, and because the property that matters - the same two inputs produce
// the same alignment every run - is easier to guarantee in code that is read
// than in code that is fetched.
//
// Past alignmentBudget cells the alignment is positional instead. That is a
// worse diff on a large body, and it is bounded and still deterministic, which
// an unbounded quadratic table on a ten-thousand-line body is not.
func align(left, right []string) []alignOp {
	if len(left)*len(right) > alignmentBudget {
		return positionalAlign(left, right)
	}
	lengths := make([][]int, len(left)+1)
	for index := range lengths {
		lengths[index] = make([]int, len(right)+1)
	}
	for leftIndex := len(left) - 1; leftIndex >= 0; leftIndex-- {
		for rightIndex := len(right) - 1; rightIndex >= 0; rightIndex-- {
			if left[leftIndex] == right[rightIndex] {
				lengths[leftIndex][rightIndex] = lengths[leftIndex+1][rightIndex+1] + 1
				continue
			}
			if lengths[leftIndex+1][rightIndex] >= lengths[leftIndex][rightIndex+1] {
				lengths[leftIndex][rightIndex] = lengths[leftIndex+1][rightIndex]
				continue
			}
			lengths[leftIndex][rightIndex] = lengths[leftIndex][rightIndex+1]
		}
	}

	var operations []alignOp
	leftIndex, rightIndex := 0, 0
	for leftIndex < len(left) && rightIndex < len(right) {
		switch {
		case left[leftIndex] == right[rightIndex]:
			operations = append(operations, alignOp{opEqual, leftIndex, rightIndex})
			leftIndex++
			rightIndex++
		case lengths[leftIndex+1][rightIndex] >= lengths[leftIndex][rightIndex+1]:
			operations = append(operations, alignOp{opRemoved, leftIndex, -1})
			leftIndex++
		default:
			operations = append(operations, alignOp{opAdded, -1, rightIndex})
			rightIndex++
		}
	}
	for ; leftIndex < len(left); leftIndex++ {
		operations = append(operations, alignOp{opRemoved, leftIndex, -1})
	}
	for ; rightIndex < len(right); rightIndex++ {
		operations = append(operations, alignOp{opAdded, -1, rightIndex})
	}
	return operations
}

func positionalAlign(left, right []string) []alignOp {
	var operations []alignOp
	shared := len(left)
	if len(right) < shared {
		shared = len(right)
	}
	for index := 0; index < shared; index++ {
		if left[index] == right[index] {
			operations = append(operations, alignOp{opEqual, index, index})
			continue
		}
		operations = append(operations, alignOp{opRemoved, index, -1}, alignOp{opAdded, -1, index})
	}
	for index := shared; index < len(left); index++ {
		operations = append(operations, alignOp{opRemoved, index, -1})
	}
	for index := shared; index < len(right); index++ {
		operations = append(operations, alignOp{opAdded, -1, index})
	}
	return operations
}

// pairOperations turns a removal run followed by an addition run into changed
// entries, so an entry whose one member moved reports as one changed entry
// rather than as a removal and an unrelated addition.
func pairOperations(operations []alignOp) []entryPair {
	var pairs []entryPair
	for index := 0; index < len(operations); {
		if operations[index].kind == opEqual {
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
		shared := len(removed)
		if len(added) < shared {
			shared = len(added)
		}
		for position := 0; position < shared; position++ {
			pairs = append(pairs, entryPair{removed[position], added[position]})
		}
		for position := shared; position < len(removed); position++ {
			pairs = append(pairs, entryPair{removed[position], -1})
		}
		for position := shared; position < len(added); position++ {
			pairs = append(pairs, entryPair{-1, added[position]})
		}
	}
	return pairs
}
