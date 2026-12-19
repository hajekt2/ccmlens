package exstream

// DecodedContentTextFrame contains the validated appearance and message-space
// settings owned by a type-8 text-frame payload. Template-message-type and
// other frame flags remain proprietary boundaries until independently mapped.
type DecodedContentTextFrame struct {
	Name                    string                        `json:"name"`
	RefID                   int64                         `json:"ref_id,omitempty"`
	LockProportions         Reported[bool]                `json:"lock_proportions,omitzero"`
	Dynamic                 Reported[int64]               `json:"dynamic,omitzero"`
	CurrentAngle            Reported[int64]               `json:"current_angle,omitzero"`
	CurrentAngleUnit        string                        `json:"current_angle_unit,omitempty"`
	PositionRelativeToAbove Reported[int64]               `json:"position_relative_to_above,omitzero"`
	Pen                     Reported[bool]                `json:"pen,omitzero"`
	PenStyle                string                        `json:"pen_style,omitempty"`
	PenColor                Reported[DecodedContentColor] `json:"pen_color,omitzero"`
	PenWidth                Reported[int64]               `json:"pen_width,omitzero"`
	PenWidthUnit            string                        `json:"pen_width_unit,omitempty"`
	SettingsStatus          string                        `json:"settings_status"`
	SettingsReason          string                        `json:"settings_reason,omitempty"`
	TemplateOI              *int64                        `json:"template_oi,omitempty"`
	MessageTypeOI           int64                         `json:"message_type_oi,omitempty"`
	MaximumMessages         int64                         `json:"maximum_messages,omitempty"`
	FrameSpaceUse           string                        `json:"frame_space_use,omitempty"`
	LayoutStatus            string                        `json:"layout_status"`
	LayoutReason            string                        `json:"layout_reason,omitempty"`
	SplitAllowed            *bool                         `json:"can_split,omitempty"`
	DelayComposition        string                        `json:"delay_comp,omitempty"`
	DesignVariableIndex     *int64                        `json:"design_var_ndx,omitempty"`
	EmbedInfo               *int64                        `json:"embed_info,omitempty"`
	FlipHorizontal          *bool                         `json:"flip_h,omitempty"`
	FlipVertical            *bool                         `json:"flip_v,omitempty"`
	FlowAround              string                        `json:"flow_around,omitempty"`
	FlowBreak               string                        `json:"flow_break,omitempty"`
	HorizontalAutoSize      *bool                         `json:"h_auto_size,omitempty"`
	RelativePositionIgnored string                        `json:"ignore_relative,omitempty"`
	AvailableObjectsListed  *bool                         `json:"in_available_objects,omitempty"`
	Shadow                  string                        `json:"shadow,omitempty"`
	TemplateMessageTypeOI   *int64                        `json:"template_message_type_oi,omitempty"`
	VerticalAutoSize        *bool                         `json:"v_auto_size,omitempty"`
}
