package designstate

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// RunDetails is what a text run carries beside its wording, font and colour.
// Both CLIs publish it on the runs of the text they decode, so its member names
// and meaning live once here. It is not part of the design-state document.
type RunDetails struct {
	// Status is "unknown" when the details of the text could not be read, and
	// Reason says why. Every run of that text then carries both and no other
	// detail. Status is absent when the details were read.
	Status string `json:"details_status,omitempty"`
	Reason string `json:"details_reason,omitempty"`
	// Script is "superscript" or "subscript" for a run above or below the line.
	Script string `json:"script,omitempty"`
	// RuleIndex and RuleOI name the rule that decides whether this part
	// of the paragraph is shown. The index is the rule's zero-based place in the
	// text's own usage-rule list, and the OI is the one stored in that place,
	// which can be the number of an earlier copy of the rule. Both are absent
	// when only the rule of the block applies.
	RuleIndex *int   `json:"usage_rule_index,omitempty"`
	RuleOI    *int64 `json:"usage_rule_oi,omitempty"`
	// Link is the hyperlink the run belongs to.
	Link *RunLink `json:"link,omitempty"`
	// LineBreaksBefore counts the forced line breaks between the run and the run
	// before it in the same block. Two in a row are a blank line, and count as two.
	LineBreaksBefore int `json:"line_breaks_before,omitempty"`
	// PageBreaksBefore counts the page breaks there. In a table cell, Exstream
	// prints the text behind one in a new line. How it prints elsewhere was not
	// observed.
	PageBreaksBefore int `json:"page_breaks_before,omitempty"`
	// TabsBefore is the tabs between the run and the run or break before it in the
	// same block.
	TabsBefore *RunTabs `json:"tabs_before,omitempty"`
	// LineBreaksAfter counts the forced line breaks between the last run of a
	// block and the end of the block. Other breaks are counted at the run after them.
	LineBreaksAfter int `json:"line_breaks_after,omitempty"`
	// PageBreaksAfter counts the page breaks between the last run of a block and
	// the end of the block.
	PageBreaksAfter int `json:"page_breaks_after,omitempty"`
	// TabsAfter is the tabs after the run that no run follows on the line. They
	// stand before a break or at the end of the block, and have no width.
	TabsAfter *RunTabs `json:"tabs_after,omitempty"`
	// Format is the format set on this one use of a variable. It replaces the
	// format of the variable itself, and is absent when the use has none.
	Format *RunFormat `json:"format,omitempty"`
}

// RunLink is the hyperlink of a run. LinkType is "static" with an
// ExternalDestination, "dynamic" with the variable that holds the address, or
// "internal" with the anchor the link goes to.
type RunLink struct {
	LinkType            string `json:"link_type"`
	ExternalDestination string `json:"external_destination,omitempty"`
	VariableOI          int64  `json:"variable_oi,omitempty"`
	HyperlinkAnchorOI   int64  `json:"hyperlink_anchor_oi,omitempty"`
}

// EmptyBlockDetails is the breaks and tabs of a block that has no run to
// carry them.
type EmptyBlockDetails struct {
	LineBreaks int      `json:"line_breaks,omitempty"`
	PageBreaks int      `json:"page_breaks,omitempty"`
	Tabs       *RunTabs `json:"tabs,omitempty"`
}

// ProjectEmptyBlock names the stored gap of a block without runs.
func ProjectEmptyBlock(gap payload.TextGap) EmptyBlockDetails {
	return EmptyBlockDetails{LineBreaks: gap.LineBreaks, PageBreaks: gap.PageBreaks, Tabs: runTabs(gap.Tabs)}
}

func runTabs(count int) *RunTabs {
	if count == 0 {
		return nil
	}
	return &RunTabs{Count: count}
}

// RunTabs is a row of tabs. Width is the distance from the first of them on the
// line of the run that follows to that run, in the layout the design stores. It
// is absent when no run follows, or when the run has no stored position.
type RunTabs struct {
	Count int    `json:"count"`
	Width *int64 `json:"width,omitempty"`
	Unit  string `json:"unit,omitempty"`
}

// RunFormat is the format set on one use of a variable, in the terms the format
// of a variable uses. FormatType is absent when the stored code has no name.
type RunFormat struct {
	FormatTypeCode int64  `json:"format_type_code"`
	FormatType     string `json:"format_type,omitempty"`
	FormatString   string `json:"format_string,omitempty"`
	Digits         int64  `json:"digits"`
}

// The stored hyperlink kinds a run link names.
const (
	runLinkStatic   int32 = 0
	runLinkDynamic  int32 = 1
	runLinkInternal int32 = 3
)

// textRunDetails names the stored details of every run of a body. When one of
// them cannot be read, no run carries any and each says why.
func textRunDetails(text payload.TextRecord, body payload.TextBody) []RunDetails {
	out := make([]RunDetails, len(body.Runs))
	stored, reason := text.RunDetails(body)
	scale, hasScale := payload.NewLayoutScaler(text)
	for i := 0; i < len(stored) && reason == ""; i++ {
		out[i], reason = projectRunDetails(stored[i], scale, hasScale)
	}
	if reason != "" {
		for i := range out {
			out[i] = RunDetails{Status: "unknown", Reason: reason}
		}
	}
	return out
}

// projectRunDetails names the stored details of one run. A text without a layout
// scale reports its tabs without a width.
func projectRunDetails(detail payload.TextRunDetails, scale payload.LayoutScaler, hasScale bool) (RunDetails, string) {
	out := RunDetails{Script: detail.Script, LineBreaksBefore: detail.LineBreaks, PageBreaksBefore: detail.PageBreaks,
		TabsBefore: runTabs(detail.Tabs), LineBreaksAfter: detail.LineBreaksAfter, PageBreaksAfter: detail.PageBreaksAfter, TabsAfter: runTabs(detail.TabsAfter)}
	if detail.RuleIndex >= 0 {
		index, oi := detail.RuleIndex, int64(detail.Rule)
		out.RuleIndex, out.RuleOI = &index, &oi
	}
	if out.TabsBefore != nil && detail.HasTabWidth && hasScale {
		width := scale.Rounded(detail.TabWidth)
		out.TabsBefore.Width, out.TabsBefore.Unit = &width, LayoutUnit
	}
	if format := detail.Format; format != nil {
		out.Format = &RunFormat{
			FormatTypeCode: int64(format.Type), FormatType: payload.VariableFormatTypes[uint32(format.Type)],
			FormatString: format.String, Digits: int64(format.Digits),
		}
	}
	if link := detail.Link; link != nil {
		switch link.Kind {
		case runLinkStatic:
			out.Link = &RunLink{LinkType: "static", ExternalDestination: link.Target}
		case runLinkDynamic:
			out.Link = &RunLink{LinkType: "dynamic", VariableOI: int64(link.VariableOI)}
		case runLinkInternal:
			out.Link = &RunLink{LinkType: "internal", HyperlinkAnchorOI: int64(link.VariableOI)}
		default:
			return RunDetails{}, fmt.Sprintf("a hyperlink kind of %d is not named", link.Kind)
		}
	}
	return out, ""
}
