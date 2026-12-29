package pub

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// Message paragraph formatting lives in the direct text record whose wording
// content.go already reads. That record carries a counted list of paragraph-value
// blocks - the indents, spacing, alignment, line spacing and list type of each
// paragraph. internal/payload decodes the whole record for the design CLI
// already, so recovering formatting from a Message is routing that reader's
// output, not new decoding. Page and Page Template Contents use the graphic
// wrapper and do not reach this projection. See docs/architecture.md.
// The enum labels and the design-to-layout unit conversion are not this
// package's own: internal/payload owns the five tables and
// internal/designstate owns the one projection that reads them, for the reason
// docs/architecture.md gives. This file routes the decoded paragraph value into
// that projection and reports what comes back.

// ParagraphBlock is one paragraph's formatting, in body order. Measurements are
// converted from stored design units to canonical layout units by 1000 over the
// owning text record's design resolution. The payload's LayoutScale is source
// metadata and is not a stable cross-source unit numerator.
// The paragraph's position is its position in the emitted list, so no ordinal is
// carried: within a text box the blocks are in body order, and an owner's text
// boxes follow in report order.
//
// It is the contract's block rather than a package-shaped copy of it, because a
// copy would add a projection step that could disagree with itself. Colour and font-palette
// indices the block also stores stay out of both: they index the owning
// text record's palettes, which neither report exposes, so a bare index would
// invite a lookup that is not there.
//
// The line breaks and tabs of a block without runs stand beside it, because no
// run carries them. They are not part of the design state. Boxes whose blocks
// have one formatting are collapsed by that formatting, and the first is kept.
type ParagraphBlock struct {
	designstate.ParagraphBlock
	designstate.EmptyBlockDetails
}

// ParagraphNumbering is the list-item state of a bullet or number paragraph. It
// is absent on an unnumbered paragraph. Type and CountMode are the number list's
// enumerations and are absent on a bullet, which has neither.
type ParagraphNumbering = designstate.ParagraphNumbering

// A TextRun is one styled piece of a text box's wording: a literal fragment or
// an inline variable reference, with the font and colour it is drawn in.
//
// A variable run reports the variable's name, never the characters stored beside
// the reference. Those characters are the designer's sample value beside the
// variable reference, so reporting them as the run's text would reintroduce the
// defect the wording reader exists to avoid.
//
// A variable run also reports the reference as the body stores it: by OI. The
// name is the catalog's answer for that OI, so the two are one fact read at two
// levels, and only the OI pairs the reference with the same variable read from
// the design repository. The runs are in body order, so the sequence of variable
// references a text box makes is the order they appear in.
//
// The font is the same kind of edge and is reported the same way. A run's style
// names its font by the same local id, and a font is the one object class whose
// name nobody stores: both sources render it from the face, the size and the
// style flags. Reporting the rendered name alone would leave the one member
// that pairs the reference with the repository's FONT row unpublished, and a
// reader would have to match two rendered strings to say which object a run is
// drawn in.
type TextRun struct {
	Kind       string   `json:"kind"`
	Text       string   `json:"text,omitempty"`
	Variable   string   `json:"variable,omitempty"`
	VariableOI *uint32  `json:"variable_oi,omitempty"`
	Font       string   `json:"font"`
	FontOI     *uint32  `json:"font_oi,omitempty"`
	Color      RunColor `json:"color"`
	// Decoration is the text-decoration the run's own style entry carries:
	// "underline", "line-through", or both words joined by a space. Empty when
	// the style carries neither flag.
	Decoration string `json:"decoration,omitempty"`
	// RunDetails holds the script position, rule, link, tabs, line breaks and
	// format of the run.
	designstate.RunDetails
	// RepeatsWording marks a run of a text box that repeats the wording and style
	// of an earlier box of the same owner with other details, such as another
	// format, link or rule. A reader of the wording alone skips it.
	RepeatsWording bool `json:"repeats_wording,omitempty"`
}

// wordingRuns returns the runs without the boxes that repeat earlier wording. The
// design state carries no run details, so a repeated box says nothing new there.
func wordingRuns(runs []TextRun) []TextRun {
	if !slices.ContainsFunc(runs, func(run TextRun) bool { return run.RepeatsWording }) {
		return runs
	}
	return slices.DeleteFunc(slices.Clone(runs), func(run TextRun) bool { return run.RepeatsWording })
}

// RunColor is a run's colour in whichever model the payload stores.
//
// A named colour carries selector 50 and a one-based ordinal into the
// package's Named Colors record. When the record decoded, `Named` holds the
// entry's name - the same name the repository's NAMED_COLOR row carries.
// Without a decoded record the kind stands alone
// and the design state declares why.
type RunColor struct {
	Kind    string `json:"kind"`
	Red     *int64 `json:"red,omitempty"`
	Green   *int64 `json:"green,omitempty"`
	Blue    *int64 `json:"blue,omitempty"`
	Cyan    *int64 `json:"cyan,omitempty"`
	Magenta *int64 `json:"magenta,omitempty"`
	Yellow  *int64 `json:"yellow,omitempty"`
	Black   *int64 `json:"black,omitempty"`
	// Named is the palette entry a selector-50 run selects, resolved through
	// the Named Colors record. Nil when the palette did not decode or the
	// ordinal selects nothing, which the design state declares instead.
	Named *string `json:"named,omitempty"`
}

// textRuns projects a text object's body into styled runs.
// It fails closed as one unit, like the block projection: a body the reader
// could not cross, a run with no validated font, a font or variable the catalog
// cannot name, or a colour model the contract cannot represent all return no
// runs. Reporting some runs of a text box while dropping others would misstate
// the wording, because a consumer cannot tell a withheld run from an absent one.
func textRuns(text payload.TextRecord, fonts, variables map[uint32]string, colors map[uint32]string) ([]TextRun, bool) {
	body := text.BodyContent()
	if body.Stopped != "" || len(body.Runs) == 0 {
		return nil, false
	}
	runs, reason := designstate.ProjectRuns(text, body, func(run payload.TextBodyRun, details designstate.RunDetails, style payload.TextStyle, source payload.Color) (TextRun, string) {
		fontName, ok := fonts[uint32(style.A)]
		if !ok {
			return TextRun{}, "the catalog cannot name the font"
		}
		color, ok := runColor(source, colors)
		if !ok {
			return TextRun{}, "a body run selects a colour model the contract cannot represent"
		}
		item := TextRun{Kind: "literal", Text: run.Text, Font: fontName,
			FontOI: uint32Ptr(uint32(style.A)), Color: color, Decoration: style.TextDecoration(), RunDetails: details}
		if run.Kind == payload.TextBodyVariable {
			oi := uint32(run.VariableOI)
			name, ok := variables[oi]
			if run.VariableOI == 0 || !ok {
				return TextRun{}, "the catalog cannot name the variable"
			}
			item.Kind, item.Text, item.Variable, item.VariableOI = "variable", "", name, uint32Ptr(oi)
		}
		return item, ""
	})
	return runs, reason == ""
}

// runColor names the colour model the payload stores. Selector zero is a direct
// RGB COLORREF, one is the CMYK form the text record's colour model adds, and
// fifty is a reference into the design's named-colour palette. Any other selector, an RGB
// value with bits above the three channels, or a CMYK channel above 100 is a
// colour this contract cannot represent, and fails the text box closed.
//
//	A named colour carries selector 50 and a value that selects one entry of the
//	package's Named Colors record by its one-based ordinal. The colors map holds
//	the ordinal-to-name answers the record decoded; when it carries the ordinal
//	the run names the palette entry, and when it does not the kind stands alone
//	and the design state declares what could not be resolved.
func runColor(c payload.Color, colors map[uint32]string) (RunColor, bool) {
	switch c.Selector {
	case 0:
		if c.Value > 0x00ffffff {
			return RunColor{}, false
		}
		red, green, blue := int64(c.Red()), int64(c.Green()), int64(c.Blue())
		return RunColor{Kind: "rgb", Red: &red, Green: &green, Blue: &blue}, true
	case 1:
		channels := [4]int64{
			int64(uint8(c.Value)), int64(uint8(c.Value >> 8)),
			int64(uint8(c.Value >> 16)), int64(uint8(c.Value >> 24)),
		}
		for _, channel := range channels {
			if channel > 100 {
				return RunColor{}, false
			}
		}
		return RunColor{Kind: "cmyk", Cyan: &channels[0], Magenta: &channels[1],
			Yellow: &channels[2], Black: &channels[3]}, true
	case 50:
		if c.Value == 0 {
			return RunColor{}, false
		}
		named := RunColor{Kind: "named-color"}
		if name, ok := colors[c.Value]; ok {
			named.Named = &name
		}
		return named, true
	default:
		return RunColor{}, false
	}
}

// ruleCopies maps the OI of each rule to the OI of the first rule with the same
// code. Copies of one text can name different copies of one rule, and boxes with
// equal wording can also name rules that do different things.
func ruleCopies(objects []PackageObject) map[int64]int64 {
	first, copies := map[string]int64{}, map[int64]int64{}
	for index := range objects {
		object := &objects[index]
		if object.LocalID == nil || object.Code == nil || object.Code.Kind != ruleKind {
			continue
		}
		oi := int64(*object.LocalID)
		// The code names its own rule in its header.
		code := strings.ReplaceAll(object.Code.Text, "'"+object.Code.Symbol+"'", "''")
		if _, ok := first[code]; !ok {
			first[code] = oi
		}
		copies[oi] = first[code]
	}
	return copies
}

// runDetailsSignature is a stable key for the details of one text box's runs. A
// rule counts by its code, through copies (see ruleCopies), and by its OI when
// its code is not known. The width of a tab is left out: it is measured in the
// layout of the placement, and the count of the tabs is what the text states.
func runDetailsSignature(runs []TextRun, copies map[int64]int64) string {
	var out strings.Builder
	for _, run := range runs {
		details := run.RunDetails
		if details.RuleOI != nil {
			if copied, ok := copies[*details.RuleOI]; ok {
				details.RuleOI = &copied
			}
		}
		if tabs := details.TabsBefore; tabs != nil {
			details.TabsBefore = &designstate.RunTabs{Count: tabs.Count}
		}
		if details != (designstate.RunDetails{}) {
			encoded, _ := json.Marshal(details) // plain strings and numbers always encode
			out.Write(encoded)
		}
		out.WriteByte(';')
	}
	return out.String()
}

// textRunsSignature is a stable key for the wording and style of one text box's
// runs, used to collapse the duplicate records a package stores. The details of
// the runs have a key of their own, because the design state carries none.
func textRunsSignature(runs []TextRun) string {
	var out strings.Builder
	for _, run := range runs {
		out.WriteString(run.Kind)
		out.WriteByte('|')
		out.WriteString(run.Text)
		out.WriteByte('|')
		out.WriteString(run.Variable)
		out.WriteByte('|')
		if run.VariableOI != nil {
			out.WriteString(strconv.FormatUint(uint64(*run.VariableOI), 10))
		}
		out.WriteByte('|')
		out.WriteString(run.Font)
		out.WriteByte('|')
		if run.FontOI != nil {
			out.WriteString(strconv.FormatUint(uint64(*run.FontOI), 10))
		}
		out.WriteByte('|')
		out.WriteString(run.Color.Kind)
		for _, channel := range [...]*int64{
			run.Color.Red, run.Color.Green, run.Color.Blue,
			run.Color.Cyan, run.Color.Magenta, run.Color.Yellow, run.Color.Black,
		} {
			if channel != nil {
				out.WriteString(strconv.FormatInt(*channel, 10))
			}
			out.WriteByte(',')
		}
		// The named colour and the decoration are reported members, so two
		// renderings that differ only in one of them are two renderings. Leaving
		// them out of the key collapsed the second into the first and dropped it
		// from text_runs and from the design state.
		if run.Color.Named != nil {
			out.WriteString(*run.Color.Named)
		}
		out.WriteByte('|')
		out.WriteString(run.Decoration)
		out.WriteByte(';')
	}
	return out.String()
}

// paragraphBlocks projects a text object's paragraphs into reportable formatting.
//
// It fails closed as one unit: a payload with no design scale, a body the reader
// could not divide into blocks, a block index outside the paragraph list, or an
// enumeration value the stored tables do not name all return no blocks
// rather than a partial or guessed answer. Leaving formatting unreported is the
// honest result the package CLI already applies to every unproven value.
func paragraphBlocks(text payload.TextRecord) ([]ParagraphBlock, bool) {
	scale, ok := payload.NewLayoutScaler(text)
	if !ok {
		return nil, false
	}
	body := text.BodyContent()
	if body.BlocksStopped != "" || len(body.Blocks) == 0 {
		return nil, false
	}
	blocks := make([]ParagraphBlock, 0, len(body.Blocks))
	gaps := body.EmptyBlockGaps()
	for position, block := range body.Blocks {
		if block.Ordinal < 0 || block.Ordinal >= len(text.ParagraphFormats) {
			return nil, false
		}
		projected, err := designstate.ProjectParagraph(text.ParagraphFormats[block.Ordinal], scale)
		if err != nil {
			return nil, false
		}
		blocks = append(blocks, ParagraphBlock{ParagraphBlock: projected,
			EmptyBlockDetails: designstate.ProjectEmptyBlock(gaps[position])})
	}
	return blocks, true
}

// paragraphBlocksSignature is a stable key for one text box's formatting, used to
// collapse the byte-identical duplicate records a package stores.
func paragraphBlocksSignature(blocks []ParagraphBlock) string {
	formatting := make([]designstate.ParagraphBlock, 0, len(blocks))
	for _, block := range blocks {
		formatting = append(formatting, block.ParagraphBlock)
	}
	return designstate.BlocksSignature(formatting, false)
}
