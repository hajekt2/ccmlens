package exstream

type DecodedContentButton struct {
	Raw *DecodedContentRaw `json:"raw,omitempty"`

	ButtonType              string                            `json:"button_type"`
	Caption                 string                            `json:"caption"`
	ContentVariableOI       int64                             `json:"content_variable_oi"`
	ValueIfClicked          string                            `json:"value_if_clicked"`
	ConfigurationStatus     string                            `json:"configuration_status"`
	ConfigurationReason     string                            `json:"configuration_reason,omitempty"`
	SplitAllowed            *bool                             `json:"can_split,omitempty"`
	CaptionDown             *string                           `json:"caption_down,omitempty"`
	ClickOn                 *bool                             `json:"click_on,omitempty"`
	DelayComposition        string                            `json:"delay_composition,omitempty"`
	DesignVariableIndex     *int64                            `json:"design_variable_index,omitempty"`
	DownImagePlaceholderOI  *int64                            `json:"down_image_placeholder_variable_oi,omitempty"`
	EmbedInfo               *int64                            `json:"embed_info,omitempty"`
	EnabledVariableOI       *int64                            `json:"enabled_variable_oi,omitempty"`
	FlipHorizontal          *bool                             `json:"flip_horizontal,omitempty"`
	FlipVertical            *bool                             `json:"flip_vertical,omitempty"`
	FlowAround              string                            `json:"flow_around,omitempty"`
	FlowBreak               string                            `json:"flow_break,omitempty"`
	HorizontalAutoSize      *bool                             `json:"horizontal_auto_size,omitempty"`
	RelativePositionIgnored string                            `json:"ignore_relative,omitempty"`
	AvailableObjectsListed  *bool                             `json:"in_available_objects,omitempty"`
	IsLockedOnSign          *bool                             `json:"is_locked_on_sign,omitempty"`
	LocalVersion            *int64                            `json:"local_version,omitempty"`
	MetaPropertiesOptions   *string                           `json:"meta_properties_options,omitempty"`
	SelectionsVariableOI    *int64                            `json:"selections_variable_oi,omitempty"`
	SignatureMethod         *string                           `json:"signature_method,omitempty"`
	SignatureScope          *string                           `json:"signature_scope,omitempty"`
	Shadow                  string                            `json:"shadow,omitempty"`
	Tooltip                 *string                           `json:"tooltip,omitempty"`
	VerticalAutoSize        *bool                             `json:"vertical_auto_size,omitempty"`
	VariableIndex           *int64                            `json:"variable_index,omitempty"`
	Live                    *DecodedContentLive               `json:"live"`
	FontProps               Reported[DecodedContentFontProps] `json:"font_props,omitzero"`
	LockProportions         Reported[bool]                    `json:"lock_proportions,omitzero"`
	Dynamic                 Reported[int64]                   `json:"dynamic,omitzero"`
	CurrentAngle            Reported[int64]                   `json:"current_angle,omitzero"`
	CurrentAngleUnit        string                            `json:"current_angle_unit,omitempty"`
	PositionRelativeToAbove Reported[int64]                   `json:"position_relative_to_above,omitzero"`
	Pen                     Reported[bool]                    `json:"pen,omitzero"`
	PenStyle                string                            `json:"pen_style,omitempty"`
	PenColor                Reported[DecodedContentColor]     `json:"pen_color,omitzero"`
	PenWidth                Reported[int64]                   `json:"pen_width,omitzero"`
	PenWidthUnit            string                            `json:"pen_width_unit,omitempty"`
	Brush                   Reported[bool]                    `json:"brush,omitzero"`
	BrushFillColor          Reported[DecodedContentColor]     `json:"brush_fill_color,omitzero"`
	SizingStatus            string                            `json:"sizing_status"`
	SizingReason            string                            `json:"sizing_reason,omitempty"`
	ButtonEdgeSize          int64                             `json:"button_edge_size,omitempty"`
	FrameWidth              int64                             `json:"frame_width,omitempty"`
	StandardButtonSize      int64                             `json:"standard_button_size,omitempty"`
	SizingUnit              string                            `json:"sizing_unit,omitempty"`
	StyleStatus             string                            `json:"style_status"`
	StyleReason             string                            `json:"style_reason,omitempty"`
	ButtonBorderStyle       string                            `json:"button_border_style,omitempty"`
	ButtonStyle             string                            `json:"button_style,omitempty"`
	TextAlign               string                            `json:"text_align,omitempty"`
	Disabled                *bool                             `json:"disabled,omitempty"`
	Toggle                  *bool                             `json:"toggle,omitempty"`
}

// DecodedContentFontProps is the repository font reference stored in the
// control payload. Font family and point size remain relational FONT data and
// are resolved by font describe rather than copied into this byte decoder.
type DecodedContentFontProps struct {
	FontOI int64 `json:"font_oi"`
}

// DecodedContentLiveScope is the nested scoped object in the live-properties
// block 114, including its owned MetadataEntry records.
type DecodedContentLiveScope struct {
	Version                 int64                             `json:"version"`
	TableNumber             int64                             `json:"table_number"`
	OI                      int64                             `json:"oi"`
	Name                    string                            `json:"name"`
	Expires                 float64                           `json:"expires"`
	Status                  int64                             `json:"status"`
	OwnedMetadataEntryCount *int64                            `json:"owned_object_ref_metadata_count,omitempty"`
	OwnedMetadataEntry      []DecodedContentLiveMetadataEntry `json:"owned_object_ref_metadata,omitempty"`
}

// DecodedContentLiveMetadataEntry is one owned metadata record of the nested
// live scope.
type DecodedContentLiveMetadataEntry struct {
	Version          int64  `json:"version"`
	OwnerTableNumber int64  `json:"owner_table_number"`
	MetadataOI       int64  `json:"metadata_oi"`
	ValueText        string `json:"value_text"`
	ValueVarOI       int64  `json:"value_var_oi"`
}

// DecodedContentLiveList is one serialized live-properties list-items object.
// The list object is present in every supported live-properties payload, even
// when its count is zero.
type DecodedContentLiveList struct {
	Version int64                        `json:"version"`
	Items   []DecodedContentLiveListItem `json:"items"`
}

// DecodedContentLiveListItem is one display/value pair from a choice list.
type DecodedContentLiveListItem struct {
	Display string `json:"display"`
	Value   string `json:"value"`
}

// DecodedContentLiveAcroForm is the block-125 record. Active is serialized
// unconditionally; the remaining members are present only when Active is one.
type DecodedContentLiveAcroForm struct {
	Active         *bool                   `json:"active"`
	Name           *string                 `json:"name,omitempty"`
	Required       *bool                   `json:"required,omitempty"`
	Multiline      *bool                   `json:"multi_line,omitempty"`
	ListType       *int64                  `json:"list_type,omitempty"`
	VariableListOI *int64                  `json:"variable_list_oi,omitempty"`
	ChoiceList     *DecodedContentLiveList `json:"list_items,omitempty"`
	MaxLength      *int64                  `json:"max_length,omitempty"`
	ExtraLength    *int64                  `json:"extra_length,omitempty"`
}
