package exstream

import (
	"fmt"
	"math"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// init registers the text adapters for the bare text and paragraph component
// types.
func init() {
	registerSequentialAdapter(componentTypeTextFlow, adaptText)
	registerSequentialAdapter(componentTypeParagraph, adaptText)
}

// The text family's sequential adapter: COMPTYPE 14 and 15.
//
// Both types are the same record. A COMPTYPE 15 payload is a bare text object,
// which is why it leads with 113 rather than with the drawing-object marker -184,
// and a COMPTYPE 14 payload is a drawing object whose derived section is one. The
// two look like separate formats from the outside, and everything below follows
// from them being one.
//
// What the structure supplies:
//
//   - The body and its control track are two adjacent counted lists, so the
//     controls are read at the length the payload declares instead of scanned
//     for. The variable identifiers, the block divisions and the column breaks
//     are all in that track.
//   - The paragraph values are a counted list of paragraph formatting records.
//     Each body block carries the index that selects its record, so repeated or
//     skipped indices remain attached to the exact serialized block.
//   - The usage rules are a counted list of identifiers and each block stores
//     its index into it. The list omits blocks with no rule, so the index is the
//     only structural assignment.
//   - The hyperlinks are a counted list inside the record's own trailing block,
//     with a kind that says whether the destination is stored or comes from a
//     variable.
//
// Field ownership follows the stored order: every body and link field is taken
// from the sequential read.

// The two component types this adapter owns. They are declared here rather than
// taken from internal/payload so that the adapter reads in the same terms as
// the rest of this package.
const (
	componentTypeTextFlow  = int64(14)
	componentTypeParagraph = int64(15)
)

const textSequentialStopReason = "the text-body reader did not consume the payload exactly"

// The shared decoder calls these format shells before decodeSequentialComponent
// hands ownership to the single sequential reader.
func decodeComponentTextPayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48"
	result.Reason = textSequentialStopReason
	result.RejectionReason = ContentDecodeRejectionTextEnvelopeUnrecognized
	result.Text = ReportedUnknown[string](textSequentialStopReason)
	result.TextBlocks = ReportedUnknown[[]DecodedContentTextBlock](textSequentialStopReason)
	result.BasicLinks = ReportedUnknown[[]DecodedContentBasicLink](textSequentialStopReason)
	result.VariableLinks = ReportedUnknown[[]DecodedContentVariableLink](textSequentialStopReason)
	result.InternalLinks = ReportedUnknown[[]DecodedContentInternalLink](textSequentialStopReason)
	return result
}

func decodeLibraryComponentTextPayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-library-component-0xffffff48-text"
	result.Reason = textSequentialStopReason
	result.RejectionReason = ContentDecodeRejectionTextEnvelopeUnrecognized
	result.Text = ReportedUnknown[string](textSequentialStopReason)
	result.BasicLinks = ReportedUnknown[[]DecodedContentBasicLink](textSequentialStopReason)
	result.VariableLinks = ReportedUnknown[[]DecodedContentVariableLink](textSequentialStopReason)
	result.InternalLinks = ReportedUnknown[[]DecodedContentInternalLink](textSequentialStopReason)
	return result
}

// The layout unit every measurement in a text payload converts to. A stored
// value is in design units; multiplying by the canonical 1000 and dividing by
// the payload's design resolution gives the logical units a DXF export carries.
const textLayoutUnit = "lu"

func adaptText(got payload.Component, a *sequentialDecode) {
	text := got.Text
	if text == nil {
		return
	}
	// The family shells name the failure of an incomplete sequential read. Once
	// the reader has consumed the payload exactly they are absence, and must not
	// create disagreements.
	a.clearTextFormatShell()
	content := newSequentialText(text)
	adaptDirectTextLive(got.Header, a)
	if got.Type == int32(componentTypeParagraph) {
		content.applyParagraph(a)
		return
	}
	if got.TextBox != nil && got.TextBox.HasWrapAroundCode {
		code := int64(got.TextBox.WrapAroundCode)
		content.wrapAroundOtherCode = &code
		content.wrapAroundOther, content.wrapAroundOtherStatus = wrapAroundOtherLabel(got.TextBox.WrapAroundCode)
		if content.wrapAroundOtherStatus != "decoded" {
			content.wrapAroundOtherReason = fmt.Sprintf("unknown text-box wrap-around-other code %d", got.TextBox.WrapAroundCode)
		}
	}
	if got.TextBox != nil && got.TextBox.HasPolyTextFlag {
		value := got.TextBox.PolyTextFlag != 0
		content.polyText = &value
		content.polyTextStatus = "decoded"
	}
	if got.TextBox != nil && got.TextBox.HasDocxPartCode {
		code := int64(got.TextBox.DocxPartCode)
		content.docxPartCode = &code
		content.docxPart, content.docxPartStatus = docxPartLabel(got.TextBox.DocxPartCode)
		if content.docxPartStatus != "decoded" {
			content.docxPartReason = fmt.Sprintf("unknown text-box docx-part code %d", got.TextBox.DocxPartCode)
		}
	}
	adaptDecodedComponent(got, a)
	adaptTextRect(got.Header, a)
	content.applyTextFlow(a)
}

// adaptDirectTextLive publishes the shared editable-properties record
// when a text or paragraph payload carries one. The base reader has already
// consumed this record from byte zero to the component terminator, so this is
// an additive projection of an established shared owner rather than a second
// parsing path. Tables and controls retain their family-specific live
// ownership because their result contracts attach the same record to those
// families.
func adaptDirectTextLive(h payload.DrawingObjectHeader, a *sequentialDecode) {
	if h.LiveControlProperties == nil {
		return
	}
	live := controlLive(h.LiveControlProperties)
	a.result.Live = Reported[DecodedContentLive]{Value: live, Status: live.ConfigurationStatus, Reason: live.ConfigurationReason}
}

// adaptTextRect owns the rectangle emitted for a text message. The stored
// rectangle holds the object's axis-aligned bounds, so a text object with a
// current angle of -90 degrees has its stored rectangle's axes exchanged
// around its center. Other nonzero angles remain unknown.
func adaptTextRect(h payload.DrawingObjectHeader, a *sequentialDecode) {
	rect, ok, reason := textRectProjection(h)
	if !ok {
		a.result.Rect = ReportedUnknown[DecodedContentRect](reason)
		return
	}
	a.result.Rect = ReportedDecoded(decodedRect(rect))
}

func textRectProjection(h payload.DrawingObjectHeader) (payload.Rect, bool, string) {
	if !cornersReproduceRect(h) {
		return payload.Rect{}, false, "component rectangle coordinate copies do not agree"
	}
	switch h.Angle {
	case 0:
		return h.Rect, true, ""
	case -90, 270:
		return rotatedQuarterTurnRect(h.Rect), true, ""
	default:
		return payload.Rect{}, false, fmt.Sprintf("text rectangle projection for current-angle %d is not established", h.Angle)
	}
}

// rotatedQuarterTurnRect is the axis-aligned envelope of a rectangle rotated
// by -90 degrees around its own center. The projection preserves the
// enclosing integer bounds: left/right use the lower edge and top/bottom the
// upper edge of the half-unit result.
func rotatedQuarterTurnRect(r payload.Rect) payload.Rect {
	centerX2 := int64(r.Left) + int64(r.Right)
	centerY2 := int64(r.Top) + int64(r.Bottom)
	width := int64(r.Right) - int64(r.Left)
	height := int64(r.Bottom) - int64(r.Top)
	return payload.Rect{
		Left:   int32(math.Floor(float64(centerX2-height) / 2)),
		Top:    int32(math.Ceil(float64(centerY2-width) / 2)),
		Right:  int32(math.Floor(float64(centerX2+height) / 2)),
		Bottom: int32(math.Ceil(float64(centerY2+width) / 2)),
	}
}

// A sequentialText is one text object mapped onto the JSON contract's surfaces.
//
// It is built once and applied to whichever of the two shapes the component
// type selects: a COMPTYPE 15 payload reports its body at the top level, and a
// COMPTYPE 14 payload reports it under text_component. The values are the same
// either way, because the record is.
type sequentialText struct {
	text *payload.TextRecord
	body payload.TextBody
	// scale converts this payload's stored design measurements to the layout
	// units every report publishes. hasScale reports whether it exists; a
	// payload that declared no scale pair has none, and the measurements that
	// convert through it are withheld rather than reported in design units under
	// a layout-unit name.
	scale      payload.LayoutScaler
	scaleKnown bool

	flow                  *DecodedContentFlow
	runs                  []DecodedContentTextRun
	runsReason            string
	blocks                []DecodedContentTextBlock
	blocksReason          string
	breaks                []DecodedContentColumnBreak
	uses                  []DecodedContentVariableUse
	ruleOIs               []int64
	rulesReason           string
	palette               []DecodedContentFontReference
	paletteReason         string
	links                 []DecodedContentBasicLink
	variableLinks         []DecodedContentVariableLink
	internalLinks         []DecodedContentInternalLink
	linksReason           string
	crossReferences       []DecodedContentCrossReference
	crossReason           string
	tabs                  *DecodedContentTabs
	settings              *DecodedContentTextSettings
	settingsReason        string
	wrapAroundOtherCode   *int64
	wrapAroundOther       string
	wrapAroundOtherStatus string
	wrapAroundOtherReason string
	polyText              *bool
	polyTextStatus        string
	polyTextReason        string
	docxPartCode          *int64
	docxPart              string
	docxPartStatus        string
	docxPartReason        string
	plain                 string
}

func newSequentialText(text *payload.TextRecord) *sequentialText {
	s := &sequentialText{text: text, body: text.BodyContent()}
	s.scale, s.scaleKnown = payload.NewLayoutScaler(*text)
	if text.Stopped != "" {
		s.body = payload.TextBody{Stopped: text.Stopped}
	}
	s.flow = &DecodedContentFlow{
		Width:        int64(text.Width),
		Height:       int64(text.Height),
		MarginTop:    int64(text.MarginTop),
		MarginRight:  int64(text.MarginRight),
		MarginBottom: int64(text.MarginBottom),
		MarginLeft:   int64(text.MarginLeft),
	}
	s.buildFonts()
	s.buildRuns()
	s.buildBlocks()
	s.buildBreaks()
	s.buildRules()
	s.buildLinks()
	s.buildCrossReferences()
	s.buildTabs()
	s.buildSettings()
	return s
}

func (s *sequentialText) buildSettings() {
	if s.text.Stopped != "" || len(s.text.Accessibility.Middle) != textAccFitFieldCount {
		s.settingsReason = firstNonEmptySeqReason(s.text.Stopped, "the text settings record is incomplete")
		return
	}
	boolSetting := func(name string, value int32) (*bool, bool) {
		switch value {
		case 0:
			result := false
			return &result, true
		case 1:
			result := true
			return &result, true
		default:
			s.settingsReason = fmt.Sprintf("%s has an unnamed value of %d", name, value)
			return nil, false
		}
	}
	balance, ok := boolSetting("balance columns", s.text.BalanceColumns)
	if !ok {
		return
	}
	hideEmpty, ok := boolSetting("hide empty", s.text.HideEmpty)
	if !ok {
		return
	}
	overrideMargins, ok := boolSetting("override margins", s.text.OverrideMargins)
	if !ok {
		return
	}
	xyScaling, ok := boolSetting("XY font scaling", s.text.XYFontScaling)
	if !ok {
		return
	}
	fixedHeight, ok := boolSetting("fixed auto-fit height", s.text.FixedHeight)
	if !ok {
		return
	}
	columnStyle, ok := map[int32]string{-1: "none", 0: "solid"}[s.text.ColumnPenStyle]
	if !ok {
		s.settingsReason = fmt.Sprintf("column pen style has an unnamed value of %d", s.text.ColumnPenStyle)
		return
	}
	frameStyle, ok := map[int32]string{
		0: "frame",
		1: "top",
		2: "bottom",
		3: "both",
		4: "bevel",
		5: "round",
	}[s.text.Accessibility.Word4]
	if !ok {
		s.settingsReason = fmt.Sprintf("frame style has an unnamed value of %d", s.text.Accessibility.Word4)
		return
	}
	fitText, ok := map[int32]string{
		0: "none",
		1: "shrink",
		2: "grow",
		3: "both",
	}[s.text.Accessibility.Middle[0]]
	if !ok {
		s.settingsReason = fmt.Sprintf("fit text has an unnamed value of %d", s.text.Accessibility.Middle[0])
		return
	}
	unicodeScript, ok := map[int32]string{0: "latin", 1: "arabic", 2: "hebrew"}[s.text.UnicodeScript]
	if !ok {
		s.settingsReason = fmt.Sprintf("Unicode script has an unnamed value of %d", s.text.UnicodeScript)
		return
	}
	unicodeDigits, ok := map[int32]string{0: "ascii", 1: "arabic", 2: "arabic-east"}[s.text.UnicodeDigits]
	if !ok {
		s.settingsReason = fmt.Sprintf("Unicode digits have an unnamed value of %d", s.text.UnicodeDigits)
		return
	}
	var cpiEnabled *bool
	var cpiSpacing *int64
	cpiSpacingUnit := ""
	if s.text.HasCPI {
		value := s.text.CPIEnabledRaw != 0
		cpiEnabled = &value
		spacing := int64(s.text.CharacterSpacing)
		cpiSpacing = &spacing
		cpiSpacingUnit = "characters-per-inch"
	}
	columnColor, ok := decodedTextColor(s.text.LineColor)
	if !ok {
		s.settingsReason = "the column pen color model is not representable"
		return
	}
	widows := s.text.WidowOrphan
	if widows < 0 {
		// The stored widow/orphan value is -1 when the setting is enabled but has no
		// count, and the negated count when a count is configured. The published
		// value is the configured count without that state.
		widows = -widows
		if widows == 1 {
			widows = 0
		}
	}
	s.settings = &DecodedContentTextSettings{
		BalanceColumns:       balance,
		Columns:              int64(s.text.Columns),
		ColumnPenColor:       &columnColor,
		ColumnPenStyle:       columnStyle,
		ColumnPenWidth:       int64(s.text.ColumnPenWidth),
		ColumnPenUnit:        textLayoutUnit,
		GutterSize:           int64(s.text.GutterSize),
		GutterUnit:           textLayoutUnit,
		HideEmpty:            hideEmpty,
		OverrideMargins:      overrideMargins,
		XYFontScaling:        xyScaling,
		FixedHeight:          fixedHeight,
		Widows:               int64(widows),
		Kerning:              int64(s.text.Kerning),
		KernAmount:           int64(s.text.KerningPointWord),
		FrameStyle:           frameStyle,
		CornerSize:           int64(s.text.Accessibility.Word5),
		CornerSizeUnit:       "twentieth-point",
		FitText:              fitText,
		FitMaxPoint:          int64(s.text.Accessibility.Middle[1]),
		FitMinPoint:          int64(s.text.Accessibility.Middle[2]),
		FitStep:              int64(s.text.Accessibility.Word9),
		UnicodeScript:        unicodeScript,
		UnicodeDigits:        unicodeDigits,
		CPIEnabled:           cpiEnabled,
		CharacterSpacing:     cpiSpacing,
		CharacterSpacingUnit: cpiSpacingUnit,
	}
}

const textAccFitFieldCount = 3

func (s *sequentialText) applySettings(a *sequentialDecode) {
	if s.settingsReason != "" {
		a.result.TextSettings = ReportedUnknown[DecodedContentTextSettings](s.settingsReason)
		return
	}
	if s.settings != nil {
		a.result.TextSettings = ReportedDecoded(*s.settings)
	}
}

// hasScale reports whether the payload declared the pair every measurement
// converts through. A payload that did not cannot report a measurement in
// layout units, and reporting the raw design value under the same name would be
// a different quantity wearing the same label.
//
// The conversion itself is payload.LayoutScaler's, owned once. A payload either
// has a scaler or has none, so the two CLIs cannot disagree about what a
// measurement converts to or about when it converts at all.
func (s *sequentialText) hasScale() bool {
	return s.scaleKnown
}

// buildFonts collects the payload-local font palette.
//
// The font list is named by the font-count member and its leading member is the
// font OI. The 0xffffffc2 control in the parallel index stream selects an entry
// by the zero-based value stored in the body character at the same position.
func (s *sequentialText) buildFonts() {
	for _, style := range s.text.Styles {
		if style.A <= 0 {
			s.palette = nil
			s.paletteReason = "the text font palette contains no font identifier"
			return
		}
		s.palette = append(s.palette, DecodedContentFontReference{FontOI: int64(style.A)})
	}
}

func (s *sequentialText) buildRuns() {
	runs, reason := designstate.ProjectRuns(*s.text, s.body, func(run payload.TextBodyRun, details designstate.RunDetails, style payload.TextStyle, colorSource payload.Color) (DecodedContentTextRun, string) {
		item := DecodedContentTextRun{Kind: "literal", StoredText: run.Text,
			FontOI: int64(style.A), Decoration: style.TextDecoration(), RunDetails: details}
		color, ok := decodedTextColor(colorSource)
		if !ok {
			return DecodedContentTextRun{}, "a body run selects a colour model the contract cannot represent"
		}
		item.Color = &color
		if run.Kind == payload.TextBodyVariable {
			item.Kind = "variable"
			item.VariableOI = int64(run.VariableOI)
			if item.VariableOI == 0 {
				return DecodedContentTextRun{}, "a variable run with no identifier"
			}
			s.uses = append(s.uses, DecodedContentVariableUse{
				VariableOI: item.VariableOI, DisplayString: run.Text,
			})
		}
		return item, ""
	})
	if reason != "" {
		s.failRuns(reason)
		return
	}
	s.runs = runs
	// A body of one literal and nothing else is the plain-text case the 0x71
	// surface reports as text rather than as runs. Requiring the single run
	// keeps a body with controls between its fragments out of it.
	if len(s.runs) == 1 && s.runs[0].Kind == "literal" {
		s.plain = s.runs[0].StoredText
	}
}

// decodedTextColor adds the text record's CMYK form to the shared direct-RGB
// and named-color representations. The color selector names model one CMYK, and
// the packed bytes are cyan, magenta, yellow, black order.
func decodedTextColor(c payload.Color) (DecodedContentColor, bool) {
	if color, ok := decodedColor(c); ok {
		return color, true
	}
	if c.Selector != 1 {
		return DecodedContentColor{}, false
	}
	channels := [4]int64{
		int64(uint8(c.Value)),
		int64(uint8(c.Value >> 8)),
		int64(uint8(c.Value >> 16)),
		int64(uint8(c.Value >> 24)),
	}
	for _, channel := range channels {
		if channel > 100 {
			return DecodedContentColor{}, false
		}
	}
	return DecodedContentColor{
		Kind: "cmyk",
		CMYK: &DecodedContentCMYK{
			Cyan: channels[0], Magenta: channels[1],
			Yellow: channels[2], Black: channels[3],
		},
	}, true
}

func (s *sequentialText) failRuns(reason string) {
	s.runs = nil
	s.uses = nil
	s.plain = ""
	s.runsReason = reason
}

// buildBlocks maps each block to its range of runs, its paragraph formatting
// and its usage rule.
func (s *sequentialText) buildBlocks() {
	if s.body.Stopped != "" {
		s.blocksReason = s.body.Stopped
		return
	}
	if s.body.BlocksStopped != "" {
		s.blocksReason = s.body.BlocksStopped
		return
	}
	if len(s.body.Blocks) == 0 {
		s.blocksReason = "the body has no blocks"
		return
	}
	if !s.hasScale() {
		s.blocksReason = "the payload declares no design resolution"
		return
	}
	blocks := make([]DecodedContentTextBlock, 0, len(s.body.Blocks))
	gaps := s.body.EmptyBlockGaps()
	for position, block := range s.body.Blocks {
		para := s.text.ParagraphFormats[block.Ordinal]
		layout, reason := s.blockLayout(para)
		if reason != "" {
			s.blocks = nil
			s.blocksReason = reason
			return
		}
		item := DecodedContentTextBlock{
			Index:         block.Ordinal,
			FirstRunIndex: block.FirstRun,
			LastRunIndex:  block.LastRun,
			Layout:        layout,

			EmptyBlockDetails: designstate.ProjectEmptyBlock(gaps[position]),
		}
		switch {
		case para.RuleIndex < 0:
		case int(para.RuleIndex) < len(s.text.Accessibility.Referenced):
			item.ComponentRuleOI = int64(s.text.Accessibility.Referenced[para.RuleIndex])
		default:
			s.blocks = nil
			s.blocksReason = "a block names a usage rule the list does not hold"
			return
		}
		blocks = append(blocks, item)
	}
	s.blocks = blocks
}

// blockLayout projects one paragraph value into this report's block layout.
//
// The contract's members - the alignment, the six scaled measurements, the line
// height and spacing, the list type and the numbering state - come from
// designstate.ProjectParagraph, which is the one interpretation of a paragraph
// value either CLI has. This function adds what only the design report carries: the
// stored ordinals beside each label, the paragraph style and flow members, the
// numbering indent, colour and bullet font indices, the number string, and the
// two keep booleans.
//
// The refusal reasons are the shared projection's, so a block set withheld here
// is withheld for the same stated reason a package would state. Keep-together is
// resolved after it rather than before, so a block whose alignment and whose
// keep-together are both unnamed reports the alignment.
func (s *sequentialText) blockLayout(para payload.ParagraphFormat) (*DecodedContentTextBlockLayout, string) {
	block, err := designstate.ProjectParagraph(para, s.scale)
	if err != nil {
		return nil, err.Error()
	}
	keepTogether, ok := designstate.Label(payload.ParagraphKeepModes, int64(para.KeepTogether))
	if !ok {
		return nil, fmt.Sprintf("a block keep-together of %d is not named", para.KeepTogether)
	}
	layout := &DecodedContentTextBlockLayout{
		StartIndent:  block.StartIndent,
		EndIndent:    block.EndIndent,
		TextIndent:   block.TextIndent,
		SpaceBefore:  block.SpaceBefore,
		SpaceAfter:   block.SpaceAfter,
		SpaceBetween: block.SpaceBetween,
		KeepTogether: keepTogether,
		KeepWithNext: payload.ParagraphKeepMode(para.KeepWithNext),
		TextAlign:    block.Align,
		LineHeight:   block.LineHeight,
		LineSpacing:  block.LineSpacing,
		ListType:     block.ListType,
		Unit:         block.Unit,
	}
	if para.StyleOIPresent {
		styleOI := int64(para.StyleOI)
		layout.StyleOI = &styleOI
	}
	if para.FlowMethodPresent {
		flowMethod := int64(para.FlowMethod)
		layout.FlowMethodCode = &flowMethod
	}
	listTypeCode := int64(para.ListType)
	layout.ListTypeCode = &listTypeCode
	if block.Numbering != nil {
		value := block.Numbering.Value
		counter := block.Numbering.Counter
		level := block.Numbering.Level
		indent := int64(para.NumberIndent)
		color := int64(para.NumberColor)
		font := int64(para.BulletFontIndex)
		layout.NumberValue = &value
		layout.NumberIndent = &indent
		layout.NumberColor = &color
		layout.BulletFontIndex = &font
		layout.NumberCounter = &counter
		layout.NumberLevel = &level
		if block.Numbering.Type != "" {
			numberTypeCode := int64(para.NumberType)
			modeCode := int64(para.NumberCountMode)
			layout.NumberTypeCode = &numberTypeCode
			layout.NumberType = block.Numbering.Type
			layout.NumberCountModeCode = &modeCode
			layout.NumberCountMode = block.Numbering.CountMode
		}
	}
	if para.HasNumberString {
		value := para.NumberString
		layout.NumberString = &value
	}
	return layout, ""
}

func (s *sequentialText) buildBreaks() {
	if s.body.Stopped != "" || len(s.body.Breaks) == 0 {
		return
	}
	for _, item := range s.body.Breaks {
		s.breaks = append(s.breaks, DecodedContentColumnBreak{
			AfterRunIndex: item.AfterRun,
			PayloadOffset: int64(s.text.IndexStart + item.Offset*4),
		})
	}
}

// buildRules takes the usage-rule identifiers the class keeps beside its
// duplicated count. The accessibility record stores one rule reference per list
// member and carries its OI as the raw word. Its positive range check only
// controls repository resolution, so zero and negative values are stored members
// and must remain visible here.
func (s *sequentialText) buildRules() {
	for _, oi := range s.text.Accessibility.Referenced {
		s.ruleOIs = append(s.ruleOIs, int64(oi))
	}
}

// The stored hyperlink kinds.
//
// The four serialized members are the link type, static link, variable OI and
// new-window flag. Kind one is the variable form. Kind three is an internal
// link: it carries its identifier directly instead of resolving a variable
// reference, and that identifier names a hyperlink anchor.
//
// Static records retain the new-window value. Variable records preserve
// the new-window flag separately as StoredNewWindow because the stored form does
// not give it static-link semantics.
const (
	textLinkStored         int32 = 0
	textLinkVariableDirect int32 = 1
	textLinkInternal       int32 = 3
)

func (s *sequentialText) buildLinks() {
	for _, link := range s.text.Accessibility.Links {
		switch link.Kind {
		case textLinkStored:
			if link.VariableOI != 0 {
				s.failLinks("a static hyperlink carries a variable identifier")
				return
			}
			if link.Target == "" {
				s.failLinks("a static hyperlink has no destination")
				return
			}
			s.links = append(s.links, DecodedContentBasicLink{
				ExternalDestination: link.Target,
				LinkType:            "static",
				NewWindow:           false,
				Meta:                decodedHyperlinkMetadataRecord(link.Meta),
			})
		case textLinkVariableDirect:
			if link.VariableOI <= 0 {
				s.failLinks("a direct variable hyperlink has no variable identifier")
				return
			}
			s.variableLinks = append(s.variableLinks, DecodedContentVariableLink{
				Kind:            int64(link.Kind),
				VariableOI:      int64(link.VariableOI),
				StoredTarget:    link.Target,
				StoredNewWindow: link.NewWindowWord != 0,
				Meta:            decodedHyperlinkMetadataRecord(link.Meta),
			})
		case textLinkInternal:
			if link.VariableOI <= 0 {
				s.failLinks("an internal hyperlink has no anchor identifier")
				return
			}
			s.internalLinks = append(s.internalLinks, DecodedContentInternalLink{
				HyperlinkAnchorOI: int64(link.VariableOI),
				StoredTarget:      link.Target,
				StoredNewWindow:   link.NewWindowWord != 0,
				Meta:              decodedHyperlinkMetadataRecord(link.Meta),
			})
		default:
			s.failLinks(fmt.Sprintf("a hyperlink kind of %d is not named", link.Kind))
			return
		}
	}
}

func (s *sequentialText) failLinks(reason string) {
	s.links = nil
	s.variableLinks = nil
	s.internalLinks = nil
	s.linksReason = reason
}

// The cross-reference record layout. The paragraph value's
// reference group is a flag, the variable the reference reads its text from, and
// one more word, stored from version 83. This reader decodes the page-number form,
// where that word is zero. A non-zero word is an unknown form, so it fails closed
// rather than borrowing the only label the format names.
const textCrossReferencePageNumber int32 = 0

func (s *sequentialText) buildCrossReferences() {
	for _, para := range s.text.ParagraphFormats {
		if para.RefFlag == 0 {
			continue
		}
		if para.RefVariable == 0 {
			// The flag says the block has a reference and the identifier says
			// there is nothing to read it from. One of the two is wrong, and
			// reporting a reference to variable zero would be reporting the
			// contradiction as a value.
			s.crossReferences = nil
			s.crossReason = "a cross reference with no variable"
			return
		}
		if para.RefWord != textCrossReferencePageNumber {
			s.crossReferences = nil
			s.crossReason = fmt.Sprintf("a cross-reference form of %d is not named", para.RefWord)
			return
		}
		s.crossReferences = append(s.crossReferences, DecodedContentCrossReference{
			VariableOI: int64(para.RefVariable),
			Populate:   "page-number",
		})
	}
}

// buildTabs collects the rulers and their stops.
//
// One ruler per block, in block order, which is why the index is payload-local:
// a design's rulers are numbered across the whole object and one CONTENT row
// holds one language's blocks.
func (s *sequentialText) buildTabs() {
	tabs := &DecodedContentTabs{RulerStatus: "unknown"}
	for offset, value := range []rune(s.bodyText()) {
		if value == '\t' {
			tabs.CharacterOffsets = append(tabs.CharacterOffsets, offset)
		}
	}
	tabs.LiteralCount = len(tabs.CharacterOffsets)
	s.tabs = tabs

	if !s.hasScale() {
		tabs.RulerReason = "the payload declares no design resolution"
		return
	}
	for index, para := range s.text.ParagraphFormats {
		if para.DefaultTab < 0 {
			// A tab interval measures a distance, so a negative one is not a
			// smaller interval - it is a word read as something it is not.
			tabs.Rulers = nil
			tabs.Stops = nil
			tabs.RulerReason = "a negative default tab interval"
			return
		}
		tabs.Rulers = append(tabs.Rulers, DecodedContentTabRuler{
			Index:      int64(index),
			DefaultTab: s.scale.Truncated(para.DefaultTab),
			Unit:       textLayoutUnit,
		})
		for _, stop := range para.Tabs {
			if stop.X < 0 {
				tabs.Rulers = nil
				tabs.Stops = nil
				tabs.RulerReason = "a negative tab stop indent"
				return
			}
			alignment, character, ok := decodedTabStop(stop.Y)
			if !ok {
				tabs.Rulers = nil
				tabs.Stops = nil
				tabs.RulerReason = fmt.Sprintf("a tab stop form of %d is not named", stop.Y)
				return
			}
			tabs.Stops = append(tabs.Stops, DecodedContentTabStop{
				RulerID:   int64(index),
				Alignment: alignment,
				Character: int64(character),
				Indent:    s.scale.Truncated(stop.X),
				Unit:      textLayoutUnit,
			})
		}
	}
	tabs.RulerStatus = "decoded"
	tabs.RulerCount = int64(len(tabs.Rulers))
}

// encodedTabStop maps the stored paragraph-tab enum to the tab stop
// alignment. The stored enum values correspond to left, center, right, or
// align-on with the decimal or sign character. The separate character is part of
// the tab-stop record, so it must not be discarded when the alignment is
// align-on.
func decodedTabStop(value int32) (string, rune, bool) {
	switch value {
	case 0:
		return "left", 0, true
	case 1:
		return "right", 0, true
	case 2:
		return "center", 0, true
	case 3:
		return "align-on", '.', true
	case 4:
		return "align-on", '-', true
	default:
		return "", 0, false
	}
}

// bodyText assembles the characters of a decoded body, controls removed. It is
// what a literal tab offset counts against.
func (s *sequentialText) bodyText() string {
	var out strings.Builder
	for _, run := range s.body.Runs {
		out.WriteString(run.Text)
	}
	return out.String()
}

// requiredBodyReason is the single verdict for the body contract.
//
// The body is one semantic unit even though the public result exposes several
// slices. A run whose font cannot be resolved, a block whose formatting cannot
// be named, or a malformed link/rule record must not leave the family decoded
// with only one dependent status set to unknown.
func (s *sequentialText) requiredBodyReason() string {
	tabReason := ""
	if s.tabs != nil {
		tabReason = s.tabs.RulerReason
	}
	return firstNonEmptySeqReason(
		s.body.Stopped,
		s.runsReason,
		s.paletteReason,
		s.blocksReason,
		s.rulesReason,
		s.linksReason,
		s.crossReason,
		tabReason,
	)
}

// applyParagraph maps a COMPTYPE 15 payload onto the top-level surface.
func (s *sequentialText) applyParagraph(a *sequentialDecode) {
	requiredReason := s.requiredBodyReason()
	a.ownString(&a.result.Format, "exstream-component-0x71", true)
	a.ownString(&a.result.Encoding, "utf-16le", true)
	a.ownTextVerdict(requiredReason, ContentDecodeRejectionParagraphBodyUnrecognized)

	plainReason := requiredReason
	if plainReason == "" && s.plain == "" {
		plainReason = "the body is not a single literal"
	}
	a.ownReportedString(
		&a.result.Text, s.plain, plainReason)

	ownReportedSlice(a,
		&a.result.TextRuns, s.runs, requiredReason)

	ownReportedSlice(a,
		&a.result.TextBlocks, s.blocks, requiredReason)

	ownReportedSlice(a,
		&a.result.ColumnBreaks, s.breaks, requiredReason)

	a.ownStatus(&a.result.BodyRulesStatus, &a.result.BodyRulesReason, requiredReason)
	if requiredReason == "" {
		ownSlice(&a.result.BodyRuleOIs, s.ruleOIs)
	}

	ownReportedSlice(a,
		&a.result.BasicLinks, s.links, requiredReason)

	ownReportedSlice(a,
		&a.result.VariableLinks, s.variableLinks, requiredReason)

	ownOptionalReportedSlice(a,
		&a.result.InternalLinks, s.internalLinks, requiredReason, len(s.internalLinks) != 0)

	a.ownFlow(s.flow)
	s.applySettings(a)
	if requiredReason == "" {
		// Only a paragraph with drawing edges needs the component surface.
		// Preserve the public no-child decode shape, but retain unread slot
		// envelopes so drawing reconstruction still fails closed.
		component := s.component()
		if len(component.EmbeddedObjects) != 0 || component.EmbeddedObjectStatus == "unknown" {
			a.ownTextComponent(component)
		}
		a.ownTabs(s.tabs)
	} else {
		a.ownTabs(nil)
	}
}

// component builds the text_component surface from the sequential records.
func (s *sequentialText) component() *DecodedContentTextComponent {
	next := &DecodedContentTextComponent{
		Flow:                *s.flow,
		WrapAroundOtherCode: s.wrapAroundOtherCode,
		WrapAroundOther:     reportedStringVerdict(s.wrapAroundOther, s.wrapAroundOtherStatus, s.wrapAroundOtherReason),
		PolyText:            reportedPointerVerdict(s.polyText, s.polyTextStatus, s.polyTextReason),
		DocxPartCode:        s.docxPartCode,
		DocxPart:            reportedStringVerdict(s.docxPart, s.docxPartStatus, s.docxPartReason),
	}
	// A text component owns embedded objects the same way a table cell and a
	// component-group member do: the wrapper record sits in its accessibility
	// slots, marked by Words[11] == -1, and names the child by RefID.
	//
	// The edge it recovers is the one a composed stream needs: the COMPONENT rows of
	// such an owner are a flat list in which a table holding wording can be drawn
	// inside a text frame that is itself drawn inside an outer block. This edge
	// places that wording before the box rather than after it.
	next.EmbeddedObjects, next.EmbeddedObjectStatus, next.EmbeddedObjectReason =
		embeddedObjectsFromSlots(s.text.Accessibility.Slots)
	if reason := s.requiredBodyReason(); reason != "" {
		next.BodyStatus, next.BodyReason = decodedStatus(reason)
		next.Blocks = ReportedUnknown[[]DecodedContentTextBlock](reason)
		next.BlockLayoutsStatus, next.BlockLayoutsReason = decodedStatus(reason)
		next.ColumnBreaks = ReportedUnknown[[]DecodedContentColumnBreak](reason)
		next.ComponentRulesStatus, next.ComponentRulesReason = decodedStatus(reason)
		next.VariableUses = ReportedUnknown[[]DecodedContentVariableUse](reason)
		next.CrossReferences = ReportedUnknown[[]DecodedContentCrossReference](reason)
		next.FontPalette = ReportedUnknown[[]DecodedContentFontReference](reason)
		next.FontRefsStatus, next.FontRefsReason = decodedStatus(reason)
		next.InlineColorsStatus, next.InlineColorsReason = decodedStatus(reason)
		return next
	}
	next.BodyStatus, next.BodyReason = decodedStatus(s.runsReason)
	next.BodyRuns = s.runs
	if s.blocksReason != "" {
		next.Blocks = ReportedUnknown[[]DecodedContentTextBlock](s.blocksReason)
	} else {
		next.Blocks = ReportedDecoded(s.blocks)
	}
	next.BlockLayoutsStatus, next.BlockLayoutsReason = decodedStatus(s.blocksReason)
	if s.body.Stopped != "" {
		next.ColumnBreaks = ReportedUnknown[[]DecodedContentColumnBreak](s.body.Stopped)
	} else {
		next.ColumnBreaks = ReportedDecoded(s.breaks)
	}
	next.ComponentRulesStatus, next.ComponentRulesReason = decodedStatus(s.rulesReason)
	next.ComponentRuleOIs = s.ruleOIs
	if s.runsReason != "" {
		next.VariableUses = ReportedUnknown[[]DecodedContentVariableUse](s.runsReason)
	} else {
		next.VariableUses = ReportedDecoded(s.uses)
	}
	if s.crossReason != "" {
		next.CrossReferences = ReportedUnknown[[]DecodedContentCrossReference](s.crossReason)
	} else {
		next.CrossReferences = ReportedDecoded(s.crossReferences)
	}
	if s.paletteReason != "" {
		next.FontPalette = ReportedUnknown[[]DecodedContentFontReference](s.paletteReason)
	} else {
		next.FontPalette = ReportedDecoded(s.palette)
	}
	next.FontRefsStatus, next.FontRefsReason = decodedStatus(s.runsReason)
	next.InlineColorsStatus, next.InlineColorsReason = decodedStatus(s.runsReason)
	return next
}

// applyTextFlow maps a COMPTYPE 14 payload onto the text_component surface.
func (s *sequentialText) applyTextFlow(a *sequentialDecode) {
	requiredReason := s.requiredBodyReason()
	a.ownTextVerdict(requiredReason, ContentDecodeRejectionTextBodyUnrecognized)
	if requiredReason != "" {
		a.result.Text = ReportedUnknown[string](requiredReason)
	} else {
		a.result.Text = ReportedDecoded("")
	}
	a.ownTextComponent(s.component())
	s.applySettings(a)

	ownReportedSlice(a,
		&a.result.BasicLinks, s.links, requiredReason)

	ownReportedSlice(a,
		&a.result.VariableLinks, s.variableLinks, requiredReason)

	ownOptionalReportedSlice(a,
		&a.result.InternalLinks, s.internalLinks, requiredReason, len(s.internalLinks) != 0)

	ownReportedSlice(a,
		&a.result.VariableUses, s.uses, requiredReason)

	// A text flow carries the same rulers a paragraph does, one per block, and
	// the contract has one place for them.
	if requiredReason == "" {
		a.ownTabs(s.tabs)
	} else {
		a.ownTabs(nil)
	}
}

// decodedStatus turns a stop into the status/reason pair the contract carries.
func decodedStatus(reason string) (string, string) {
	if reason != "" {
		return "unknown", reason
	}
	return "decoded", ""
}

func reportedStringVerdict(value, status, reason string) Reported[string] {
	if status == "decoded" {
		return ReportedDecoded(value)
	}
	if status == "" {
		return Reported[string]{}
	}
	return ReportedUnknown[string](reason)
}

func reportedPointerVerdict[T any](value *T, status, reason string) Reported[T] {
	if status == "decoded" && value != nil {
		return ReportedDecoded(*value)
	}
	if status == "" {
		return Reported[T]{}
	}
	return ReportedUnknown[T](reason)
}

func firstNonEmptySeqReason(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func wrapAroundOtherLabel(code int32) (string, string) {
	switch code {
	case 0:
		return "none", "decoded"
	case 1:
		return "fit", "decoded"
	case 2:
		return "rect", "decoded"
	default:
		return "", "unknown"
	}
}

func docxPartLabel(code int32) (string, string) {
	switch code {
	case 0:
		return "body", "decoded"
	case 1:
		return "header", "decoded"
	case 2:
		return "footer", "decoded"
	default:
		return "", "unknown"
	}
}

// The conditional mapping helpers this family needs.
//
// sequentialDecode's ownString and ownInt64 cover the base header's two
// fields. A body is lists and records, and the same conditional mapping rule
// applies to them. These helpers live here because they map this family's
// shapes; a family that needs a different one adds it beside its own adapter.

// ownSlice takes a list field. An empty list is treated as absent on both
// sides, which is the same convention ownInt64 applies to zero: every list in
// the result model is omitempty, so a consumer cannot tell an empty list from a
// missing one.
func ownSlice[T any](target *[]T, value []T) {
	if len(value) == 0 {
		return
	}
	*target = value
}

// ownStatus takes a status/reason pair. Status and reason form one contract
// value: changing unknown's reason is a different reading even when the status
// word itself is unchanged.
func (a *sequentialDecode) ownStatus(status, reason *string, stop string) {
	value, why := decodedStatus(stop)
	a.ownStatusPair(status, reason, value, why)
}

// ownDecoded takes the result's own verdict. A payload this package consumed to
// its last byte and whose body it crossed is decoded.
func (a *sequentialDecode) ownDecoded(status, reason *string, stop string) {
	a.ownStatus(status, reason, stop)
}

// ownTextVerdict owns the family status, reason and rejection classification
// as one outcome. Semantic failures set their precise classification here;
// the later generic finalizer only classifies an otherwise unattributed stop.
func (a *sequentialDecode) ownTextVerdict(stop string, rejected ContentDecodeRejectionReason) {
	a.ownDecoded(&a.result.Status, &a.result.Reason, stop)
	next := ContentDecodeRejectionReason("")
	if stop != "" {
		next = rejected
	}
	a.result.RejectionReason = next
}

func (a *sequentialDecode) ownStatusPair(status, reason *string, value, why string) {
	*status = value
	*reason = why
}

// ownReportedString applies a status/reason/value tuple atomically. Unlike
// ownString, an empty value is authoritative when a semantic body check fails.
func (a *sequentialDecode) ownReportedString(
	target *Reported[string], value, stop string,
) {
	if stop != "" {
		*target = ReportedUnknown[string](stop)
		return
	}
	*target = ReportedDecoded(value)
}

// ownReportedSlice is the list equivalent of ownReportedString. It owns an
// empty list as well as a populated one.
func ownReportedSlice[T any](a *sequentialDecode,
	target *Reported[[]T], value []T, stop string,
) {
	if stop != "" {
		*target = ReportedUnknown[[]T](stop)
		return
	}
	*target = ReportedDecoded(value)
}

// ownOptionalReportedSlice preserves the contract's distinction between an
// absent optional link family and a decoded empty required list. A structural
// failure still owns unknown, while a proven absence clears status and value.
func ownOptionalReportedSlice[T any](a *sequentialDecode,
	target *Reported[[]T], value []T, stop string, present bool,
) {
	if stop != "" {
		ownReportedSlice(a, target, nil, stop)
		return
	}
	if present {
		ownReportedSlice(a, target, value, "")
		return
	}
	*target = Reported[[]T]{}
}

func (a *sequentialDecode) ownFlow(value *DecodedContentFlow) {
	if value == nil {
		return
	}
	a.result.Flow = value
}

func (a *sequentialDecode) ownTabs(value *DecodedContentTabs) {
	a.result.Tabs = value
}

func (a *sequentialDecode) ownTextComponent(value *DecodedContentTextComponent) {
	ownTextComponentAt(&a.result.TextComponent, value)
}

func ownTextComponentAt(
	target **DecodedContentTextComponent, value *DecodedContentTextComponent,
) {
	*target = value
}

// clearTextFormatShell removes the sentinel values written by this family's
// fail-closed shell after the sequential reader succeeds.
func (a *sequentialDecode) clearTextFormatShell() {
	clear := func(status, reason *string) {
		if *status == "unknown" && *reason == textSequentialStopReason {
			*status, *reason = "", ""
		}
	}
	clear(&a.result.Status, &a.result.Reason)
	if a.result.Text.Status == "unknown" && a.result.Text.Reason == textSequentialStopReason {
		a.result.Text = Reported[string]{}
	}
	if a.result.TextRuns.Status == "unknown" && a.result.TextRuns.Reason == textSequentialStopReason {
		a.result.TextRuns = Reported[[]DecodedContentTextRun]{}
	}
	if a.result.TextBlocks.Status == "unknown" && a.result.TextBlocks.Reason == textSequentialStopReason {
		a.result.TextBlocks = Reported[[]DecodedContentTextBlock]{}
	}
	if a.result.BasicLinks.Status == "unknown" && a.result.BasicLinks.Reason == textSequentialStopReason {
		a.result.BasicLinks = Reported[[]DecodedContentBasicLink]{}
	}
	if a.result.VariableLinks.Status == "unknown" && a.result.VariableLinks.Reason == textSequentialStopReason {
		a.result.VariableLinks = Reported[[]DecodedContentVariableLink]{}
	}
	if a.result.InternalLinks.Status == "unknown" && a.result.InternalLinks.Reason == textSequentialStopReason {
		a.result.InternalLinks = Reported[[]DecodedContentInternalLink]{}
	}
	if a.result.RejectionReason == ContentDecodeRejectionTextEnvelopeUnrecognized {
		a.result.RejectionReason = ""
	}
}
