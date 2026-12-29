package pub

import (
	"strconv"
	"testing"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

func TestTextBoxCollapseKeepsOneRenderingOfRepeatedRuns(t *testing.T) {
	firstBlock := ParagraphBlock{ParagraphBlock: designstate.ParagraphBlock{Align: "left", SpaceAfter: 138}}
	placementBlock := ParagraphBlock{ParagraphBlock: designstate.ParagraphBlock{Align: "left", SpaceAfter: 135}}
	runs := []TextRun{{Kind: "literal", Text: "same"}}

	var collapse textBoxCollapse[int]
	collapse.addProjected(1, []ParagraphBlock{firstBlock}, true, runs, true)
	collapse.addProjected(1, []ParagraphBlock{firstBlock, placementBlock}, true, runs, true)

	if got := collapse.blocks[1]; len(got) != 1 || got[0] != firstBlock {
		t.Fatalf("repeated runs combined placement blocks: %+v", got)
	}
	if got := collapse.runs[1]; len(got) != 1 || got[0].Text != "same" {
		t.Fatalf("repeated runs were not collapsed: %+v", got)
	}

	collapse.addProjected(1, []ParagraphBlock{firstBlock}, true,
		[]TextRun{{Kind: "literal", Text: "other"}}, true)
	if len(collapse.runs[1]) != 2 || len(collapse.blocks[1]) != 1 {
		t.Fatalf("a distinct rendering was not retained independently: runs=%+v blocks=%+v",
			collapse.runs[1], collapse.blocks[1])
	}
}

// Two boxes with one wording and different details are both reported. The design
// state carries no details, so it takes the wording once.
func TestTextBoxCollapseKeepsBoxesWithOtherDetails(t *testing.T) {
	font := uint32(3)
	box := func(details designstate.RunDetails) []TextRun {
		return []TextRun{{Kind: "variable", Variable: "Date", Font: "Arial", FontOI: &font, RunDetails: details}}
	}
	format := func(pattern string) designstate.RunDetails {
		return designstate.RunDetails{Format: &designstate.RunFormat{FormatString: pattern}}
	}
	width, wider := int64(70), int64(74)
	rule, copied, other, unknown := int64(500), int64(900), int64(901), int64(902)
	ruleObject := func(oi int64, body string) PackageObject {
		id, symbol := uint32(oi), "rule"+strconv.FormatInt(oi, 10)
		return PackageObject{LocalID: &id, Code: &CodeArtifact{Kind: ruleKind, Symbol: symbol,
			Text: "_rules['" + symbol + "'] = function() { " + body + " };"}}
	}
	index := 0
	tabs := func(width *int64) designstate.RunDetails {
		return designstate.RunDetails{TabsBefore: &designstate.RunTabs{Count: 1, Width: width, Unit: "lu"}}
	}
	ruled := func(oi *int64) designstate.RunDetails {
		return designstate.RunDetails{RuleIndex: &index, RuleOI: oi}
	}

	collapse := textBoxCollapse[int]{ruleCopies: ruleCopies([]PackageObject{
		ruleObject(rule, "return 1;"), ruleObject(copied, "return 1;"), ruleObject(other, "return 2;")})}
	for _, details := range []designstate.RunDetails{
		format("dd"), format("mm"), format("dd"), format("yyyy"),
		// The width of a tab belongs to the placement.
		tabs(&width), tabs(&wider),
		// A copy of a rule is the same rule. A rule with other code, or with code
		// that is not known, is another one.
		ruled(&rule), ruled(&copied), ruled(&other), ruled(&unknown),
	} {
		collapse.addProjected(1, nil, false, box(details), true)
	}
	runs := collapse.runs[1]
	if len(runs) != 7 || runs[0].Format.FormatString != "dd" || runs[1].Format.FormatString != "mm" ||
		runs[2].Format.FormatString != "yyyy" || *runs[3].TabsBefore.Width != width || *runs[4].RuleOI != rule ||
		*runs[5].RuleOI != other || *runs[6].RuleOI != unknown {
		t.Fatalf("reported runs = %+v", runs)
	}
	for position, run := range runs {
		if run.RepeatsWording != (position > 0) {
			t.Errorf("run %d repeats wording = %t", position, run.RepeatsWording)
		}
	}
	state, ok := designStateTextBox(nil, runs, nil)
	if !ok || len(state.Runs) != 1 {
		t.Fatalf("design state runs = %+v, want the wording once", state.Runs)
	}
}
