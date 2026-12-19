package statediff

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Comparing a text stream run by run.
//
// The contract spells a text stream as thirteen leaf paths - text[].order,
// text[].blocks, text[].runs, and ten run attributes from font.ref to
// color.named_color - and availability is resolved per leaf, because a package
// can declare font.decoration away and still compare font.family. That
// granularity is right for what can be compared and wrong for what is reported:
// a designer deleted one run, and a report that says so ten times, once per
// attribute list, has said it zero times.
//
// So the leaves stay the unit of availability and coverage, and the run becomes
// the unit of comparison. The runs of both sides are aligned by what each says -
// its kind, its literal characters, or the variable it names, reduced the way
// every reference is reduced - and the attribute leaves that are comparable on
// both sides are compared inside each aligned pair. The result is one Delta per
// stream for the runs and one for the blocks, each attributed to every leaf path
// it reports for, and one changed flag per leaf for the coverage table.

// wordingStream is one of the two text streams an object may carry.
type wordingStream struct {
	root  string // designstate.PathText or PathComposedText
	boxes func(designstate.Object) []designstate.TextBox
	// unplacedLead says a partial declaration on this stream also means its
	// opening unformatted literal runs state no position among the rest; see
	// unplacedRunsMeet.
	unplacedLead bool
}

var wordingStreams = []wordingStream{
	{root: designstate.PathText, boxes: func(object designstate.Object) []designstate.TextBox { return object.Text }},
	{root: designstate.PathComposedText, boxes: func(object designstate.Object) []designstate.TextBox { return object.ComposedText },
		unplacedLead: true},
}

// partialSides says which of the two documents declares a stream partial.
type partialSides struct{ left, right bool }

func (p partialSides) any() bool { return p.left || p.right }

// streamOf names the stream a wording path belongs to, and the path's leaf
// relative to the stream root: "text[].runs[].font.ref" is ("text", "runs[].font.ref").
func streamOf(path string) (wordingStream, string, bool) {
	for _, stream := range wordingStreams {
		if leaf, ok := strings.CutPrefix(path, stream.root+"[]."); ok {
			return stream, leaf, true
		}
	}
	return wordingStream{}, "", false
}

// The leaves below runs[], as the member path within a run. The order is the
// order a changed run's members are reported in.
var runAttributeLeaves = []string{
	"font.ref", "font.family", "font.point_size_pt", "font.style", "font.weight", "font.decoration",
	"color.kind", "color.rgb", "color.cmyk", "color.named_color",
}

// runEntry is one run with its place in the stream.
type runEntry struct {
	box   int64
	index int
	run   designstate.TextRun
}

func flattenRuns(boxes []designstate.TextBox, grouped bool) []runEntry {
	var entries []runEntry
	flat := 0
	for _, box := range boxes {
		for index, run := range box.Runs {
			position := flat
			if grouped {
				position = index
			}
			entries = append(entries, runEntry{box: box.Order, index: position, run: run})
			flat++
		}
	}
	return entries
}

type blockEntry struct {
	box   int64
	index int
	block designstate.ParagraphBlock
}

func flattenBlocks(boxes []designstate.TextBox, grouped bool) []blockEntry {
	var entries []blockEntry
	flat := 0
	for _, box := range boxes {
		for index, block := range box.Blocks {
			position := flat
			if grouped {
				position = index
			}
			entries = append(entries, blockEntry{box: box.Order, index: position, block: block})
			flat++
		}
	}
	return entries
}

// distinctBoxes drops each box whose runs and blocks both equal an earlier box
// of the same object, keeping the first and the order of the rest.
//
// It runs only where the box boundaries are not part of the comparison. A
// package attaches each distinct rendering of an owner once, so it shows one box
// where a repository lists a decoded row per language; flattening the
// repository's repeat beside it would read as the package truncating the wording.
// The signatures are the ones both producers collapse by, with the presentation
// and the repository's layout unit included so that only a box that says and
// looks the same is dropped. Grouped comparisons keep every box: there a repeat
// is a boundary both documents state.
func distinctBoxes(boxes []designstate.TextBox) []designstate.TextBox {
	if len(boxes) < 2 {
		return boxes
	}
	seen := make(map[string]bool, len(boxes))
	kept := make([]designstate.TextBox, 0, len(boxes))
	for _, box := range boxes {
		signature := designstate.RunsSignature(box.Runs, true) + "\x02" + designstate.BlocksSignature(box.Blocks, true)
		if seen[signature] {
			continue
		}
		seen[signature] = true
		kept = append(kept, box)
	}
	return kept
}

// wordingOutcome is what comparing one stream produced: which leaves differ, and
// the changes that report it.
type wordingOutcome struct {
	changedLeaves map[string]bool
	changes       []Change
}

// compareWording compares one stream of two objects over the leaves that are
// comparable on both sides, which the caller resolved. grouped says the box
// boundaries are part of the comparison, as compareObjects settles it.
// partial says which side declares the stream partial. Either one makes both
// sides' literal runs compare without their whitespace: the reduced fidelity
// one source proved - wording stored without word boundaries - must not report
// itself as a wording difference against a source that stores the spaces. It
// is a comparison step only, and every reported value stays as stored.
func (e *engine) compareWording(stream wordingStream, leftObject, rightObject designstate.Object,
	comparable map[string]bool, grouped bool, partial partialSides) wordingOutcome {

	outcome := wordingOutcome{changedLeaves: map[string]bool{}}
	leftBoxes, rightBoxes := stream.boxes(leftObject), stream.boxes(rightObject)
	if !grouped {
		leftBoxes, rightBoxes = distinctBoxes(leftBoxes), distinctBoxes(rightBoxes)
	}

	if comparable["blocks"] {
		if change, changed := e.blocksChange(stream, leftBoxes, rightBoxes, grouped); changed {
			outcome.changedLeaves["blocks"] = true
			outcome.changes = append(outcome.changes, change)
		}
	}

	var attributes []string
	for _, leaf := range runAttributeLeaves {
		if comparable["runs[]."+leaf] {
			attributes = append(attributes, leaf)
		}
	}
	if !comparable["runs"] && len(attributes) == 0 {
		return outcome
	}
	change, changedLeaves := e.runsChange(stream, leftBoxes, rightBoxes, grouped, comparable["runs"], attributes, partial)
	for leaf := range changedLeaves {
		outcome.changedLeaves[leaf] = true
	}
	if len(changedLeaves) > 0 {
		outcome.changes = append(outcome.changes, change)
	}
	return outcome
}

// runsChange aligns the runs and compares the comparable attributes inside each
// aligned pair. It returns the change and the set of leaves that differ, keyed
// as "runs" and "runs[].<attribute>". A partial declaration on either side
// strips the whitespace from both sides' literal runs before they are aligned
// and compared; when no attribute leaf is comparable, alignment happens over
// coalesced stretches of adjacent literals rather than single runs - see
// runsChangeNormalized.
func (e *engine) runsChange(stream wordingStream, leftBoxes, rightBoxes []designstate.TextBox,
	grouped, runsComparable bool, attributes []string, partial partialSides) (Change, map[string]bool) {

	normalize := partial.any()
	if normalize && runsComparable && len(attributes) == 0 {
		// Coalescing destroys the one-to-one run correspondence the attribute
		// leaves are compared through, so a pair that still compares run
		// presentation stays on per-run keys. Every source that declares
		// partial stores no presentation beside its characters, which is
		// what makes this reachable at all; see runsChangeNormalized for the
		// reason the coalescing exists.
		return e.runsChangeNormalized(stream, leftBoxes, rightBoxes, grouped, partial)
	}

	leftRuns, rightRuns := flattenRuns(leftBoxes, grouped), flattenRuns(rightBoxes, grouped)
	// Two reference modes, each settled over both whole lists the way refMode
	// settles one: by id only where every reference of that kind on both sides
	// carries one. A run's variable and its named colour are different
	// references stated by different readers, so one mode cannot serve both - a
	// package names a colour without an id while numbering every variable.
	byID := e.options.Lineage == SameLineage && runsNumbered(leftRuns) && runsNumbered(rightRuns)
	colorsByID := e.options.Lineage == SameLineage && namedColorsNumbered(leftRuns) && namedColorsNumbered(rightRuns)
	modes := refModes{variable: byID, namedColor: colorsByID}

	// What a run is aligned by. Where the run list itself is comparable that is
	// what the run says; where only attributes are, it is the attributes, which
	// is the most the two documents agree to know about a run. A normalized
	// comparison aligns by the normalized wording, so a spaced run and its
	// space-less spelling of the same words meet.
	key := func(entry runEntry) string {
		var parts []string
		if grouped {
			parts = append(parts, fmt.Sprintf("box %d", entry.box))
		}
		if runsComparable {
			parts = append(parts, e.runIdentityKey(normalizedRun(entry.run, normalize), byID))
		} else {
			for _, leaf := range attributes {
				parts = append(parts, e.runAttributeKey(entry.run, leaf, modes))
			}
		}
		return strings.Join(parts, "|")
	}
	side := func(runs []runEntry, boxes []designstate.TextBox) listSide {
		result := listSide{absent: len(boxes) == 0}
		for _, entry := range runs {
			result.entries = append(result.entries, entry.run)
			result.keys = append(result.keys, key(entry))
			result.indexes = append(result.indexes, entry.index)
			if grouped {
				result.boxes = append(result.boxes, entry.box)
			}
		}
		return result
	}
	left, right := side(leftRuns, leftBoxes), side(rightRuns, rightBoxes)

	changedLeaves := map[string]bool{}
	spec := deltaSpec{
		kind:           DeltaRuns,
		identity:       func(entry any) any { return runIdentity(entry.(designstate.TextRun)) },
		changesOnEqual: true,
		pairable: func(left, right listSide, leftPos, rightPos int) bool {
			// A literal and a variable are different things, not one thing that
			// changed; and a run does not move across a box boundary the
			// comparison is keeping.
			if left.entries[leftPos].(designstate.TextRun).Kind != right.entries[rightPos].(designstate.TextRun).Kind {
				return false
			}
			return left.boxes == nil || left.boxes[leftPos] == right.boxes[rightPos]
		},
		changes: func(leftEntry, rightEntry any) []Change {
			leftRun, rightRun := leftEntry.(designstate.TextRun), rightEntry.(designstate.TextRun)
			var changes []Change
			if runsComparable {
				if leftRun.Kind != rightRun.Kind {
					changes = append(changes, Change{Field: "kind", Left: leftRun.Kind, Right: rightRun.Kind})
				}
				if normalizedRun(leftRun, normalize).Text != normalizedRun(rightRun, normalize).Text {
					changes = append(changes, Change{Field: "text", Left: leftRun.Text, Right: rightRun.Text})
				}
				if encodeValue(e.reduceRef(leftRun.Variable, byID)) != encodeValue(e.reduceRef(rightRun.Variable, byID)) {
					changes = append(changes, Change{Field: "variable", Left: leftRun.Variable, Right: rightRun.Variable})
				}
				if len(changes) > 0 {
					changedLeaves["runs"] = true
				}
			}
			for _, leaf := range attributes {
				if e.runAttributeEqual(leftRun, rightRun, leaf, modes) {
					continue
				}
				changedLeaves["runs[]."+leaf] = true
				changes = append(changes, Change{Field: leaf, Left: runAttribute(leftRun, leaf), Right: runAttribute(rightRun, leaf)})
			}
			return changes
		},
	}
	delta := buildDelta(left, right, spec)
	if delta.Removed > 0 || delta.Added > 0 {
		if runsComparable {
			changedLeaves["runs"] = true
		} else {
			// Without the run list the alignment is on attributes, so a run only
			// one side holds is a difference in those attributes.
			for _, leaf := range attributes {
				changedLeaves["runs[]."+leaf] = true
			}
		}
	}

	change := Change{Field: stream.root + "[].runs", Delta: &delta}
	// Fields is stated only where the change reports for more than its own
	// path; "the runs changed" needs no second list saying so.
	if leaves := orderedLeaves(changedLeaves); len(leaves) > 1 || (len(leaves) == 1 && leaves[0] != "runs") {
		for _, leaf := range leaves {
			change.Fields = append(change.Fields, stream.root+"[]."+leaf)
		}
	}
	if e.options.IncludeFullValues {
		change.Left = runProjection(leftBoxes, grouped, func(run designstate.TextRun) designstate.TextRun { return run })
		change.Right = runProjection(rightBoxes, grouped, func(run designstate.TextRun) designstate.TextRun { return run })
	}
	return change, changedLeaves
}

// wordingSegment is one alignment unit of a normalized wording comparison: a
// variable run stands alone, and a stretch of adjacent literal runs coalesces
// into the characters both sides can prove. The record form behind partial
// stores its pieces at boundaries of its own - one per storage piece, where a
// repository splits runs at formatting boundaries - so no single run's key
// matches and a per-run alignment reports removals and additions over equal
// words. Coalescing compares the wording the way the declaring source can
// state it: as joined characters with word boundaries implicit.
type wordingSegment struct {
	variable   bool
	run        designstate.TextRun // set on a variable segment
	text       string              // stored characters, joined on a literal stretch
	norm       string              // whitespace-free characters, joined likewise
	firstIndex int                 // flattened position of the stretch's first run
	box        int64
}

// wordingSegments folds flattened runs into alignment units. Literal stretches
// never cross a box boundary while boxes are part of the comparison, and a
// stretch whose whitespace-free characters are empty - pure spacing - is
// dropped entirely: spacing is exactly what the declaring source stores
// nothing of, so it sits below the fidelity the comparison is meeting.
func wordingSegments(runs []runEntry, grouped bool) []wordingSegment {
	segments := make([]wordingSegment, 0, len(runs))
	for _, entry := range runs {
		if entry.run.Kind == designstate.RunVariable {
			segments = append(segments, wordingSegment{variable: true, run: entry.run,
				firstIndex: entry.index, box: entry.box})
			continue
		}
		norm := normalizedRun(entry.run, true).Text
		if norm == "" {
			continue
		}
		if last := len(segments) - 1; last >= 0 && !segments[last].variable &&
			(!grouped || segments[last].box == entry.box) {
			segments[last].text += entry.run.Text
			segments[last].norm += norm
			continue
		}
		segments = append(segments, wordingSegment{text: entry.run.Text, norm: norm,
			firstIndex: entry.index, box: entry.box})
	}
	return segments
}

// runsChangeNormalized is runsChange for the normalized fidelity: alignment
// and equality work on coalesced literal stretches beside standalone variable
// runs, so differently chunked spellings of one wording meet. A changed pair
// still reports both sides' stored characters; the coalescing is an alignment
// decision and never a rewrite of either document.
func (e *engine) runsChangeNormalized(stream wordingStream, leftBoxes, rightBoxes []designstate.TextBox,
	grouped bool, partial partialSides) (Change, map[string]bool) {

	leftRuns, rightRuns := flattenRuns(leftBoxes, grouped), flattenRuns(rightBoxes, grouped)
	byID := e.options.Lineage == SameLineage && runsNumbered(leftRuns) && runsNumbered(rightRuns)
	if stream.unplacedLead && !grouped && partial.left != partial.right {
		declaring, other := rightRuns, leftRuns
		if partial.left {
			declaring, other = leftRuns, rightRuns
		}
		if e.unplacedRunsMeet(declaring, other, byID) {
			return Change{Field: stream.root + "[].runs"}, map[string]bool{}
		}
	}
	leftSegs, rightSegs := wordingSegments(leftRuns, grouped), wordingSegments(rightRuns, grouped)

	key := func(segment wordingSegment) string {
		var parts []string
		if grouped {
			parts = append(parts, fmt.Sprintf("box %d", segment.box))
		}
		if segment.variable {
			parts = append(parts, e.runIdentityKey(segment.run, byID))
		} else {
			parts = append(parts, encodeValue(reducedRun{Kind: designstate.RunLiteral, Text: segment.norm}))
		}
		return strings.Join(parts, "|")
	}
	side := func(segments []wordingSegment, absent bool) listSide {
		result := listSide{absent: absent}
		for _, segment := range segments {
			if segment.variable {
				result.entries = append(result.entries, segment.run)
			} else {
				result.entries = append(result.entries, designstate.TextRun{Kind: designstate.RunLiteral, Text: segment.text})
			}
			result.keys = append(result.keys, key(segment))
			result.indexes = append(result.indexes, segment.firstIndex)
			if grouped {
				result.boxes = append(result.boxes, segment.box)
			}
		}
		return result
	}
	left, right := side(leftSegs, len(leftBoxes) == 0), side(rightSegs, len(rightBoxes) == 0)

	changedLeaves := map[string]bool{}
	spec := deltaSpec{
		kind:           DeltaRuns,
		identity:       func(entry any) any { return entry },
		changesOnEqual: true,
		pairable: func(left, right listSide, leftPos, rightPos int) bool {
			leftSegment := left.entries[leftPos].(designstate.TextRun)
			rightSegment := right.entries[rightPos].(designstate.TextRun)
			if (leftSegment.Kind == designstate.RunVariable) != (rightSegment.Kind == designstate.RunVariable) {
				return false
			}
			return left.boxes == nil || left.boxes[leftPos] == right.boxes[rightPos]
		},
		changes: func(leftEntry, rightEntry any) []Change {
			leftSegment, rightSegment := leftEntry.(designstate.TextRun), rightEntry.(designstate.TextRun)
			if leftSegment.Kind != designstate.RunVariable &&
				normalizedRun(leftSegment, true).Text == normalizedRun(rightSegment, true).Text {
				return nil
			}
			var changes []Change
			if leftSegment.Kind != rightSegment.Kind {
				changes = append(changes, Change{Field: "kind", Left: leftSegment.Kind, Right: rightSegment.Kind})
			}
			if leftSegment.Kind == designstate.RunVariable {
				if encodeValue(e.reduceRef(leftSegment.Variable, byID)) != encodeValue(e.reduceRef(rightSegment.Variable, byID)) {
					changes = append(changes, Change{Field: "variable", Left: leftSegment.Variable, Right: rightSegment.Variable})
				}
			} else if leftSegment.Text != rightSegment.Text || normalizedRun(leftSegment, true).Text != normalizedRun(rightSegment, true).Text {
				changes = append(changes, Change{Field: "text", Left: leftSegment.Text, Right: rightSegment.Text})
			}
			if len(changes) > 0 {
				changedLeaves["runs"] = true
			}
			return changes
		},
	}
	delta := buildDelta(left, right, spec)
	if delta.Removed > 0 || delta.Added > 0 {
		changedLeaves["runs"] = true
	}

	change := Change{Field: stream.root + "[].runs", Delta: &delta}
	if changedLeaves["runs"] {
		change.Fields = append(change.Fields, stream.root+"[].runs")
	}
	if e.options.IncludeFullValues {
		change.Left = runProjection(leftBoxes, grouped, func(run designstate.TextRun) designstate.TextRun { return run })
		change.Right = runProjection(rightBoxes, grouped, func(run designstate.TextRun) designstate.TextRun { return run })
	}
	return change, changedLeaves
}

// unplacedRunsMeet reports whether two runs lists say the same wording once the
// declaring side's unplaced runs are allowed to sit anywhere.
//
// A composed stream a source declares partial carries two reductions. The
// first is the missing word boundaries the whitespace-free comparison meets.
// The second is position: the declaring source composes the characters it
// recovered without a text box ahead of the runs it read formatted, because the
// record that stores them states no place among that drawing. Those runs are
// the declaring side's opening literal runs with no font and no colour - the
// presentation a text box would have given them - and the comparison meets
// that fidelity by asking whether the other side is exactly the declaring
// side's remaining runs, in order, with each unplaced run's characters
// inserted whole somewhere among them. The unplaced runs keep their own stored
// order, and a run's characters never straddle a variable, because both
// sources draw them as one literal piece.
//
// It answers yes or no and never rewrites a report: a no leaves the ordinary
// alignment to describe the difference as before. The search is a table of
// remaining-run tokens by unplaced runs, bounded by unplacedSearchLimit; a pair
// past the bound gets the ordinary alignment, which never hides a difference.
func (e *engine) unplacedRunsMeet(declaring, other []runEntry, byID bool) bool {
	lead := 0
	for lead < len(declaring) {
		run := declaring[lead].run
		if run.Kind != designstate.RunLiteral || run.Font != nil || run.Color != nil {
			break
		}
		lead++
	}
	if lead == 0 {
		return false
	}
	var pieces [][]wordingToken
	total := 0
	for index := range declaring[:lead] {
		// A piece that is pure spacing is below the fidelity being met, as it is
		// in wordingSegments.
		if piece := e.wordingTokens(declaring[index:index+1], byID); len(piece) > 0 {
			pieces = append(pieces, piece)
			total += len(piece)
		}
	}
	placed := e.wordingTokens(declaring[lead:], byID)
	target := e.wordingTokens(other, byID)
	if len(target) != len(placed)+total {
		return false
	}
	columns := len(pieces) + 1
	if (len(placed)+1)*columns > unplacedSearchLimit {
		return false
	}
	// reach[j*columns+p]: the first j placed tokens and the first p pieces,
	// interleaved, spell the first j+consumed[p] target tokens.
	consumed := make([]int, columns)
	for p, piece := range pieces {
		consumed[p+1] = consumed[p] + len(piece)
	}
	reach := make([]bool, (len(placed)+1)*columns)
	reach[0] = true
	for j := 0; j <= len(placed); j++ {
		for p := 0; p < columns; p++ {
			if !reach[j*columns+p] {
				continue
			}
			at := j + consumed[p]
			if j < len(placed) && target[at] == placed[j] {
				reach[(j+1)*columns+p] = true
			}
			if p < len(pieces) && tokensAt(target, at, pieces[p]) {
				reach[j*columns+p+1] = true
			}
		}
	}
	return reach[len(reach)-1]
}

// unplacedSearchLimit bounds the table unplacedRunsMeet fills, in cells. It is
// resource policy, well above the table size a design text needs.
const unplacedSearchLimit = 1 << 24

// wordingToken is one unit of a normalized wording: a literal's character
// without whitespace, or a variable run whole.
type wordingToken struct {
	variable bool
	value    string
}

// wordingTokens spells runs as tokens: the whitespace-free characters of every
// literal run, and one token per other run keyed by what it names, the way
// runIdentityKey keys it.
func (e *engine) wordingTokens(runs []runEntry, byID bool) []wordingToken {
	var tokens []wordingToken
	for _, entry := range runs {
		if entry.run.Kind != designstate.RunLiteral {
			tokens = append(tokens, wordingToken{variable: true, value: e.runIdentityKey(entry.run, byID)})
			continue
		}
		for _, r := range normalizedRun(entry.run, true).Text {
			tokens = append(tokens, wordingToken{value: string(r)})
		}
	}
	return tokens
}

// tokensAt reports whether target holds piece starting at at.
func tokensAt(target []wordingToken, at int, piece []wordingToken) bool {
	if at+len(piece) > len(target) {
		return false
	}
	for index, token := range piece {
		if target[at+index] != token {
			return false
		}
	}
	return true
}

// orderedLeaves lists changed leaves in the contract's order: the run list first,
// then the attributes as runAttributeLeaves spells them.
func orderedLeaves(changed map[string]bool) []string {
	var leaves []string
	if changed["runs"] {
		leaves = append(leaves, "runs")
	}
	for _, leaf := range runAttributeLeaves {
		if changed["runs[]."+leaf] {
			leaves = append(leaves, "runs[]."+leaf)
		}
	}
	return leaves
}

// blocksChange aligns the paragraph blocks by their whole value and reports the
// differing members of a changed one.
func (e *engine) blocksChange(stream wordingStream, leftBoxes, rightBoxes []designstate.TextBox,
	grouped bool) (Change, bool) {

	side := func(boxes []designstate.TextBox) listSide {
		result := listSide{absent: len(boxes) == 0}
		for _, entry := range flattenBlocks(boxes, grouped) {
			result.entries = append(result.entries, entry.block)
			key := encodeValue(entry.block)
			if grouped {
				key = fmt.Sprintf("box %d|%s", entry.box, key)
			}
			result.keys = append(result.keys, key)
			result.indexes = append(result.indexes, entry.index)
			if grouped {
				result.boxes = append(result.boxes, entry.box)
			}
		}
		return result
	}
	left, right := side(leftBoxes), side(rightBoxes)
	if encodeValue(left.keys) == encodeValue(right.keys) {
		return Change{}, false
	}
	delta := buildDelta(left, right, deltaSpec{
		kind:    DeltaBlocks,
		changes: memberChanges,
		pairable: func(left, right listSide, leftPos, rightPos int) bool {
			return left.boxes == nil || left.boxes[leftPos] == right.boxes[rightPos]
		},
	})
	change := Change{Field: stream.root + "[].blocks", Delta: &delta}
	if e.options.IncludeFullValues {
		change.Left = boxProjection(leftBoxes, grouped, func(box designstate.TextBox) []designstate.ParagraphBlock { return box.Blocks })
		change.Right = boxProjection(rightBoxes, grouped, func(box designstate.TextBox) []designstate.ParagraphBlock { return box.Blocks })
	}
	return change, true
}

// runIdentity is what a run says, without its attributes: the value a context or
// changed operation carries.
func runIdentity(run designstate.TextRun) designstate.TextRun {
	return designstate.TextRun{Kind: run.Kind, Text: run.Text, Variable: run.Variable}
}

func (e *engine) runIdentityKey(run designstate.TextRun, byID bool) string {
	return encodeValue(reducedRun{Kind: run.Kind, Text: run.Text, Variable: e.reduceRef(run.Variable, byID)})
}

// refModes is the reference mode per kind of reference a run carries.
type refModes struct {
	// variable and namedColor are the two reference kinds a run carries, each
	// settled over both whole lists.
	variable   bool
	namedColor bool
}

// normalizedRun reduces one run for a comparison either side declared partial:
// a literal run loses its whitespace, so wording stored without word boundaries
// compares against the same words stored with them. Variable runs name a value
// rather than spell one and are returned untouched. It is used for alignment
// keys and for the equality decision only; every reported value is the stored
// one.
func normalizedRun(run designstate.TextRun, normalize bool) designstate.TextRun {
	if !normalize || run.Kind != designstate.RunLiteral {
		return run
	}
	text := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, run.Text)
	return designstate.TextRun{Kind: run.Kind, Text: text, Variable: run.Variable}
}

func runsNumbered(runs []runEntry) bool {
	for _, entry := range runs {
		if entry.run.Variable != nil && entry.run.Variable.OI == 0 {
			return false
		}
	}
	return true
}

func namedColorsNumbered(runs []runEntry) bool {
	for _, entry := range runs {
		if entry.run.Color != nil && entry.run.Color.NamedColor != nil && entry.run.Color.NamedColor.OI == 0 {
			return false
		}
	}
	return true
}

// runAttribute reads one attribute leaf off a run, in the contract's shape.
func runAttribute(run designstate.TextRun, leaf string) any {
	switch leaf {
	case "font.ref":
		if run.Font == nil {
			return nil
		}
		return &run.Font.Ref
	case "font.family":
		return fontString(run, func(font designstate.Font) string { return font.Family })
	case "font.point_size_pt":
		return fontString(run, func(font designstate.Font) string { return font.PointSizePT })
	case "font.style":
		return fontString(run, func(font designstate.Font) string { return font.Style })
	case "font.decoration":
		return fontString(run, func(font designstate.Font) string { return font.Decoration })
	case "font.weight":
		if run.Font == nil {
			return nil
		}
		return run.Font.Weight
	case "color.kind":
		if run.Color == nil {
			return nil
		}
		return run.Color.Kind
	case "color.rgb":
		if run.Color == nil || run.Color.RGB == nil {
			return nil
		}
		return run.Color.RGB
	case "color.cmyk":
		if run.Color == nil || run.Color.CMYK == nil {
			return nil
		}
		return run.Color.CMYK
	case "color.named_color":
		if run.Color == nil {
			return nil
		}
		return run.Color.NamedColor
	}
	return nil
}

func fontString(run designstate.TextRun, read func(designstate.Font) string) any {
	if run.Font == nil {
		return nil
	}
	return read(*run.Font)
}

// runAttributeEqual compares one attribute of two aligned runs. A font
// reference is equal under either spelling of the same font, a named colour
// under the reference mode the comparison settled on, and everything else by
// its canonical encoding.
func (e *engine) runAttributeEqual(left, right designstate.TextRun, leaf string, modes refModes) bool {
	switch leaf {
	case "font.ref":
		return fontRefEquivalent(fontRefOf(left), fontRefOf(right))
	case "color.named_color":
		leftRef, _ := runAttribute(left, leaf).(*designstate.Ref)
		rightRef, _ := runAttribute(right, leaf).(*designstate.Ref)
		return encodeValue(e.reduceRef(leftRef, modes.namedColor)) == encodeValue(e.reduceRef(rightRef, modes.namedColor))
	}
	return encodeValue(runAttribute(left, leaf)) == encodeValue(runAttribute(right, leaf))
}

func fontRefOf(run designstate.TextRun) *designstate.Ref {
	if run.Font == nil {
		return nil
	}
	return &run.Font.Ref
}

// runAttributeKey reduces one attribute to an alignment key, for the case where
// the run list itself is not comparable and runs can only be aligned by their
// attributes. A font reference keys by name there, which is the spelling both
// sources state.
func (e *engine) runAttributeKey(run designstate.TextRun, leaf string, modes refModes) string {
	switch leaf {
	case "font.ref":
		ref := fontRefOf(run)
		if ref == nil {
			return "null"
		}
		return ref.ObjectType + ":" + ref.Name
	case "color.named_color":
		ref, _ := runAttribute(run, leaf).(*designstate.Ref)
		return encodeValue(e.reduceRef(ref, modes.namedColor))
	}
	return encodeValue(runAttribute(run, leaf))
}

// wordingValue projects one wording path out of an object whole. It is what a
// duplicate group compares by, where no pairing exists to align runs across, and
// what the box-order leaf reads.
func wordingValue(object designstate.Object, path string, grouped bool) any {
	if composedPath, isComposed := strings.CutPrefix(path, designstate.PathComposedText); isComposed {
		return wordingValueOf(object.ComposedText, designstate.PathText+composedPath, false)
	}
	return wordingValueOf(object.Text, path, grouped)
}

func wordingValueOf(boxes []designstate.TextBox, path string, grouped bool) any {
	switch path {
	case textBoxOrderPath:
		orders := make([]int64, 0, len(boxes))
		for _, box := range boxes {
			orders = append(orders, box.Order)
		}
		if len(orders) == 0 {
			return nil
		}
		return orders
	case "text[].blocks":
		return boxProjection(boxes, grouped, func(box designstate.TextBox) []designstate.ParagraphBlock {
			return box.Blocks
		})
	case "text[].runs":
		return runProjection(boxes, grouped, runIdentity)
	}
	if leaf, ok := strings.CutPrefix(path, "text[].runs[]."); ok {
		return runProjection(boxes, grouped, func(run designstate.TextRun) any { return runAttribute(run, leaf) })
	}
	return nil
}

// runProjection maps every run of an object, keeping the box boundaries when
// they are comparable and dropping them when they are not. An object with no
// wording yields nil rather than an empty list, so that "no wording" and "one
// empty box" are different values.
func runProjection[T any](boxes []designstate.TextBox, grouped bool, project func(designstate.TextRun) T) any {
	if len(boxes) == 0 {
		return nil
	}
	if grouped {
		grouping := make([][]T, 0, len(boxes))
		for _, box := range boxes {
			projected := make([]T, 0, len(box.Runs))
			for _, run := range box.Runs {
				projected = append(projected, project(run))
			}
			grouping = append(grouping, projected)
		}
		return grouping
	}
	var flat []T
	for _, box := range boxes {
		for _, run := range box.Runs {
			flat = append(flat, project(run))
		}
	}
	if flat == nil {
		flat = []T{}
	}
	return flat
}

func boxProjection[T any](boxes []designstate.TextBox, grouped bool, project func(designstate.TextBox) []T) any {
	if len(boxes) == 0 {
		return nil
	}
	if grouped {
		grouping := make([][]T, 0, len(boxes))
		for _, box := range boxes {
			grouping = append(grouping, project(box))
		}
		return grouping
	}
	var flat []T
	for _, box := range boxes {
		flat = append(flat, project(box)...)
	}
	if flat == nil {
		flat = []T{}
	}
	return flat
}

// textFields are the wording paths, listed rather than derived.
//
// They are leaves of the contract and each is resolved separately, which is what
// lets a package declare only color.named_color unavailable and still have its
// run colours compared. Deriving them by reflection would have to decide that a
// Ref is a leaf and a Color is not, which is a rule about these four types and
// not about the contract.
func textFields() []comparedField {
	paths := []string{textBoxOrderPath, "text[].blocks", "text[].runs"}
	for _, leaf := range runAttributeLeaves {
		paths = append(paths, "text[].runs[]."+leaf)
	}
	// The composed stream is compared on the same leaves, and it is a different
	// question rather than a wider answer to the same one: text is what an owner
	// authored, composed_text is what is drawn when it composes, which includes
	// the wording of every reusable component placed on it. Most of a page's
	// composed runs can come from library components, which a package has no class
	// for and which therefore pair with nothing - so without this member a wording
	// change confined to a component is invisible to a repository-to-package diff.
	// There is no composed_text[].order beside text[].order. Both producers
	// publish the composition as exactly one box, because the composition is one
	// sequence and neither source carries a box boundary inside it that the
	// other does; a member comparing [1] against [1] on every owner would be a
	// comparison that cannot report anything.
	composed := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == textBoxOrderPath {
			continue
		}
		composed = append(composed, designstate.PathComposedText+strings.TrimPrefix(path, designstate.PathText))
	}
	paths = append(paths, composed...)
	fields := make([]comparedField, 0, len(paths))
	for _, path := range paths {
		fields = append(fields, comparedField{path: path, family: familyContent})
	}
	return fields
}

// textBoxOrderPath is the grouping gate. Where either document declares it
// unavailable the boxes are not comparable and the flat run sequence is, so the
// comparison is of the wording rather than of how the wording was packed. A
// package declares it because it attaches an owner's runs to the owner rather
// than to a distinguishable box.
const textBoxOrderPath = "text[].order"
