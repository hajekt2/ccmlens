package pub

import "testing"

func TestTextBoxCollapseKeepsOneRenderingOfRepeatedRuns(t *testing.T) {
	firstBlock := ParagraphBlock{Align: "left", SpaceAfter: 138}
	placementBlock := ParagraphBlock{Align: "left", SpaceAfter: 135}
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
