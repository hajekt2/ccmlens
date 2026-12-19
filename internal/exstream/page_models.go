package exstream

type PageDetails struct {
	Summary        PageSummary                `json:"summary"`
	Lifecycle      VariableLifecycle          `json:"lifecycle,omitempty"`
	Basic          PageBasic                  `json:"basic,omitempty"`
	Flow           PageFlow                   `json:"flow,omitempty"`
	Languages      []PageLanguage             `json:"languages,omitempty"`
	Frames         []LayoutFrame              `json:"frames,omitempty"`
	Components     []ContentComponent         `json:"components,omitempty"`
	DecodedContent *ContentPayloadOwnerDecode `json:"decoded_content,omitempty"`
	MetadataValues []MetadataValueUse         `json:"metadata_values,omitempty"`
	UsedAsFlowBy   []ObjectRef                `json:"used_as_flow_page_by,omitempty"`
	UsedByObjects  []ObjectRef                `json:"used_by_objects,omitempty"`
	// UsedByObjectsTruncated says that the used-by read behind UsedByObjects reached
	// the published ceiling `object where-used` uses, so more objects use this page
	// than the list shows.
	UsedByObjectsTruncated bool              `json:"used_by_objects_truncated,omitempty"`
	UsedByDocs             []DocumentPageUse `json:"used_by_documents,omitempty"`
	Interactive            PageInteractive   `json:"interactive,omitempty"`
	Accessibility          PageAccessibility `json:"accessibility,omitempty"`
	References             PageReferences    `json:"references,omitempty"`
	Warnings               []string          `json:"warnings,omitempty"`
}

type DocumentPageUse struct {
	DXFElement        string `json:"dxf_element,omitempty"`
	DXFReference      string `json:"dxf_reference,omitempty"`
	DocumentOI        int64  `json:"document_oi,omitempty"`
	DocumentVersion   int64  `json:"document_version,omitempty"`
	DisplayVersion    string `json:"display_version,omitempty"`
	DocumentName      string `json:"document_name,omitempty"`
	Status            int64  `json:"status,omitempty"`
	StatusLabel       string `json:"status_label,omitempty"`
	Seq               int64  `json:"seq,omitempty"`
	PagePosition      string `json:"page_position,omitempty"`
	PagePositionLabel string `json:"page_position_label,omitempty"`
	PageNumber        string `json:"page_number,omitempty"`
	MaxCopies         string `json:"max_copies,omitempty"`
}

type PageLanguage struct {
	OI             int64  `json:"oi"`
	Name           string `json:"name"`
	ComponentCount int64  `json:"component_count,omitempty"`
}

type LayoutFrame struct {
	Seq                    int64  `json:"seq"`
	DXFElement             string `json:"dxf_element,omitempty"`
	DXFReference           string `json:"dxf_reference,omitempty"`
	LanguageOI             int64  `json:"language_oi,omitempty"`
	LanguageName           string `json:"language_name,omitempty"`
	ReferenceName          string `json:"reference_name,omitempty"`
	MessageTypeOI          string `json:"message_type_oi,omitempty"`
	MessageTypeName        string `json:"message_type_name,omitempty"`
	NamedFlowOI            string `json:"named_flow_oi,omitempty"`
	NamedFlowName          string `json:"named_flow_name,omitempty"`
	TemplateOI             string `json:"template_oi,omitempty"`
	TemplateName           string `json:"template_name,omitempty"`
	CanBeText              bool   `json:"can_be_text"`
	CanBeGraphic           bool   `json:"can_be_graphic"`
	CanBeTableFlow         bool   `json:"can_be_table_flow"`
	CanBeTOC               bool   `json:"can_be_toc"`
	IsPlaceholder          bool   `json:"is_placeholder"`
	SplitAllowed           bool   `json:"can_split"`
	AllowsSmaller          bool   `json:"allows_smaller"`
	IsTeaser               bool   `json:"is_teaser"`
	FlowControlCode        string `json:"flow_control_code,omitempty"`
	FlowControl            string `json:"flow_control,omitempty"`
	MultipleMessages       string `json:"multiple_messages_code,omitempty"`
	OrientationCode        string `json:"orientation_code,omitempty"`
	Orientation            string `json:"orientation,omitempty"`
	SpaceUseCode           string `json:"space_use_code,omitempty"`
	SpaceUse               string `json:"space_use,omitempty"`
	ContentTypeCode        string `json:"content_type_code,omitempty"`
	ContentType            string `json:"content_type,omitempty"`
	FlowAroundCode         string `json:"flow_around_code,omitempty"`
	FlowAround             string `json:"flow_around,omitempty"`
	FootnoteTypeCode       string `json:"footnote_type_code,omitempty"`
	FootnoteType           string `json:"footnote_type,omitempty"`
	RelativeAboveCode      string `json:"relative_above_code,omitempty"`
	RelativeAbove          string `json:"relative_above,omitempty"`
	RelativeYPosition      string `json:"relative_y_position,omitempty"`
	AutoHide               bool   `json:"auto_hide"`
	HideMargin             string `json:"hide_margin,omitempty"`
	MinAfterOverlap        string `json:"min_size_after_overlap,omitempty"`
	FrameColor             string `json:"frame_line_color,omitempty"`
	FrameWeight            string `json:"frame_line_weight,omitempty"`
	FrameLine              string `json:"frame_line_style,omitempty"`
	FrameOffset            string `json:"frame_line_offset,omitempty"`
	FrameStyle             string `json:"frame_style,omitempty"`
	PaperTypeOI            string `json:"paper_type_oi,omitempty"`
	PaperTypeName          string `json:"paper_type_name,omitempty"`
	NumTextCols            string `json:"num_text_columns,omitempty"`
	GutterWidth            string `json:"text_column_gutter_width,omitempty"`
	Locked                 bool   `json:"locked"`
	AllowBleed             bool   `json:"allow_bleed"`
	BleedTop               string `json:"bleed_top,omitempty"`
	BleedBottom            string `json:"bleed_bottom,omitempty"`
	BleedLeft              string `json:"bleed_left,omitempty"`
	BleedRight             string `json:"bleed_right,omitempty"`
	RectLeft               string `json:"rect_left,omitempty"`
	RectTop                string `json:"rect_top,omitempty"`
	RectRight              string `json:"rect_right,omitempty"`
	RectBottom             string `json:"rect_bottom,omitempty"`
	AvailableObjectsListed bool   `json:"in_available_objects"`
	MultiMessageTypeCode   string `json:"multiple_message_type_code,omitempty"`
	MultiMessageType       string `json:"multiple_message_type,omitempty"`
	MultiMessageCount      string `json:"multiple_message_count,omitempty"`
	UUID                   string `json:"uuid,omitempty"`
	EnableContentAuthoring bool   `json:"enable_content_authoring"`
	RestrictEditing        bool   `json:"restrict_editing"`
}

type PageSummary struct {
	OI             int64      `json:"oi"`
	Version        int64      `json:"version"`
	DisplayVersion string     `json:"display_version,omitempty"`
	DXFElement     string     `json:"dxf_element,omitempty"`
	DXFReference   string     `json:"dxf_reference,omitempty"`
	Name           string     `json:"name"`
	Description    string     `json:"description,omitempty"`
	FolderOI       string     `json:"folder_oi,omitempty"`
	FolderPath     string     `json:"folder_path,omitempty"`
	Folder         *ObjectRef `json:"folder,omitempty"`
	TypeCode       string     `json:"type_code,omitempty"`
	Type           string     `json:"type,omitempty"`
}

type PageBasic struct {
	TemplateOI               string `json:"template_oi,omitempty"`
	PageTemplateOI           string `json:"page_template_oi,omitempty"`
	PaperTypeOI              string `json:"paper_type_oi,omitempty"`
	MessageTypeOI            string `json:"message_type_oi,omitempty"`
	MessageTypeName          string `json:"message_type_name,omitempty"`
	PaperTypeVariableOI      string `json:"paper_type_variable_oi,omitempty"`
	StyleSheetOI             string `json:"style_sheet_oi,omitempty"`
	RuleOI                   string `json:"rule_oi,omitempty"`
	IDVariableOI             string `json:"id_variable_oi,omitempty"`
	WeightVariableOI         string `json:"weight_variable_oi,omitempty"`
	WeightSelectionTypeCode  string `json:"weight_selection_type_code,omitempty"`
	WeightSelectionType      string `json:"weight_selection_type,omitempty"`
	HyperlinkTypeCode        string `json:"hyperlink_type_code,omitempty"`
	HyperlinkType            string `json:"hyperlink_type,omitempty"`
	HyperlinkVariableOI      string `json:"hyperlink_variable_oi,omitempty"`
	HyperlinkOpensWindowCode string `json:"hyperlink_new_window_code,omitempty"`
	HyperlinkOpensWindow     string `json:"hyperlink_new_window,omitempty"`
	URL                      string `json:"url,omitempty"`
	UserIdentifier           string `json:"user_identifier,omitempty"`
	EditablePropertyOI       string `json:"editable_property_oi,omitempty"`
	OrientationCode          string `json:"orientation_code,omitempty"`
	Orientation              string `json:"orientation,omitempty"`
	DuplexCode               string `json:"duplex_code,omitempty"`
	Duplex                   string `json:"duplex,omitempty"`
	PagePlacementCode        string `json:"page_placement_code,omitempty"`
	PagePlacement            string `json:"page_placement,omitempty"`
	UseForContainerDesigns   bool   `json:"use_for_container_designs"`
	DefaultBackgroundCode    string `json:"default_background_code,omitempty"`
	DefaultBackground        string `json:"default_background,omitempty"`
	SizeX                    string `json:"size_x,omitempty"`
	SizeY                    string `json:"size_y,omitempty"`
	WidthInches              string `json:"width_inches,omitempty"`
	HeightInches             string `json:"height_inches,omitempty"`
	DesignResolution         string `json:"design_resolution,omitempty"`
}

type PageFlow struct {
	FlowTypeCode     string `json:"flow_type_code,omitempty"`
	FlowType         string `json:"flow_type,omitempty"`
	FlowToPageOI     string `json:"flow_to_page_oi,omitempty"`
	TopFlowMargin    string `json:"top_flow_margin,omitempty"`
	BottomFlowMargin string `json:"bottom_flow_margin,omitempty"`
	CanSplitTextCode string `json:"can_split_text_code,omitempty"`
	CanSplitText     string `json:"can_split_text,omitempty"`
}

type PageInteractive struct {
	InterviewCode      string `json:"interview_code,omitempty"`
	Interview          string `json:"interview,omitempty"`
	WebFormCode        string `json:"web_form_code,omitempty"`
	WebForm            string `json:"web_form,omitempty"`
	LiveCaption        string `json:"live_caption,omitempty"`
	LiveHideOptionCode string `json:"live_hide_option_code,omitempty"`
	LiveHideOption     string `json:"live_hide_option,omitempty"`
	InitFunctionOI     string `json:"init_function_oi,omitempty"`
	ValidateFunctionOI string `json:"validate_function_oi,omitempty"`
}

type PageAccessibility struct {
	ReadOptionCode                  string `json:"read_option_code,omitempty"`
	ReadOption                      string `json:"read_option,omitempty"`
	ReadOrder                       string `json:"read_order,omitempty"`
	LanguageControlCode             string `json:"language_control_code,omitempty"`
	LanguageControl                 string `json:"language_control,omitempty"`
	LanguageVariableOI              string `json:"language_variable_oi,omitempty"`
	AccessibilityLanguageOptionCode string `json:"accessibility_language_option_code,omitempty"`
	AccessibilityLanguageOption     string `json:"accessibility_language_option,omitempty"`
	AlternateText                   string `json:"alternate_text,omitempty"`
	SendDefaultCode                 string `json:"send_default_code,omitempty"`
	SendDefault                     string `json:"send_default,omitempty"`
	JurisdictionUseCode             string `json:"jurisdiction_use_code,omitempty"`
	JurisdictionUse                 string `json:"jurisdiction_use,omitempty"`
}

type PageReferences struct {
	PaperType         *ObjectRef `json:"paper_type,omitempty"`
	PaperTypeVariable *ObjectRef `json:"paper_type_variable,omitempty"`
	PageTemplate      *ObjectRef `json:"page_template,omitempty"`
	Template          *ObjectRef `json:"template,omitempty"`
	StyleSheet        *ObjectRef `json:"style_sheet,omitempty"`
	Rule              *ObjectRef `json:"rule,omitempty"`
	FlowToPage        *ObjectRef `json:"flow_to_page,omitempty"`
	MessageType       *ObjectRef `json:"message_type,omitempty"`
	IDVariable        *ObjectRef `json:"id_variable,omitempty"`
	LanguageVariable  *ObjectRef `json:"language_variable,omitempty"`
	InitFunction      *ObjectRef `json:"init_function,omitempty"`
	ValidateFunction  *ObjectRef `json:"validate_function,omitempty"`
	HyperlinkVariable *ObjectRef `json:"hyperlink_variable,omitempty"`
	WeightVariable    *ObjectRef `json:"weight_variable,omitempty"`
	EditableProperty  *ObjectRef `json:"editable_property,omitempty"`
}
