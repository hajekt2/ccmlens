package exstream

type VariableSearchResult struct {
	Query string `json:"query"`
	Mode  string `json:"mode"`
	// HasMore reports that at least one more matching variable exists beyond
	// this page. It is observed from one identity past the page and carries the
	// same meaning as the field object search and object list publish, so a page
	// cut at --limit is never read as the complete answer.
	HasMore bool        `json:"has_more"`
	Matches []ObjectRef `json:"matches"`
}

// AnswerBound reports that this page stopped at --limit with more matching
// variables behind it. The count is the page itself, so the note states what the
// reader sees rather than a total the read never made.
func (r VariableSearchResult) AnswerBound() (int, string, bool) {
	if !r.HasMore {
		return 0, "", false
	}
	return len(r.Matches), "variables", true
}

type DocumentVersion struct {
	OI                 int64               `json:"oi"`
	Version            int64               `json:"version"`
	DisplayVersion     string              `json:"display_version"`
	DXFElement         string              `json:"dxf_element,omitempty"`
	DXFReference       string              `json:"dxf_reference,omitempty"`
	Name               string              `json:"name"`
	Description        string              `json:"description,omitempty"`
	Status             int64               `json:"status"`
	StatusLabel        string              `json:"status_label,omitempty"`
	VersionDescription string              `json:"version_description,omitempty"`
	FolderOI           string              `json:"folder_oi,omitempty"`
	FolderPath         string              `json:"folder_path,omitempty"`
	Folder             *ObjectRef          `json:"folder,omitempty"`
	CheckoutStatus     string              `json:"checkout_status,omitempty"`
	CheckoutUser       string              `json:"checkout_user,omitempty"`
	Created            string              `json:"created,omitempty"`
	LastEdited         string              `json:"last_edited,omitempty"`
	ApprovedBy         string              `json:"approved_by,omitempty"`
	Approved           string              `json:"approved,omitempty"`
	RuleOI             string              `json:"rule_oi,omitempty"`
	Rule               ObjectRef           `json:"rule,omitempty"`
	References         *DocumentReferences `json:"references,omitempty"`
	BackPageOI         string              `json:"back_page_oi,omitempty"`
	BackPage           *ObjectRef          `json:"back_page,omitempty"`
	EditablePropertyOI string              `json:"editable_property_oi,omitempty"`
	RuleText           string              `json:"rule_text,omitempty"`
	HasRuleText        bool                `json:"has_rule_text"`
	Pages              int64               `json:"pages,omitempty"`
	DocType            string              `json:"doc_type,omitempty"`
	Properties         []ObjectProperty    `json:"properties,omitempty"`
}

type DocumentReferences struct {
	PaperTypeVariable        *ObjectRef `json:"paper_type_variable,omitempty"`
	MessageIncludeVariable   *ObjectRef `json:"message_include_variable,omitempty"`
	ParagraphIncludeVariable *ObjectRef `json:"paragraph_include_variable,omitempty"`
	IDVariable               *ObjectRef `json:"id_variable,omitempty"`
	EditableProperty         *ObjectRef `json:"editable_property,omitempty"`
}

type ApplicationRef struct {
	Seq            int64  `json:"seq"`
	DXFElement     string `json:"dxf_element,omitempty"`
	OI             int64  `json:"oi"`
	Version        int64  `json:"version"`
	DisplayVersion string `json:"display_version,omitempty"`
	Name           string `json:"name"`
	Status         int64  `json:"status"`
	StatusLabel    string `json:"status_label,omitempty"`
}

type DocumentPage struct {
	Seq                             int64     `json:"seq"`
	RefOI                           int64     `json:"ref_oi"`
	DXFElement                      string    `json:"dxf_element,omitempty"`
	DXFReference                    string    `json:"dxf_reference,omitempty"`
	SourceTable                     string    `json:"source_table"`
	PagePosition                    string    `json:"page_position,omitempty"`
	PagePositionLabel               string    `json:"page_position_label,omitempty"`
	PageNumber                      string    `json:"page_number,omitempty"`
	MaxCopies                       string    `json:"max_copies,omitempty"`
	OI                              int64     `json:"oi,omitempty"`
	Version                         int64     `json:"version,omitempty"`
	DisplayVersion                  string    `json:"display_version,omitempty"`
	Name                            string    `json:"name,omitempty"`
	Status                          int64     `json:"status,omitempty"`
	StatusLabel                     string    `json:"status_label,omitempty"`
	CheckoutStatus                  string    `json:"checkout_status,omitempty"`
	CheckoutUser                    string    `json:"checkout_user,omitempty"`
	Created                         string    `json:"created,omitempty"`
	LastEdited                      string    `json:"last_edited,omitempty"`
	TemplateOI                      string    `json:"template_oi,omitempty"`
	TemplateName                    string    `json:"template_name,omitempty"`
	PageTemplateOI                  string    `json:"page_template_oi,omitempty"`
	PageTemplateName                string    `json:"page_template_name,omitempty"`
	StyleSheetOI                    string    `json:"style_sheet_oi,omitempty"`
	StyleSheetName                  string    `json:"style_sheet_name,omitempty"`
	RuleOI                          string    `json:"rule_oi,omitempty"`
	Rule                            ObjectRef `json:"rule,omitempty"`
	FlowTypeCode                    string    `json:"flow_type_code,omitempty"`
	FlowType                        string    `json:"flow_type,omitempty"`
	FlowToPageOI                    string    `json:"flow_to_page_oi,omitempty"`
	FlowToPageName                  string    `json:"flow_to_page_name,omitempty"`
	SizeX                           string    `json:"size_x,omitempty"`
	SizeY                           string    `json:"size_y,omitempty"`
	PageOrientation                 string    `json:"page_orientation,omitempty"`
	DuplexCode                      string    `json:"duplex_code,omitempty"`
	Duplex                          string    `json:"duplex,omitempty"`
	ChecksumCode                    string    `json:"checksum_code,omitempty"`
	Checksum                        string    `json:"checksum,omitempty"`
	PaperTypeOI                     string    `json:"paper_type_oi,omitempty"`
	PaperTypeName                   string    `json:"paper_type_name,omitempty"`
	PaperTypeVariableOI             string    `json:"paper_type_variable_oi,omitempty"`
	IDVariableOI                    string    `json:"id_variable_oi,omitempty"`
	HyperlinkVariableOI             string    `json:"hyperlink_variable_oi,omitempty"`
	AccessibilityLanguageVariableOI string    `json:"accessibility_language_variable_oi,omitempty"`
	WeightVariableOI                string    `json:"weight_variable_oi,omitempty"`
	WeightSelectionTypeCode         string    `json:"weight_selection_type_code,omitempty"`
	WeightSelectionType             string    `json:"weight_selection_type,omitempty"`
	HyperlinkTypeCode               string    `json:"hyperlink_type_code,omitempty"`
	HyperlinkType                   string    `json:"hyperlink_type,omitempty"`
	HyperlinkOpensWindowCode        string    `json:"hyperlink_new_window_code,omitempty"`
	HyperlinkOpensWindow            string    `json:"hyperlink_new_window,omitempty"`
	URL                             string    `json:"url,omitempty"`
	UserIdentifier                  string    `json:"user_identifier,omitempty"`
	AccessibilityLanguageOptionCode string    `json:"accessibility_language_option_code,omitempty"`
	AccessibilityLanguageOption     string    `json:"accessibility_language_option,omitempty"`
	MessageTypeOI                   string    `json:"message_type_oi,omitempty"`
	MessageTypeName                 string    `json:"message_type_name,omitempty"`
	PagePlacementCode               string    `json:"page_placement_code,omitempty"`
	PagePlacement                   string    `json:"page_placement,omitempty"`
	RenumberTextCode                string    `json:"renumber_text_code,omitempty"`
	RenumberText                    string    `json:"renumber_text,omitempty"`
	SendDefaultCode                 string    `json:"send_default_code,omitempty"`
	SendDefault                     string    `json:"send_default,omitempty"`
	DefaultBackgroundCode           string    `json:"default_background_code,omitempty"`
	DefaultBackground               string    `json:"default_background,omitempty"`
	CanSplitTextCode                string    `json:"can_split_text_code,omitempty"`
	CanSplitText                    string    `json:"can_split_text,omitempty"`
	InternetCode                    string    `json:"internet_code,omitempty"`
	Internet                        string    `json:"internet,omitempty"`
	JurisdictionUseCode             string    `json:"jurisdiction_use_code,omitempty"`
	JurisdictionUse                 string    `json:"jurisdiction_use,omitempty"`
	KeepWithNextCode                string    `json:"keep_with_next_code,omitempty"`
	KeepWithNext                    string    `json:"keep_with_next,omitempty"`
	KeepWithPreviousCode            string    `json:"keep_with_previous_code,omitempty"`
	KeepWithPrevious                string    `json:"keep_with_previous,omitempty"`
	WidowOrphan                     string    `json:"widow_orphan,omitempty"`
	TopFlowMargin                   string    `json:"top_flow_margin,omitempty"`
	BottomFlowMargin                string    `json:"bottom_flow_margin,omitempty"`
	TrackingLevel                   string    `json:"tracking_level,omitempty"`
	TrackBegin                      string    `json:"track_begin,omitempty"`
	TrackEnd                        string    `json:"track_end,omitempty"`
	FormType                        string    `json:"form_type,omitempty"`
	TypeNameCode                    string    `json:"type_name_code,omitempty"`
	TypeName                        string    `json:"type_name,omitempty"`
	GroupRequiredCode               string    `json:"group_required_code,omitempty"`
	GroupRequired                   string    `json:"group_required,omitempty"`
	RevisionTrackingCode            string    `json:"revision_tracking_code,omitempty"`
	RevisionTracking                string    `json:"revision_tracking,omitempty"`
	UseForCBDOnlyCode               string    `json:"use_for_cbd_only_code,omitempty"`
	UseForCBDOnly                   string    `json:"use_for_cbd_only,omitempty"`
	DesignResolution                string    `json:"design_resolution,omitempty"`
	AggregateDataCode               string    `json:"aggregate_data_code,omitempty"`
	AggregateData                   string    `json:"aggregate_data,omitempty"`
	InitFunctionOI                  string    `json:"init_function_oi,omitempty"`
	ValidateFunctionOI              string    `json:"validate_function_oi,omitempty"`
	EditablePropertyOI              string    `json:"editable_property_oi,omitempty"`

	References *DocumentPageReferences `json:"references,omitempty"`

	InterviewCode string             `json:"interactive_interview_code,omitempty"`
	Interview     string             `json:"interactive_interview,omitempty"`
	WebFormCode   string             `json:"web_form_code,omitempty"`
	WebForm       string             `json:"web_form,omitempty"`
	HasContent    bool               `json:"has_content"`
	ContentBytes  int64              `json:"content_bytes,omitempty"`
	Frames        []LayoutFrame      `json:"frames,omitempty"`
	Components    []ContentComponent `json:"components,omitempty"`
}

type DocumentPageReferences struct {
	Template                      *ObjectRef  `json:"template,omitempty"`
	PageTemplate                  *ObjectRef  `json:"page_template,omitempty"`
	StyleSheet                    *ObjectRef  `json:"style_sheet,omitempty"`
	Rule                          *ObjectRef  `json:"rule,omitempty"`
	FlowToPage                    *ObjectRef  `json:"flow_to_page,omitempty"`
	MessageType                   *ObjectRef  `json:"message_type,omitempty"`
	PaperType                     *ObjectRef  `json:"paper_type,omitempty"`
	PaperTypeVariable             *ObjectRef  `json:"paper_type_variable,omitempty"`
	IDVariable                    *ObjectRef  `json:"id_variable,omitempty"`
	HyperlinkVariable             *ObjectRef  `json:"hyperlink_variable,omitempty"`
	AccessibilityLanguageVariable *ObjectRef  `json:"accessibility_language_variable,omitempty"`
	WeightVariable                *ObjectRef  `json:"weight_variable,omitempty"`
	InitFunction                  *ObjectRef  `json:"init_function,omitempty"`
	ValidateFunction              *ObjectRef  `json:"validate_function,omitempty"`
	EditableProperty              *ObjectRef  `json:"editable_property,omitempty"`
	Styles                        []ObjectRef `json:"styles,omitempty"`
	NamedColors                   []ObjectRef `json:"named_colors,omitempty"`
	ColorFamilies                 []ObjectRef `json:"color_families,omitempty"`
	Fonts                         []ObjectRef `json:"fonts,omitempty"`
	ContainerLabels               []ObjectRef `json:"container_labels,omitempty"`
}

type DocumentSection struct {
	Seq                 int64     `json:"seq"`
	RefOI               int64     `json:"ref_oi"`
	DXFElement          string    `json:"dxf_element,omitempty"`
	OI                  int64     `json:"oi,omitempty"`
	Version             int64     `json:"version,omitempty"`
	DisplayVersion      string    `json:"display_version,omitempty"`
	Name                string    `json:"name,omitempty"`
	Description         string    `json:"description,omitempty"`
	Status              int64     `json:"status,omitempty"`
	StatusLabel         string    `json:"status_label,omitempty"`
	CheckoutStatus      string    `json:"checkout_status,omitempty"`
	CheckoutUser        string    `json:"checkout_user,omitempty"`
	Created             string    `json:"created,omitempty"`
	LastEdited          string    `json:"last_edited,omitempty"`
	RuleOI              string    `json:"rule_oi,omitempty"`
	Rule                ObjectRef `json:"rule,omitempty"`
	RuleText            string    `json:"rule_text,omitempty"`
	HasRuleText         bool      `json:"has_rule_text"`
	DesignPageOI        string    `json:"design_page_oi,omitempty"`
	DesignPageName      string    `json:"design_page_name,omitempty"`
	FlowTargetTypeCode  string    `json:"flow_target_type_code,omitempty"`
	FlowTargetType      string    `json:"flow_target_type,omitempty"`
	JurisdictionUseCode string    `json:"jurisdiction_use_code,omitempty"`
	JurisdictionUse     string    `json:"jurisdiction_use,omitempty"`
	NamedFlowOI         string    `json:"named_flow_oi,omitempty"`
	NamedFlowName       string    `json:"named_flow_name,omitempty"`
	MessageTypeOI       string    `json:"message_type_oi,omitempty"`
	MessageTypeName     string    `json:"message_type_name,omitempty"`
	EditablePropertyOI  string    `json:"editable_property_oi,omitempty"`

	References *DocumentSectionReferences `json:"references,omitempty"`

	FrameUsageCode        string             `json:"frame_usage_code,omitempty"`
	FrameUsage            string             `json:"frame_usage,omitempty"`
	DataSectionUseCode    string             `json:"data_section_use_code,omitempty"`
	DataSectionUse        string             `json:"data_section_use,omitempty"`
	DataSectionName       string             `json:"data_section_name,omitempty"`
	AggregateBoundaryCode string             `json:"aggregate_boundary_code,omitempty"`
	AggregateBoundary     string             `json:"aggregate_boundary,omitempty"`
	CanAggregateCode      string             `json:"can_aggregate_code,omitempty"`
	CanAggregate          string             `json:"can_aggregate,omitempty"`
	HasContent            bool               `json:"has_content"`
	ContentBytes          int64              `json:"content_bytes,omitempty"`
	MaxAllowedParas       string             `json:"max_allowed_paras,omitempty"`
	SectionNameNode       string             `json:"section_name_node,omitempty"`
	Paragraphs            []SectionParagraph `json:"paragraphs,omitempty"`
	Sections              []DocumentSection  `json:"sections,omitempty"`
	ComponentRefs         []ComponentRef     `json:"component_refs,omitempty"`
	ComponentFindings     []ComponentFinding `json:"component_findings,omitempty"`
}

type DocumentSectionReferences struct {
	Rule             *ObjectRef `json:"rule,omitempty"`
	DesignPage       *ObjectRef `json:"design_page,omitempty"`
	NamedFlow        *ObjectRef `json:"named_flow,omitempty"`
	MessageType      *ObjectRef `json:"message_type,omitempty"`
	EditableProperty *ObjectRef `json:"editable_property,omitempty"`
}

type SectionParagraph struct {
	Seq                 int64     `json:"seq"`
	RefOI               int64     `json:"ref_oi"`
	DXFElement          string    `json:"dxf_element,omitempty"`
	SourceTable         string    `json:"source_table"`
	OI                  int64     `json:"oi,omitempty"`
	Version             int64     `json:"version,omitempty"`
	DisplayVersion      string    `json:"display_version,omitempty"`
	Name                string    `json:"name,omitempty"`
	Status              int64     `json:"status,omitempty"`
	StatusLabel         string    `json:"status_label,omitempty"`
	CheckoutStatus      string    `json:"checkout_status,omitempty"`
	CheckoutUser        string    `json:"checkout_user,omitempty"`
	Created             string    `json:"created,omitempty"`
	LastEdited          string    `json:"last_edited,omitempty"`
	TypeCode            string    `json:"type_code,omitempty"`
	Type                string    `json:"type,omitempty"`
	TemplateOI          string    `json:"template_oi,omitempty"`
	TemplateName        string    `json:"template_name,omitempty"`
	MessageTypeOI       string    `json:"message_type_oi,omitempty"`
	MessageTypeName     string    `json:"message_type_name,omitempty"`
	EditablePropertyOI  string    `json:"editable_property_oi,omitempty"`
	PageTemplateOI      string    `json:"page_template_oi,omitempty"`
	PageTemplateName    string    `json:"page_template_name,omitempty"`
	PaperTypeOI         string    `json:"paper_type_oi,omitempty"`
	PaperTypeName       string    `json:"paper_type_name,omitempty"`
	PaperTypeVariableOI string    `json:"paper_type_variable_oi,omitempty"`
	IDVariableOI        string    `json:"id_variable_oi,omitempty"`
	InitFunctionOI      string    `json:"init_function_oi,omitempty"`
	ValidateFunctionOI  string    `json:"validate_function_oi,omitempty"`
	RuleOI              string    `json:"rule_oi,omitempty"`
	Rule                ObjectRef `json:"rule,omitempty"`
	StyleSheetOI        string    `json:"style_sheet_oi,omitempty"`
	StyleSheetName      string    `json:"style_sheet_name,omitempty"`
	FlowTypeCode        string    `json:"flow_type_code,omitempty"`
	FlowType            string    `json:"flow_type,omitempty"`
	FlowToPageOI        string    `json:"flow_to_page_oi,omitempty"`
	FlowToPageName      string    `json:"flow_to_page_name,omitempty"`

	References *SectionParagraphReferences `json:"references,omitempty"`

	OrientationCode                   string   `json:"orientation_code,omitempty"`
	Orientation                       string   `json:"orientation,omitempty"`
	DuplexCode                        string   `json:"duplex_code,omitempty"`
	Duplex                            string   `json:"duplex,omitempty"`
	PagePlacementCode                 string   `json:"page_placement_code,omitempty"`
	PagePlacement                     string   `json:"page_placement,omitempty"`
	RenumberTextCode                  string   `json:"renumber_text_code,omitempty"`
	RenumberText                      string   `json:"renumber_text,omitempty"`
	SendDefaultCode                   string   `json:"send_default_code,omitempty"`
	SendDefault                       string   `json:"send_default,omitempty"`
	ChecksumCode                      string   `json:"checksum_code,omitempty"`
	Checksum                          string   `json:"checksum,omitempty"`
	DefaultBackgroundCode             string   `json:"default_background_code,omitempty"`
	DefaultBackground                 string   `json:"default_background,omitempty"`
	CanSplitTextCode                  string   `json:"can_split_text_code,omitempty"`
	CanSplitText                      string   `json:"can_split_text,omitempty"`
	InternetCode                      string   `json:"internet_code,omitempty"`
	Internet                          string   `json:"internet,omitempty"`
	JurisdictionUseCode               string   `json:"jurisdiction_use_code,omitempty"`
	JurisdictionUse                   string   `json:"jurisdiction_use,omitempty"`
	AggregateDataCode                 string   `json:"aggregate_data_code,omitempty"`
	AggregateData                     string   `json:"aggregate_data,omitempty"`
	KeepWithNextCode                  string   `json:"keep_with_next_code,omitempty"`
	KeepWithNext                      string   `json:"keep_with_next,omitempty"`
	KeepWithPreviousCode              string   `json:"keep_with_previous_code,omitempty"`
	KeepWithPrevious                  string   `json:"keep_with_previous,omitempty"`
	WidowOrphan                       string   `json:"widow_orphan,omitempty"`
	TopFlowMargin                     string   `json:"top_flow_margin,omitempty"`
	BottomFlowMargin                  string   `json:"bottom_flow_margin,omitempty"`
	TrackingLevel                     string   `json:"tracking_level,omitempty"`
	TrackBegin                        string   `json:"track_begin,omitempty"`
	TrackEnd                          string   `json:"track_end,omitempty"`
	HyperlinkType                     string   `json:"hyperlink_type,omitempty"`
	HyperlinkTypeLabel                string   `json:"hyperlink_type_label,omitempty"`
	HyperlinkVarOI                    string   `json:"hyperlink_variable_oi,omitempty"`
	HyperlinkVarName                  string   `json:"hyperlink_variable_name,omitempty"`
	HyperlinkOpensWindowCode          string   `json:"hyperlink_new_window_code,omitempty"`
	HyperlinkOpensWindow              string   `json:"hyperlink_new_window,omitempty"`
	URL                               string   `json:"url,omitempty"`
	UserIdentifier                    string   `json:"user_identifier,omitempty"`
	FormType                          string   `json:"form_type,omitempty"`
	TypeNameCode                      string   `json:"type_name_code,omitempty"`
	TypeName                          string   `json:"type_name,omitempty"`
	GroupRequiredCode                 string   `json:"group_required_code,omitempty"`
	GroupRequired                     string   `json:"group_required,omitempty"`
	RevisionTrackingCode              string   `json:"revision_tracking_code,omitempty"`
	RevisionTracking                  string   `json:"revision_tracking,omitempty"`
	InteractiveInterviewCode          string   `json:"interactive_interview_code,omitempty"`
	InteractiveInterview              string   `json:"interactive_interview,omitempty"`
	WebFormCode                       string   `json:"web_form_code,omitempty"`
	WebForm                           string   `json:"web_form,omitempty"`
	AccessibilityLanguageOptionCode   string   `json:"accessibility_language_option_code,omitempty"`
	AccessibilityLanguageOption       string   `json:"accessibility_language_option,omitempty"`
	AccessibilityLanguageVariableOI   string   `json:"accessibility_language_variable_oi,omitempty"`
	AccessibilityLanguageVariableName string   `json:"accessibility_language_variable_name,omitempty"`
	UseForCBDOnlyCode                 string   `json:"use_for_cbd_only_code,omitempty"`
	UseForCBDOnly                     string   `json:"use_for_cbd_only,omitempty"`
	SizeX                             string   `json:"size_x,omitempty"`
	SizeY                             string   `json:"size_y,omitempty"`
	DesignResolution                  string   `json:"design_resolution,omitempty"`
	HasContent                        bool     `json:"has_content"`
	ContentBytes                      int64    `json:"content_bytes,omitempty"`
	ComponentCount                    int      `json:"component_count"`
	ComponentTypes                    []string `json:"component_types,omitempty"`
	ComponentKinds                    []string `json:"component_kinds,omitempty"`
	ComponentVersions                 []int64  `json:"component_versions,omitempty"`
	LanguageOIs                       []string `json:"language_ois,omitempty"`
}

type SectionParagraphReferences struct {
	Template                      *ObjectRef  `json:"template,omitempty"`
	MessageType                   *ObjectRef  `json:"message_type,omitempty"`
	EditableProperty              *ObjectRef  `json:"editable_property,omitempty"`
	PageTemplate                  *ObjectRef  `json:"page_template,omitempty"`
	PaperType                     *ObjectRef  `json:"paper_type,omitempty"`
	PaperTypeVariable             *ObjectRef  `json:"paper_type_variable,omitempty"`
	IDVariable                    *ObjectRef  `json:"id_variable,omitempty"`
	Rule                          *ObjectRef  `json:"rule,omitempty"`
	StyleSheet                    *ObjectRef  `json:"style_sheet,omitempty"`
	FlowToPage                    *ObjectRef  `json:"flow_to_page,omitempty"`
	HyperlinkVariable             *ObjectRef  `json:"hyperlink_variable,omitempty"`
	AccessibilityLanguageVariable *ObjectRef  `json:"accessibility_language_variable,omitempty"`
	InitFunction                  *ObjectRef  `json:"init_function,omitempty"`
	ValidateFunction              *ObjectRef  `json:"validate_function,omitempty"`
	Styles                        []ObjectRef `json:"styles,omitempty"`
	NamedColors                   []ObjectRef `json:"named_colors,omitempty"`
	ColorFamilies                 []ObjectRef `json:"color_families,omitempty"`
	Fonts                         []ObjectRef `json:"fonts,omitempty"`
	ContainerLabels               []ObjectRef `json:"container_labels,omitempty"`
}
