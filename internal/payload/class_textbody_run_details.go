package payload

import "fmt"

// Text above or below the line. The opening control carries one argument, whose
// meaning is not established and which selects neither of the two.
const (
	textControlSuperscriptStart uint32 = 0xffffff10
	textControlSubscriptStart   uint32 = 0xffffff11
	textControlSuperscriptEnd   uint32 = 0xffffffc5
	textControlSubscriptEnd     uint32 = 0xffffffc6
)

// The two script positions a run can stand in.
const (
	TextScriptSuperscript = "superscript"
	TextScriptSubscript   = "subscript"
)

// TextRunDetails is what the control track says about one run beside its font
// and colour. A rule, link or script span opens at one control and ends at
// another, and it can hold several runs and cross a block.
type TextRunDetails struct {
	// RuleIndex is the entry of Accessibility.Referenced that conditions the
	// run, and Rule the identifier stored there. RuleIndex is -1 without one.
	RuleIndex int
	Rule      int32
	// Link is the hyperlink the run belongs to, or nil.
	Link *TextLink
	// Script is TextScriptSuperscript, TextScriptSubscript or empty.
	Script string
	// LineBreaks counts the forced line breaks between the run and the run
	// before it in the same block.
	LineBreaks int
	// PageBreaks counts the page breaks between the run and the run before it in
	// the same block.
	PageBreaks int
	// Tabs counts the tabs between the run and the run or break before it
	// in the same block. TabWidth is the distance in design units from the first
	// of them on the run's own line to the run. HasTabWidth is false when the run
	// has no stored position to measure to.
	Tabs        int
	TabWidth    int32
	HasTabWidth bool
	// LineBreaksAfter counts the forced line breaks between the last run of a
	// block and the end of that block. It is zero for every other run, whose
	// breaks are counted at the run that follows.
	LineBreaksAfter int
	// PageBreaksAfter counts the page breaks there.
	PageBreaksAfter int
	// TabsAfter counts the tabs after the run that no run follows on the line:
	// they stand before a line or page break or at the end of the block.
	TabsAfter int
	// Format is the format set on this one use of a variable, or nil when the
	// use follows the format of its variable.
	Format *TextUseFormat
}

// TextUseFormat is the format set on one use of a variable: a code of
// VariableFormatTypes, the pattern of a custom format, and the digits.
type TextUseFormat struct {
	Type   int32
	String string
	Digits int32
}

// RunDetails returns the details of every run of a body, in run order. It
// returns none, and the reason, when a control names an entry its list does not
// hold: a run without its rule or its link would read as one that has none. The
// runs themselves do not depend on those lists.
func (t *TextRecord) RunDetails(body TextBody) ([]TextRunDetails, string) {
	details := make([]TextRunDetails, len(body.Runs))
	state := textRunState{rule: -1}
	next, previousEnd, use := 0, 0, 0
	// A control inside the stored text of a variable moves nothing after it.
	outside := func(control TextBodyControl) bool { return control.Offset >= previousEnd }
	for i, run := range body.Runs {
		for ; next < len(body.Controls) && body.Controls[next].Offset < run.Start; next++ {
			control := body.Controls[next]
			if reason := state.span(t, control); reason != "" {
				return nil, reason
			}
			if outside(control) {
				state.gap(control)
			}
		}
		detail := TextRunDetails{RuleIndex: state.rule, Link: state.link, Script: state.script,
			LineBreaks: state.breaks, PageBreaks: state.pages, Tabs: state.tabs}
		if state.rule >= 0 {
			detail.Rule = t.Accessibility.Referenced[state.rule]
		}
		if state.tabs > 0 {
			detail.TabWidth, detail.HasTabWidth = t.tabWidth(run, state.tabStart)
		}
		if run.Kind == TextBodyVariable {
			format, reason := t.useFormat(use)
			if reason != "" {
				return nil, reason
			}
			detail.Format = format
			use++
		}
		details[i] = detail
		state.breaks, state.pages, state.tabs = 0, 0, 0
		state.last = &details[i]
		previousEnd = run.End
	}
	for _, control := range body.Controls[next:] {
		if outside(control) {
			state.gap(control)
		}
	}
	state.endBlock()
	return details, ""
}

// TextGap is the breaks and tabs of a block that has no run to carry them.
type TextGap struct {
	LineBreaks, PageBreaks, Tabs int
}

// EmptyBlockGaps returns the breaks and tabs of the blocks without runs, by
// their position in Blocks. A block that has none is left out.
func (b TextBody) EmptyBlockGaps() map[int]TextGap {
	gaps := map[int]TextGap{}
	block := -1
	for _, control := range b.Controls {
		if control.Marker == TextControlBlock {
			block++
			continue
		}
		if block < 0 || block >= len(b.Blocks) || b.Blocks[block].FirstRun >= 0 {
			continue
		}
		gap := gaps[block]
		switch control.Marker {
		case textControlColumnBreak:
			gap.LineBreaks++
		case textControlPageBreak:
			gap.PageBreaks++
		case textControlTab:
			gap.Tabs++
		default:
			continue
		}
		gaps[block] = gap
	}
	return gaps
}

// textRunState is the walk's position: the spans that are open and what stands
// between the last run and the next.
type textRunState struct {
	rule     int
	link     *TextLink
	script   string
	breaks   int
	pages    int
	tabs     int
	tabStart int32
	// last is the run before the gap, or nil when the block has none yet.
	last *TextRunDetails
}

func (s *textRunState) span(t *TextRecord, control TextBodyControl) string {
	switch control.Marker {
	case textControlTextRuleIndex:
		index := control.Arguments[0]
		if index < 0 || int(index) >= len(t.Accessibility.Referenced) {
			return fmt.Sprintf("a text rule control names entry %d of a list of %d usage rules", index, len(t.Accessibility.Referenced))
		}
		s.rule = int(index)
	case textControlTextRuleStart:
		s.rule = -1
	case textControlLinkStart:
		index := control.Arguments[0]
		if index < 0 || int(index) >= len(t.Accessibility.Links) {
			return fmt.Sprintf("a link control names entry %d of a list of %d hyperlinks", index, len(t.Accessibility.Links))
		}
		s.link = &t.Accessibility.Links[index]
	case textControlLinkEnd:
		s.link = nil
	case textControlSuperscriptStart:
		s.script = TextScriptSuperscript
	case textControlSubscriptStart:
		s.script = TextScriptSubscript
	case textControlSuperscriptEnd, textControlSubscriptEnd:
		s.script = ""
	}
	return ""
}

func (s *textRunState) gap(control TextBodyControl) {
	switch control.Marker {
	case TextControlBlock:
		s.endBlock()
	case textControlColumnBreak, textControlPageBreak:
		if s.last != nil && s.breaks == 0 && s.pages == 0 {
			s.last.TabsAfter += s.tabs
		}
		if control.Marker == textControlPageBreak {
			s.pages++
		} else {
			s.breaks++
		}
		s.tabs = 0
	case textControlTab:
		// The argument is the position the tab starts at. It falls back when the
		// line wraps, and the tabs before that belong to the line above.
		if start := control.Arguments[0]; s.tabs == 0 || start < s.tabStart {
			s.tabStart = start
		}
		s.tabs++
	}
}

// endBlock gives the gap no run follows to the run before it.
func (s *textRunState) endBlock() {
	if s.last != nil {
		s.last.LineBreaksAfter, s.last.PageBreaksAfter = s.breaks, s.pages
		s.last.TabsAfter += s.tabs
	}
	s.breaks, s.pages, s.tabs, s.last = 0, 0, 0, nil
}

// tabWidth measures from a tab to the first character of a run.
func (t *TextRecord) tabWidth(run TextBodyRun, start int32) (int32, bool) {
	units := t.bodyCodeUnits()
	for i := run.Start; i < run.End; i++ {
		if units[i] >= textGlyphFloor && uint32(t.Index[i]) < textControlFloor {
			width := t.Index[i] - start
			return width, width >= 0
		}
	}
	return 0, false
}

// useFormat reads the format of the n-th variable use. The position list holds
// one entry for each use, in body order, and its last word names the entry of
// the note list that carries the use's own settings, or -1.
func (t *TextRecord) useFormat(n int) (*TextUseFormat, string) {
	if len(t.Positions) == 0 {
		return nil, ""
	}
	if n >= len(t.Positions) {
		return nil, fmt.Sprintf("variable use %d has no entry in a list of %d positions", n+1, len(t.Positions))
	}
	index := t.Positions[n].D
	if index < 0 {
		return nil, ""
	}
	if int(index) >= len(t.Accessibility.Notes) {
		return nil, fmt.Sprintf("a variable use names entry %d of a list of %d use settings", index, len(t.Accessibility.Notes))
	}
	note := t.Accessibility.Notes[index]
	return &TextUseFormat{Type: note.Half3, String: note.Author, Digits: note.Half4}, ""
}
