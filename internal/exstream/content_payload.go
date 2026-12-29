package exstream

import (
	"encoding/binary"
	"encoding/hex"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

const (
	messagePayloadHeader       = uint32(0x68)
	componentTextPayloadHeader = uint32(0x71)

	// Live control component types. These three share one 0xffffff48 settings
	// envelope; the type only selects the reported control label, never a
	// different decoder path.
	radioButtonComponentType  = int64(38)
	checkBoxComponentType     = int64(39)
	otherControlComponentType = int64(40)
)

// ContentPayloadDecoder decodes one repository CONTENT value. Implementations
// must return an unknown result when a structure is not recognized rather than
// inferring fields from unvalidated byte offsets.
type ContentPayloadDecoder interface {
	Decode(payload []byte) ContentPayloadDecodeResult
	DecodeComponent(componentType int64, payload []byte) ContentPayloadDecodeResult
	DecodeLibraryComponent(componentType int64, payload []byte) ContentPayloadDecodeResult
}

type ContentPayloadDecodeResult struct {
	Status                string                       `json:"status"`
	RejectionReason       ContentDecodeRejectionReason `json:"rejection_reason,omitempty"`
	Format                string                       `json:"format,omitempty"`
	Encoding              string                       `json:"encoding,omitempty"`
	Header                string                       `json:"header,omitempty"`
	Reason                string                       `json:"reason,omitempty"`
	Text                  Reported[string]             `json:"text,omitzero"`
	RefID                 int64                        `json:"ref_id,omitempty"`
	ReferenceName         string                       `json:"reference_name,omitempty"`
	ReferenceNames        []string                     `json:"reference_names,omitempty"`
	Strings               []string                     `json:"strings,omitempty"`
	BarcodeID             string                       `json:"barcode_id,omitempty"`
	BarcodeAutoID         *bool                        `json:"barcode_auto_id,omitempty"`
	ShowHRI               *bool                        `json:"show_hri,omitempty"`
	BarcodeSettingsStatus string                       `json:"barcode_settings_status,omitempty"`
	BarcodeSettingsReason string                       `json:"barcode_settings_reason,omitempty"`
	// BarcodeSymbologyCode is the barcode record's first member, the code that
	// selects which symbology the identifier is rendered as. It is reported as the
	// number the object stores, because no label table names the values; a
	// barcode_symbology label can be added beside it when one does, without renaming
	// this.
	BarcodeSymbologyCode int64 `json:"barcode_symbology_code,omitempty"`
	// ComponentOIs is the identifier list a COMPTYPE 12 payload holds, in
	// stored order. It is the whole content of that family: the class is a
	// count and that many words.
	ComponentOIs      []int64                                     `json:"component_ois,omitempty"`
	Flow              *DecodedContentFlow                         `json:"flow,omitempty"`
	Tabs              *DecodedContentTabs                         `json:"tabs,omitempty"`
	Shape             *DecodedContentShape                        `json:"shape,omitempty"`
	Image             Reported[DecodedContentImage]               `json:"image,omitzero"`
	TextFrame         Reported[DecodedContentTextFrame]           `json:"text_frame,omitzero"`
	Rect              Reported[DecodedContentRect]                `json:"rect,omitzero"`
	Binary            Reported[DecodedContentBinary]              `json:"binary,omitzero"`
	Members           []DecodedContentMember                      `json:"members,omitempty"`
	AppearanceStatus  string                                      `json:"appearance_status,omitempty"`
	Appearance        *DecodedContentAppearance                   `json:"appearance,omitempty"`
	Component         Reported[DecodedContentComponent]           `json:"component,omitzero"`
	Accessibility     *DecodedContentAccessibility                `json:"accessibility,omitempty"`
	Button            Reported[DecodedContentButton]              `json:"button,omitzero"`
	Container         Reported[DecodedContentContainer]           `json:"container,omitzero"`
	Table             Reported[DecodedContentTable]               `json:"table,omitzero"`
	Live              Reported[DecodedContentLive]                `json:"live,omitzero"`
	VariableUses      Reported[[]DecodedContentVariableUse]       `json:"variable_uses,omitzero"`
	ConditionalColors Reported[[]DecodedContentConditionalColors] `json:"conditional_colors,omitzero"`
	TextRuns          Reported[[]DecodedContentTextRun]           `json:"text_runs,omitzero"`
	TextBlocks        Reported[[]DecodedContentTextBlock]         `json:"text_blocks,omitzero"`
	ColumnBreaks      Reported[[]DecodedContentColumnBreak]       `json:"column_breaks,omitzero"`
	BodyRulesStatus   string                                      `json:"body_rules_status,omitempty"`
	BodyRulesReason   string                                      `json:"body_rules_reason,omitempty"`
	BodyRuleOIs       []int64                                     `json:"body_rule_ois,omitempty"`
	BasicLinks        Reported[[]DecodedContentBasicLink]         `json:"basic_links,omitzero"`
	VariableLinks     Reported[[]DecodedContentVariableLink]      `json:"variable_links,omitzero"`
	InternalLinks     Reported[[]DecodedContentInternalLink]      `json:"internal_links,omitzero"`
	TextComponent     *DecodedContentTextComponent                `json:"text_component,omitempty"`
	TextSettings      Reported[DecodedContentTextSettings]        `json:"text_settings,omitzero"`
	ReferenceSettings Reported[DecodedContentReferenceSettings]   `json:"reference_settings,omitzero"`
	MessageContent    *DecodedMessageContent                      `json:"message_content,omitempty"`
	// Section is the whole archive a SECTION row stores in its CONTENT cell, and
	// DeviceControl is the whole control object an OUTDEV row stores in its. Like
	// MessageContent these are table-level payloads the component entry point
	// does not own: the table names the class, and a device's PDL names it again
	// inside the table.
	Section       *DecodedContentSection       `json:"section,omitempty"`
	DeviceControl *DecodedContentDeviceControl `json:"device_control,omitempty"`
}

// DecodedContentRawWord is one stored scalar whose position in its record is
// established but whose meaning is not. Label, when present, names that
// position in the record ("field 1", "field 2", ...); it is not a byte offset.
type DecodedContentRawWord struct {
	Label string `json:"label,omitempty"`
	Value int64  `json:"value"`
}

// DecodedContentRawList is one counted run of stored scalars. Label, when
// present, names the list's place in its record ("slot 1", "slot 2", ...).
type DecodedContentRawList struct {
	Label  string  `json:"label,omitempty"`
	Values []int64 `json:"values"`
}

// DecodedContentRaw groups serialized members that are structurally accounted
// for but semantically unknown. Explicitly outside the JSON compatibility
// policy in the JSON contract: member names, labels, and membership may
// change without a major version as decoding advances.
type DecodedContentRaw struct {
	Words []DecodedContentRawWord `json:"words,omitempty"`
	Lists []DecodedContentRawList `json:"lists,omitempty"`
}

// DecodedContentComponent contains fields shared by every drawing component,
// projected from the shared base header read once per payload.
type DecodedContentComponent struct {
	FlipHorizontal     *bool `json:"flip_h,omitempty"`
	FlipVertical       *bool `json:"flip_v,omitempty"`
	HorizontalAutoSize *bool `json:"h_auto_size,omitempty"`
	VerticalAutoSize   *bool `json:"v_auto_size,omitempty"`
	// SizableByUserCode is the serialized user-sizing code. No label table is
	// known for it, so the raw serialized code is preserved, including zero,
	// rather than inventing a label.
	SizableByUserCode *int64 `json:"user_sizable_code,omitempty"`
	// Raw groups two base-record scalars whose positions are established but
	// whose meaning is not: the fixed word after the ref-id, labelled "field 1",
	// and the unlabelled word stored immediately after the referenced object id.
	// See DecodedContentRaw for the compatibility-policy exemption.
	Raw *DecodedContentRaw `json:"raw,omitempty"`
	// RawTransformBits are the six serialized float32 words at the shared base
	// transform position. Bit form preserves every stored value, including a
	// future non-finite float that JSON cannot represent as a number.
	RawTransformBits [6]uint32                         `json:"raw_transform_bits"`
	TransformMatrix  Reported[DecodedContentTransform] `json:"transform_matrix,omitzero"`
	// PenStyleCode, BrushFillTypeCode, and BrushHatch preserve the named
	// serialized integer members even when no complete label table is known for
	// them.
	PenStyleCode              *int64                       `json:"pen_style_code,omitempty"`
	BrushFillTypeCode         *int64                       `json:"brush_fill_type_code,omitempty"`
	BrushHatch                *int64                       `json:"brush_hatch,omitempty"`
	EngineOI                  *int64                       `json:"engine_oi,omitempty"`
	UnitsPerInch              *int64                       `json:"units_per_inch,omitempty"`
	StoredUnitsPerInch        *int64                       `json:"stored_units_per_inch,omitempty"`
	Duplex                    *bool                        `json:"duplex,omitempty"`
	ReferenceOI1              *int64                       `json:"reference_oi_1,omitempty"`
	ReferenceOI2              *int64                       `json:"reference_oi_2,omitempty"`
	ShadowFillCode            *int64                       `json:"shadow_fill_code,omitempty"`
	LockedCode                *int64                       `json:"locked_code,omitempty"`
	FlowBreakMargin           *int64                       `json:"flow_break_margin,omitempty"`
	EnableChecksum            *bool                        `json:"enable_checksum,omitempty"`
	ComponentRuleStatus       string                       `json:"usage_rule_status,omitempty"`
	ComponentRule             *DecodedContentComponentRule `json:"usage_rule,omitempty"`
	AvailableObjectsListed    *bool                        `json:"in_available_objects,omitempty"`
	DesignVariableIndex       *int64                       `json:"design_var_ndx,omitempty"`
	EmbedInfo                 *int64                       `json:"embed_info,omitempty"`
	Shadow                    string                       `json:"shadow,omitempty"`
	FlowAround                string                       `json:"flow_around,omitempty"`
	FlowBreak                 string                       `json:"flow_break,omitempty"`
	DelayComposition          string                       `json:"delay_comp,omitempty"`
	RelativePositionIgnored   string                       `json:"ignore_relative,omitempty"`
	RelativePositionRequiredY *int64                       `json:"rel_pos_reqd_y,omitempty"`
	Anchor                    string                       `json:"anchor,omitempty"`
	SplitAllowed              *bool                        `json:"can_split,omitempty"`
	FlowTargetType            string                       `json:"flow_target_type,omitempty"`
	FlowTargetOI              *int64                       `json:"flow_target_oi,omitempty"`
	MinimumHeight             *int64                       `json:"minimum_height,omitempty"`
	PageFlowLimit             *int64                       `json:"page_flow_limit,omitempty"`
	MinimumFlowSize           *int64                       `json:"minimum_flow_size,omitempty"`
	OwnedBy                   *int64                       `json:"owned_by,omitempty"`
	RelatedObjectOI           *int64                       `json:"associated_object_id,omitempty"`
	LayerOI                   *int64                       `json:"layer_oi,omitempty"`
	OverlapFlagBits           *int64                       `json:"overlap_flags,omitempty"`
	Hidden                    *bool                        `json:"hidden,omitempty"`
	VisibleVariableOI         *int64                       `json:"visible_variable_oi,omitempty"`
	LiveEditable              *bool                        `json:"live_editable,omitempty"`
	HoverHighlight            *bool                        `json:"hover_highlight,omitempty"`
	NextEditingAreaID         *int64                       `json:"next_edit_area_id,omitempty"`
	TabOrderObjectID          *int64                       `json:"tab_object_id,omitempty"`
	CurrentVariableIndex      *int64                       `json:"current_variable_index,omitempty"`
	NoFillAbove               *bool                        `json:"no_fill_above,omitempty"`
	NoFillBelow               *bool                        `json:"no_fill_below,omitempty"`
	NoFillBetween             *bool                        `json:"no_fill_between,omitempty"`
	CommentRevisionOI         *int64                       `json:"comment_revision_oi,omitempty"`
	DynamicFlowForced         *bool                        `json:"force_dynamic_flow,omitempty"`
	ImportedFromDXF           *bool                        `json:"imported_from_dxf,omitempty"`
	ComposeLateCode           *int64                       `json:"late_compose_code,omitempty"`
	// Hyperlink fields are the shared base hyperlink block. The pointer
	// fields preserve a serialized zero as distinct from a version that did
	// not carry the field.
	HyperlinkTypeCode    string                                 `json:"link_type_code,omitempty"`
	HyperlinkType        string                                 `json:"link_type,omitempty"`
	StaticHyperlink      *string                                `json:"static_hyperlink,omitempty"`
	VariableHyperlinkOI  *int64                                 `json:"variable_hyperlink_oi,omitempty"`
	HyperlinkAnchorOI    *int64                                 `json:"hyperlink_anchor_oi,omitempty"`
	HyperlinkOpensWindow *bool                                  `json:"hyperlink_new_window,omitempty"`
	HyperlinkMeta        *DecodedContentHyperlinkMetadataRecord `json:"hyper_meta_props,omitempty"`
}

// DecodedContentTransform is the six-float affine transform stored by the base
// drawing header.
//
// TransformPoint applies it as out.x = dx*m00 + dy*m10 + translate_x + left
// and out.y = dx*m01 + dy*m11 + translate_y + top, where dx and dy are
// relative to the shared rectangle's left and top.
type DecodedContentTransform struct {
	M00        float32 `json:"m00"`
	M01        float32 `json:"m01"`
	M10        float32 `json:"m10"`
	M11        float32 `json:"m11"`
	TranslateX float32 `json:"translate_x"`
	TranslateY float32 `json:"translate_y"`
}

// DecodedContentComponentRule is the inline usage rule owned by the base drawing
// record. Raw preserves the ordered scalar words as a structural audit
// projection. It can overlap a separately named selector, but it does not assign
// semantics to unnamed members: their order is established, not a per-element
// label, so they are carried as a single unlabelled list. BodyKind is
// established by the rule's own selector, not by correlated text or an
// identity guess.
type DecodedContentComponentRule struct {
	Version               int64                   `json:"version"`
	OI                    int64                   `json:"oi"`
	OwnerTN               *int64                  `json:"owner_tn,omitempty"`
	DefaultInclude        *int64                  `json:"default_include,omitempty"`
	SimpleCondition       *int64                  `json:"simple_condition,omitempty"`
	ConditionVariableOI   *int64                  `json:"condition_variable_oi,omitempty"`
	CompareValue          *string                 `json:"compare_value,omitempty"`
	Name                  *string                 `json:"name,omitempty"`
	InLibrary             *int64                  `json:"in_library,omitempty"`
	WatchLevel            *int64                  `json:"watch_level,omitempty"`
	WatchLevelLabel       string                  `json:"watch_level_label,omitempty"`
	TraceLevel            *int64                  `json:"trace_level,omitempty"`
	TraceLevelLabel       string                  `json:"trace_level_label,omitempty"`
	SubstitutionTime      *int64                  `json:"substitution_time,omitempty"`
	SubstitutionTimeLabel string                  `json:"substitution_time_label,omitempty"`
	Script                *string                 `json:"script,omitempty"`
	Raw                   *DecodedContentRaw      `json:"raw,omitempty"`
	BodyKind              string                  `json:"body_kind"`
	CodeBlob              *DecodedContentCodeBlob `json:"code_blob,omitempty"`
}

// DecodedContentCodeBlob is the complete nested code-runner record. Its tables
// are deliberately raw and typed: their widths and order are established,
// but no stable semantic names are assigned to the instruction words, operand
// pairs, or trace fields.
type DecodedContentCodeBlob struct {
	Version   int64                           `json:"version"`
	Counts    [8]int64                        `json:"counts"`
	Halves    [8]int64                        `json:"halves"`
	Extra     *DecodedContentCodeBlobExtra    `json:"extra,omitempty"`
	Variables []DecodedContentCodeBlobRef     `json:"variables,omitempty"`
	Functions []DecodedContentCodeBlobRef     `json:"functions,omitempty"`
	Labels    []DecodedContentCodeBlobRef     `json:"labels,omitempty"`
	Ops       []DecodedContentCodeBlobOp      `json:"ops,omitempty"`
	Slots     []DecodedContentCodeBlobSlot    `json:"slots,omitempty"`
	Numbers   []string                        `json:"numbers,omitempty"`
	Dates     []DecodedContentCodeBlobDate    `json:"dates,omitempty"`
	Pairs     [][2]int64                      `json:"pairs,omitempty"`
	Operands  []DecodedContentCodeBlobOperand `json:"operands,omitempty"`
	Source    string                          `json:"source"`
	Traces    []DecodedContentCodeBlobTrace   `json:"traces,omitempty"`
}

type DecodedContentCodeBlobExtra struct {
	Word1 int64 `json:"word_1"`
	Word2 int64 `json:"word_2"`
	Half1 int64 `json:"half_1"`
	Byte  int64 `json:"byte"`
}

type DecodedContentCodeBlobRef struct {
	Words [4]int64 `json:"words"`
	Name  string   `json:"name"`
	Word  int64    `json:"word"`
	RefID *int64   `json:"ref_id,omitempty"`
}

type DecodedContentCodeBlobOp struct {
	Word  int64 `json:"word"`
	A     int64 `json:"a"`
	B     int64 `json:"b"`
	Half  int64 `json:"half"`
	Extra int64 `json:"extra"`
}

type DecodedContentCodeBlobSlot struct {
	Word int64 `json:"word"`
	Half int64 `json:"half"`
	Hi   int64 `json:"hi"`
}

type DecodedContentCodeBlobDate struct {
	Ticks uint64 `json:"ticks"`
	Zone  int64  `json:"zone"`
}

type DecodedContentCodeBlobOperand struct {
	Flag   int64                        `json:"flag"`
	Length int64                        `json:"length"`
	Kind   *int64                       `json:"kind,omitempty"`
	Text   *string                      `json:"text,omitempty"`
	Words  []int64                      `json:"words,omitempty"`
	Pairs  []DecodedContentCodeBlobPair `json:"pairs,omitempty"`
}

type DecodedContentCodeBlobPair struct {
	A int64 `json:"a"`
	B int64 `json:"b"`
	C int64 `json:"c"`
	D int64 `json:"d"`
}

type DecodedContentCodeBlobTrace struct {
	Words  [5]int64 `json:"words"`
	Halves [2]int64 `json:"halves"`
	Byte   int64    `json:"byte"`
}

// DecodedContentAppearance is the shared presentation block read from the base
// drawing header.
type DecodedContentAppearance struct {
	LockProportions       Reported[bool]                `json:"lock_proportions,omitzero"`
	Dynamic               Reported[int64]               `json:"dynamic,omitzero"`
	CurrentAngle          Reported[int64]               `json:"current_angle,omitzero"`
	CurrentAngleUnit      string                        `json:"current_angle_unit,omitempty"`
	PositionRelativeAbove Reported[int64]               `json:"position_relative_to_above,omitzero"`
	Pen                   Reported[bool]                `json:"pen,omitzero"`
	PenStyle              string                        `json:"pen_style,omitempty"`
	PenColor              Reported[DecodedContentColor] `json:"pen_color,omitzero"`
	PenWidth              Reported[int64]               `json:"pen_width,omitzero"`
	PenWidthUnit          string                        `json:"pen_width_unit,omitempty"`
	Brush                 Reported[bool]                `json:"brush,omitzero"`
	BrushFillColor        Reported[DecodedContentColor] `json:"brush_fill_color,omitzero"`
}

// PayloadDecodeResult is the compact owner-model alias for a decoder result.
type PayloadDecodeResult = ContentPayloadDecodeResult

// ContentPayloadOwnerDecode groups CONTENT values owned by one described
// object. Each caller selects only component types whose payload layouts this
// package reads.
type ContentPayloadOwnerDecode struct {
	Status   string                      `json:"status"`
	Payloads []OwnedContentPayloadDecode `json:"payloads"`
}

// ParagraphContentDecode is an alias of the neutral name above.
type ParagraphContentDecode = ContentPayloadOwnerDecode

type OwnedContentPayloadDecode struct {
	OwnerTable         string `json:"owner_table"`
	OwnerOI            int64  `json:"owner_oi"`
	OwnerVersion       int64  `json:"owner_version"`
	OwnerTN            int64  `json:"owner_tn"`
	LanguageOI         int64  `json:"language_oi"`
	Seq                int64  `json:"seq"`
	ComponentType      string `json:"component_type,omitempty"`
	ComponentTypeLabel string `json:"component_type_label,omitempty"`
	DXFElement         string `json:"dxf_element,omitempty"`
	DXFReference       string `json:"dxf_reference,omitempty"`
	PayloadBytes       int64  `json:"payload_bytes"`
	ContentPayloadDecodeResult
}

type DecodedContentRect struct {
	Left   int64  `json:"left"`
	Top    int64  `json:"top"`
	Right  int64  `json:"right"`
	Bottom int64  `json:"bottom"`
	Unit   string `json:"unit"`
}

// DecodedContentLive contains fields read from a structurally validated nested
// DXF live-settings record. Raw preserves the two serialized scalar words whose
// individual meanings are not established, as a single unlabelled list:
// their order is established, not a per-element label.
type DecodedContentLive struct {
	ButtonFunctionOI            *int64                      `json:"button_function_oi,omitempty"`
	Changed                     *bool                       `json:"changed,omitempty"`
	FunctionCallButtonEndOI     int64                       `json:"function_call_button_end_oi"`
	SelectionPromptType         string                      `json:"selection_prompt_type"`
	TextFieldMinimumWidth       int64                       `json:"text_field_minimum_width"`
	ConfigurationStatus         string                      `json:"configuration_status"`
	ConfigurationReason         string                      `json:"configuration_reason,omitempty"`
	FormInsertAllowed           *bool                       `json:"allow_form_insert,omitempty"`
	AutoSized                   *bool                       `json:"auto_size,omitempty"`
	MoveAllowed                 *bool                       `json:"can_be_moved,omitempty"`
	ResizeAllowed               *bool                       `json:"can_be_resized,omitempty"`
	RotateAllowed               *bool                       `json:"can_be_rotated,omitempty"`
	FormatChangeAllowed         *bool                       `json:"can_change_format,omitempty"`
	PropertyChangeAllowed       *bool                       `json:"can_change_properties,omitempty"`
	TextPropertiesEditable      *bool                       `json:"can_change_text_properties,omitempty"`
	CanDoObjectProperties       *int64                      `json:"can_do_object_properties,omitempty"`
	TypingAllowed               *bool                       `json:"can_type,omitempty"`
	CombKind                    *string                     `json:"comb_type,omitempty"`
	ContentPickType             *string                     `json:"content_pick_type,omitempty"`
	ContentVariableIndex        *int64                      `json:"content_variable_index,omitempty"`
	ContentVariableOI           *int64                      `json:"content_variable_oi,omitempty"`
	EditableAreaName            *string                     `json:"editable_area_name,omitempty"`
	EditingChangeType           string                      `json:"editing_change_type,omitempty"`
	EnableVariableOI            *int64                      `json:"enable_variable_oi,omitempty"`
	ExcludeFromOutline          *bool                       `json:"exclude_from_outline,omitempty"`
	FillColor                   *DecodedContentColor        `json:"fill_color,omitempty"`
	FormFieldLibraryOI          *int64                      `json:"form_field_library_oi,omitempty"`
	FormFieldSource             *string                     `json:"form_field_source,omitempty"`
	FormHeight                  *int64                      `json:"form_height,omitempty"`
	FormMaskName                *string                     `json:"form_mask_name,omitempty"`
	FormSpace                   *int64                      `json:"form_space,omitempty"`
	FormWidth                   *int64                      `json:"form_width,omitempty"`
	FunctionCallButtonStartOI   *int64                      `json:"function_call_button_start_oi,omitempty"`
	HiddenType                  string                      `json:"hidden_type,omitempty"`
	UserHidden                  *bool                       `json:"hidden_by_user,omitempty"`
	InLibrary                   *bool                       `json:"in_library,omitempty"`
	LineColor                   *DecodedContentColor        `json:"line_color,omitempty"`
	LineWidth                   *int64                      `json:"line_width,omitempty"`
	LinkType                    *string                     `json:"link_type,omitempty"`
	ListCanMultiSelect          *bool                       `json:"list_can_multi_select,omitempty"`
	ListCanSort                 *bool                       `json:"list_can_sort,omitempty"`
	ListDisplayVariableOI       *int64                      `json:"list_display_variable_oi,omitempty"`
	ListReturnVariableOI        *int64                      `json:"list_return_variable_oi,omitempty"`
	ChoiceList                  *DecodedContentLiveList     `json:"list_items,omitempty"`
	ListType                    *string                     `json:"list_type,omitempty"`
	LiveCaptionText             *string                     `json:"live_caption_text,omitempty"`
	LiveInheritanceType         string                      `json:"live_inheritance_type,omitempty"`
	LiveValidation              *string                     `json:"live_validation,omitempty"`
	PageNameMode                *string                     `json:"page_name_method,omitempty"`
	StaticPageName              *string                     `json:"page_name_static,omitempty"`
	PageNameVariableOI          *int64                      `json:"page_name_variable_oi,omitempty"`
	SelectorValue               *string                     `json:"selector_value,omitempty"`
	ShowTab                     *bool                       `json:"show_tab,omitempty"`
	StaticHyperlink             *string                     `json:"static_hyperlink,omitempty"`
	TabOrderNumber              *int64                      `json:"tab_order_id,omitempty"`
	TabStop                     *bool                       `json:"tab_stop,omitempty"`
	TextFieldType               *string                     `json:"text_field_type,omitempty"`
	Tooltip                     *string                     `json:"tooltip,omitempty"`
	UploadPrompt                *string                     `json:"upload_prompt,omitempty"`
	VariableForSelectorOI       *int64                      `json:"variable_for_selector_oi,omitempty"`
	VariableHyperlinkOI         *int64                      `json:"variable_hyperlink_oi,omitempty"`
	Valid                       *bool                       `json:"valid,omitempty"`
	FillEnabled                 *bool                       `json:"want_fill,omitempty"`
	LinkVisited                 *bool                       `json:"link_visited,omitempty"`
	RequireComment              *bool                       `json:"require_comment,omitempty"`
	ObjectPropertiesVariableOIs []int64                     `json:"object_properties_variable_ois,omitempty"`
	EditRolesPresent            *bool                       `json:"edit_roles_present,omitempty"`
	EditRoleOIs                 []int64                     `json:"edit_role_ois,omitempty"`
	Raw                         *DecodedContentRaw          `json:"raw,omitempty"`
	AcroForm                    *DecodedContentLiveAcroForm `json:"acro_form,omitempty"`
	Scope                       *DecodedContentLiveScope    `json:"scope,omitempty"`
}

// DecodedContentColor preserves the encodings payload color records store:
// a repository NAMED_COLOR OI, a direct BGR-packed RGB value, or four packed
// CMYK percentages.
type DecodedContentColor struct {
	Kind         string              `json:"kind"`
	NamedColorOI int64               `json:"named_color_oi,omitempty"`
	RGB          *DecodedContentRGB  `json:"rgb,omitempty"`
	CMYK         *DecodedContentCMYK `json:"cmyk,omitempty"`
}

type DecodedContentRGB struct {
	Red   int64 `json:"red"`
	Green int64 `json:"green"`
	Blue  int64 `json:"blue"`
}

// DecodedContentTextRun is one ordered item from the validated body stream.
// Kind is literal, variable, or block-break. StoredText is empty for a block
// break and is intentionally not called a variable name or display string for
// variable items: repository generations store different representations.
type DecodedContentTextRun struct {
	Kind         string               `json:"kind"`
	StoredText   string               `json:"stored_text"`
	VariableOI   int64                `json:"variable_oi,omitempty"`
	VariableName string               `json:"variable_name,omitempty"`
	FontOI       int64                `json:"font_oi,omitempty"`
	Font         *DecodedContentFont  `json:"font,omitempty"`
	Color        *DecodedContentColor `json:"color,omitempty"`
	// Decoration is the text-decoration the run's own style flags carry:
	// "underline", "line-through", or both words joined by a space, in the
	// vocabulary the FONT row's text_decoration already uses. Empty when the
	// style carries neither flag.
	Decoration string `json:"decoration,omitempty"`
	// RunDetails holds the script position, rule, link, tabs, line breaks and
	// format of the run. Its line breaks are the controls column_breaks lists.
	designstate.RunDetails
	// CurrentRuleOI is the rule the repository names today for the stored
	// usage_rule_index: the row of the component's own rule list, not the number
	// CONTENT keeps in usage_rule_oi. The describe commands resolve it. It is
	// absent when that list has no such row, and where no list is read.
	CurrentRuleOI int64 `json:"current_usage_rule_oi,omitempty"`
}

// DecodedContentColumnBreak locates a validated DXF dlg:column-break after an
// ordered decoded text run. AfterRunIndex is zero-based within the owning
// text_runs or body_runs array; PayloadOffset records the payload position.
type DecodedContentColumnBreak struct {
	AfterRunIndex int   `json:"after_run_index"`
	PayloadOffset int64 `json:"payload_offset"`
}

// DecodedContentFont is the repository FONT row referenced by a validated
// inline font OI. PointSizePT and the remaining values use the same semantics
// as the corresponding DXF fo:inline attributes.
type DecodedContentFont struct {
	OI             int64  `json:"oi"`
	Family         string `json:"family"`
	PointSizePT    string `json:"point_size_pt"`
	FontStyle      string `json:"font_style"`
	FontWeight     int64  `json:"font_weight"`
	TextDecoration string `json:"text_decoration"`
}

type DecodedContentVariableUse struct {
	VariableOI    int64                        `json:"variable_oi"`
	DisplayString string                       `json:"display_string,omitempty"`
	Live          Reported[DecodedContentLive] `json:"live,omitzero"`
}

// DecodedContentHyperlinkMetadataRecord is the optional metadata record attached to
// one inline hyperlink. A non-nil value means the source link carried the
// metadata record. Order and OptionsCode remain present even when their
// serialized values are zero.
type DecodedContentHyperlinkMetadataRecord struct {
	Order         int64  `json:"order"`
	OptionsCode   string `json:"options_code"`
	Options       string `json:"options,omitempty"`
	AlternateText string `json:"alt_text,omitempty"`
	LanguageCode  string `json:"language_code"`
	Language      string `json:"language,omitempty"`
	LanguageName  string `json:"language_name,omitempty"`
}

// DecodedContentBasicLink is one validated static fo:basic-link record from a
// structured paragraph, text-component, or table payload. Variable records are
// surfaced separately as DecodedContentVariableLink values.
type DecodedContentBasicLink struct {
	ExternalDestination string                                 `json:"external_destination"`
	LinkType            string                                 `json:"link_type"`
	NewWindow           bool                                   `json:"new_window"`
	Meta                *DecodedContentHyperlinkMetadataRecord `json:"meta,omitempty"`
}

// DecodedContentVariableLink is one inline hyperlink whose destination is
// supplied by a repository variable rather than stored as a static string.
// Kind preserves the serialized link type without assigning a meaning to it.
// StoredTarget and StoredNewWindow preserve the
// record's other two named members without reinterpreting them as a static
// fo:basic-link.
type DecodedContentVariableLink struct {
	Kind            int64                                  `json:"kind"`
	VariableOI      int64                                  `json:"variable_oi"`
	StoredTarget    string                                 `json:"stored_target,omitempty"`
	StoredNewWindow bool                                   `json:"stored_new_window"`
	Meta            *DecodedContentHyperlinkMetadataRecord `json:"meta,omitempty"`
}

// DecodedContentInternalLink is one inline link to a repository hyperlink
// anchor. The anchor OI is stored directly for kind three. The target
// and new-window words are retained as raw named members because their
// meaning for an internal link is not established.
type DecodedContentInternalLink struct {
	HyperlinkAnchorOI int64                                  `json:"hyperlink_anchor_oi"`
	StoredTarget      string                                 `json:"stored_target,omitempty"`
	StoredNewWindow   bool                                   `json:"stored_new_window"`
	Meta              *DecodedContentHyperlinkMetadataRecord `json:"meta,omitempty"`
}

type exstreamContentPayloadDecoder struct{}

func NewContentPayloadDecoder() ContentPayloadDecoder {
	return exstreamContentPayloadDecoder{}
}

func (d exstreamContentPayloadDecoder) Decode(payload []byte) ContentPayloadDecodeResult {
	result := d.decodeFallback(payload)
	if len(payload) >= 4 && binary.LittleEndian.Uint32(payload[:4]) == componentTextPayloadHeader {
		result = decodeSequentialComponent(componentTypeParagraph, payload, result)
	}
	return finalizeContentPayloadDecodeResult(result)
}

// decodeFallback handles payloads whose relational component family has no
// registered reader. It also builds the fail-closed shell used by the direct
// paragraph entry point before that family's sequential reader runs.
func (exstreamContentPayloadDecoder) decodeFallback(payload []byte) ContentPayloadDecodeResult {
	result := ContentPayloadDecodeResult{Status: "unknown", Header: payloadHeader(payload)}
	if len(payload) == 0 {
		result.Status = "unavailable"
		result.Reason = "payload is empty or was not stored in the repository"
		return result
	}
	if len(payload) < 4 {
		result.Format = "proprietary-binary"
		result.Reason = "unsupported CONTENT header"
		return result
	}
	switch binary.LittleEndian.Uint32(payload[:4]) {
	case messagePayloadHeader:
		result.Format = "exstream-message-0x68"
		message, err := decodeMessageContentFraming(payload)
		if err != nil {
			result.Reason = err.Error()
			return result
		}
		result.Status = "decoded"
		result.MessageContent = message
		return result
	case componentTextPayloadHeader:
		return paragraphDecodeShell(result)
	default:
		result.Format = "proprietary-binary"
		result.Reason = "unsupported CONTENT header"
		return result
	}
}

func (d exstreamContentPayloadDecoder) DecodeComponent(componentType int64, raw []byte) ContentPayloadDecodeResult {
	var result ContentPayloadDecodeResult
	if payload.ReadsComponentType(int32(componentType)) {
		result = componentDecodeShell(componentType, raw)
		result = decodeSequentialComponent(componentType, raw, result)
	} else {
		result = d.decodeFallback(raw)
	}
	result = finalizeContentPayloadDecodeResult(result)
	if result.Status != "decoded" && isUnsupportedComponentPayload(componentType, raw) {
		result.RejectionReason = ContentDecodeRejectionUnsupportedComponentType
	}
	return result
}

func (d exstreamContentPayloadDecoder) DecodeLibraryComponent(componentType int64, raw []byte) ContentPayloadDecodeResult {
	var result ContentPayloadDecodeResult
	if payload.ReadsComponentType(int32(componentType)) {
		result = libraryComponentDecodeShell(componentType, raw)
		result = decodeSequentialComponent(componentType, raw, result)
	} else {
		result = d.decodeFallback(raw)
	}
	result = finalizeContentPayloadDecodeResult(result)
	if result.Status != "decoded" && isUnsupportedLibraryComponentPayload(componentType, raw) {
		result.RejectionReason = ContentDecodeRejectionUnsupportedComponentType
	}
	return result
}

func componentDecodeShell(componentType int64, raw []byte) ContentPayloadDecodeResult {
	result := unreadComponentDecodeShell(raw)
	if len(raw) < 4 {
		return result
	}
	header := binary.LittleEndian.Uint32(raw[:4])
	if componentType == componentTypeParagraph && header == componentTextPayloadHeader {
		return paragraphDecodeShell(result)
	}
	if componentType == 37 && header == 0xffffffff {
		return decodeComponentGroupPayload(raw, result)
	}
	if header != 0xffffff48 {
		return result
	}
	switch componentType {
	case 5:
		return decodeComponentTablePayload(raw, result)
	case 6:
		return decodeComponentInlineImagePayload(raw, result)
	case 8:
		return decodeComponentTextFramePayload(raw, result)
	case 13:
		return decodeComponentBarcodeUsePayload(raw, result)
	case 2, 20:
		return decodeComponentShapePayload(raw, result)
	case 14:
		return decodeComponentTextPayload(raw, result)
	case 43:
		return decodeComponentContainerPayload(raw, result)
	case 19:
		return decodeComponentLibraryReferencePayload(raw, result)
	case radioButtonComponentType, checkBoxComponentType, otherControlComponentType:
		return decodeComponentControlPayload(componentType, raw, result)
	default:
		return result
	}
}

func libraryComponentDecodeShell(componentType int64, raw []byte) ContentPayloadDecodeResult {
	result := unreadComponentDecodeShell(raw)
	if len(raw) < 4 || binary.LittleEndian.Uint32(raw[:4]) != 0xffffff48 {
		return result
	}
	switch componentType {
	case 2, 20:
		return decodeLibraryComponentShapePayload(raw, result)
	case 5:
		return decodeLibraryComponentTablePayload(raw, result)
	case 6:
		return decodeLibraryComponentImagePayload(raw, result)
	case 14:
		return decodeLibraryComponentTextPayload(raw, result)
	default:
		return result
	}
}

func unreadComponentDecodeShell(raw []byte) ContentPayloadDecodeResult {
	result := ContentPayloadDecodeResult{Status: "unknown", Header: payloadHeader(raw)}
	if len(raw) == 0 {
		result.Status = "unavailable"
		result.Reason = "payload is empty or was not stored in the repository"
		return result
	}
	result.Format = "proprietary-binary"
	result.Reason = "unsupported CONTENT header"
	return result
}

func paragraphDecodeShell(result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0x71"
	result.Reason = textSequentialStopReason
	result.RejectionReason = ContentDecodeRejectionTextBodyUnrecognized
	result.TextRuns = ReportedUnknown[[]DecodedContentTextRun](textSequentialStopReason)
	result.TextBlocks = ReportedUnknown[[]DecodedContentTextBlock](textSequentialStopReason)
	result.BasicLinks = ReportedUnknown[[]DecodedContentBasicLink](textSequentialStopReason)
	result.VariableLinks = ReportedUnknown[[]DecodedContentVariableLink](textSequentialStopReason)
	return result
}

func payloadHeader(payload []byte) string {
	length := len(payload)
	if length > 8 {
		length = 8
	}
	return hex.EncodeToString(payload[:length])
}
