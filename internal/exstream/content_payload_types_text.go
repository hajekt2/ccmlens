package exstream

import "github.com/hajekt2/ccmlens/internal/designstate"

type DecodedContentFlow struct {
	Width        int64 `json:"width"`
	Height       int64 `json:"height"`
	MarginTop    int64 `json:"margin_top"`
	MarginRight  int64 `json:"margin_right"`
	MarginBottom int64 `json:"margin_bottom"`
	MarginLeft   int64 `json:"margin_left"`
}

type DecodedContentTabs struct {
	LiteralCount     int                      `json:"literal_count"`
	CharacterOffsets []int                    `json:"character_offsets,omitempty"`
	RulerStatus      string                   `json:"ruler_status"`
	RulerReason      string                   `json:"ruler_reason,omitempty"`
	RulerCount       int64                    `json:"ruler_count,omitempty"`
	Rulers           []DecodedContentTabRuler `json:"rulers,omitempty"`
	Stops            []DecodedContentTabStop  `json:"stops,omitempty"`
}

type DecodedContentTabRuler struct {
	Index      int64  `json:"index"`
	DefaultTab int64  `json:"default_tab"`
	Unit       string `json:"unit"`
}

type DecodedContentTabStop struct {
	RulerID   int64  `json:"ruler_id"`
	Alignment string `json:"alignment"`
	Character int64  `json:"character"`
	Indent    int64  `json:"indent"`
	Unit      string `json:"unit"`
}

type DecodedContentCMYK struct {
	Cyan    int64 `json:"cyan"`
	Magenta int64 `json:"magenta"`
	Yellow  int64 `json:"yellow"`
	Black   int64 `json:"black"`
}

// DecodedContentTextComponent contains the validated subset of a DXF text
// component, whether stored directly or inside a component group.
type DecodedContentTextComponent struct {
	Flow                 DecodedContentFlow                       `json:"flow"`
	WrapAroundOtherCode  *int64                                   `json:"wrap_around_other_code,omitempty"`
	WrapAroundOther      Reported[string]                         `json:"wrap_around_other,omitzero"`
	PolyText             Reported[bool]                           `json:"poly_text,omitzero"`
	DocxPartCode         *int64                                   `json:"docx_part_code,omitempty"`
	DocxPart             Reported[string]                         `json:"docx_part,omitzero"`
	EmbeddedObjectStatus string                                   `json:"embedded_object_status,omitempty"`
	EmbeddedObjectReason string                                   `json:"embedded_object_reason,omitempty"`
	EmbeddedObjects      []DecodedContentEmbeddedObject           `json:"embedded_objects,omitempty"`
	BodyStatus           string                                   `json:"body_status"`
	BodyReason           string                                   `json:"body_reason,omitempty"`
	BodyRuns             []DecodedContentTextRun                  `json:"body_runs,omitempty"`
	Blocks               Reported[[]DecodedContentTextBlock]      `json:"blocks,omitzero"`
	BlockLayoutsStatus   string                                   `json:"block_layouts_status,omitempty"`
	BlockLayoutsReason   string                                   `json:"block_layouts_reason,omitempty"`
	ColumnBreaks         Reported[[]DecodedContentColumnBreak]    `json:"column_breaks,omitzero"`
	FontRefsStatus       string                                   `json:"font_refs_status,omitempty"`
	FontRefsReason       string                                   `json:"font_refs_reason,omitempty"`
	FontPalette          Reported[[]DecodedContentFontReference]  `json:"font_palette,omitzero"`
	InlineColorsStatus   string                                   `json:"inline_colors_status,omitempty"`
	InlineColorsReason   string                                   `json:"inline_colors_reason,omitempty"`
	ComponentRulesStatus string                                   `json:"usage_rules_status"`
	ComponentRulesReason string                                   `json:"usage_rules_reason,omitempty"`
	ComponentRuleOIs     []int64                                  `json:"usage_rule_ois,omitempty"`
	VariableUses         Reported[[]DecodedContentVariableUse]    `json:"variable_uses,omitzero"`
	CrossReferences      Reported[[]DecodedContentCrossReference] `json:"cross_references,omitzero"`
}

// DecodedContentTextSettings contains the text-record-wide layout values.
// These apply to both a drawing text component and a bare paragraph payload.
type DecodedContentTextSettings struct {
	BalanceColumns       *bool                `json:"balance_columns,omitempty"`
	Columns              int64                `json:"columns"`
	ColumnPenColor       *DecodedContentColor `json:"column_pen_color,omitempty"`
	ColumnPenStyle       string               `json:"column_pen_style,omitempty"`
	ColumnPenWidth       int64                `json:"column_pen_width"`
	ColumnPenUnit        string               `json:"column_pen_unit,omitempty"`
	GutterSize           int64                `json:"gutter_size"`
	GutterUnit           string               `json:"gutter_unit,omitempty"`
	HideEmpty            *bool                `json:"hide_empty,omitempty"`
	OverrideMargins      *bool                `json:"override_margins,omitempty"`
	XYFontScaling        *bool                `json:"xy_font_scaling,omitempty"`
	FixedHeight          *bool                `json:"fixed_height,omitempty"`
	Widows               int64                `json:"widows"`
	Kerning              int64                `json:"kerning"`
	KernAmount           int64                `json:"kern_amount"`
	FrameStyle           string               `json:"frame_style,omitempty"`
	CornerSize           int64                `json:"corner_size"`
	CornerSizeUnit       string               `json:"corner_size_unit,omitempty"`
	FitText              string               `json:"fit_text,omitempty"`
	FitMaxPoint          int64                `json:"fit_max_point"`
	FitMinPoint          int64                `json:"fit_min_point"`
	FitStep              int64                `json:"fit_step"`
	UnicodeScript        string               `json:"unicode_script,omitempty"`
	UnicodeDigits        string               `json:"unicode_digits,omitempty"`
	CPIEnabled           *bool                `json:"cpi_enabled,omitempty"`
	CharacterSpacing     *int64               `json:"cpi_spacing,omitempty"`
	CharacterSpacingUnit string               `json:"cpi_spacing_unit,omitempty"`
}

// DecodedContentTextBlock maps a validated DXF fo:block to an inclusive range
// of ordered body runs and, when independently mapped, its payload-owned usage
// rule. FirstRunIndex and LastRunIndex are both -1 for a validated empty block.
type DecodedContentTextBlock struct {
	Index           int                            `json:"index"`
	FirstRunIndex   int                            `json:"first_run_index"`
	LastRunIndex    int                            `json:"last_run_index"`
	ComponentRuleOI int64                          `json:"usage_rule_oi,omitempty"`
	Layout          *DecodedContentTextBlockLayout `json:"layout,omitempty"`
	// EmptyBlockDetails holds the line breaks and tabs of a block without runs.
	// Those of any other block are on its runs.
	designstate.EmptyBlockDetails
}

// DecodedContentTextBlockLayout contains the payload-owned block formatting
// fields whose storage is established.
type DecodedContentTextBlockLayout struct {
	StartIndent  int64  `json:"start_indent"`
	EndIndent    int64  `json:"end_indent"`
	TextIndent   int64  `json:"text_indent"`
	SpaceBefore  int64  `json:"space_before"`
	SpaceAfter   int64  `json:"space_after"`
	SpaceBetween int64  `json:"space_between"`
	KeepTogether string `json:"keep_together"`
	KeepWithNext string `json:"keep_with_next"`
	TextAlign    string `json:"text_align"`
	LineHeight   int64  `json:"line_height"`
	LineSpacing  string `json:"line_spacing"`
	// StyleOI is the serialized paragraph-style reference. It is present when the
	// paragraph value carries the corresponding member.
	StyleOI *int64 `json:"style_oi,omitempty"`
	// FlowMethodCode is the serialized flow-method code. Its owner and storage block
	// are established, but no label set is available.
	FlowMethodCode *int64 `json:"flow_method_code,omitempty"`
	// ListTypeCode is the paragraph value's list type code. It maps to list_type
	// without treating a zero code as absence.
	ListTypeCode *int64 `json:"list_type_code,omitempty"`
	ListType     string `json:"list_type,omitempty"`
	// NumberTypeCode and NumberCountModeCode are present for number lists.
	// Unsupported codes leave the block layout unknown.
	NumberTypeCode  *int64 `json:"number_type_code,omitempty"`
	NumberType      string `json:"number_type,omitempty"`
	NumberValue     *int64 `json:"number_value,omitempty"`
	NumberIndent    *int64 `json:"number_indent,omitempty"`
	NumberColor     *int64 `json:"number_color,omitempty"`
	BulletFontIndex *int64 `json:"bullet_font_index,omitempty"`
	// NumberCounter and NumberLevel are the paragraph value's serialized numbering
	// state. They are present for list paragraphs and remain raw because no public
	// DXF enum or unit is available.
	NumberCounter       *int64 `json:"number_counter,omitempty"`
	NumberLevel         *int64 `json:"number_level,omitempty"`
	NumberCountModeCode *int64 `json:"number_count_mode_code,omitempty"`
	NumberCountMode     string `json:"number_count_mode,omitempty"`
	// NumberString is present when the paragraph value's number-string selector is
	// nonzero. A pointer keeps an explicitly empty serialized string distinct
	// from an absent member.
	NumberString *string `json:"number_string,omitempty"`
	Unit         string  `json:"unit"`
}

// DecodedContentFontReference preserves a payload-local FONT OI and its
// optional repository resolution without claiming ownership of a body run.
type DecodedContentFontReference struct {
	FontOI int64               `json:"font_oi"`
	Font   *DecodedContentFont `json:"font,omitempty"`
}

// DecodedContentCrossReference is one validated fo:cross-reference target in
// a text component. This reader decodes the page-number variant; other
// populate codes remain unknown.
type DecodedContentCrossReference struct {
	VariableOI int64  `json:"variable_oi"`
	Populate   string `json:"populate"`
}
