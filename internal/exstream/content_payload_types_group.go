package exstream

type DecodedContentMember struct {
	PayloadBytes         int64                                  `json:"payload_bytes"`
	Header               string                                 `json:"header"`
	RefID                int64                                  `json:"ref_id"`
	ReferenceName        string                                 `json:"reference_name"`
	AppearanceStatus     string                                 `json:"appearance_status,omitempty"`
	Appearance           *DecodedContentAppearance              `json:"appearance,omitempty"`
	Component            Reported[DecodedContentComponent]      `json:"component,omitzero"`
	Accessibility        *DecodedContentAccessibility           `json:"accessibility,omitempty"`
	Rect                 Reported[DecodedContentRect]           `json:"rect,omitzero"`
	TextStatus           string                                 `json:"text_status"`
	TextReason           string                                 `json:"text_reason,omitempty"`
	TextComponent        *DecodedContentTextComponent           `json:"text_component,omitempty"`
	TextSettings         Reported[DecodedContentTextSettings]   `json:"text_settings,omitzero"`
	BasicLinks           Reported[[]DecodedContentBasicLink]    `json:"basic_links,omitzero"`
	VariableLinks        Reported[[]DecodedContentVariableLink] `json:"variable_links,omitzero"`
	InternalLinks        Reported[[]DecodedContentInternalLink] `json:"internal_links,omitzero"`
	EmbeddedObjectStatus string                                 `json:"embedded_object_status,omitempty"`
	EmbeddedObjectReason string                                 `json:"embedded_object_reason,omitempty"`
	EmbeddedObjects      []DecodedContentEmbeddedObject         `json:"embedded_objects,omitempty"`
}

// DecodedContentEmbeddedObject is the validated wrapper record owned by a
// component-group member. The referenced child remains a separate COMPONENT
// payload and is decoded independently.
type DecodedContentEmbeddedObject struct {
	ComponentType             int64               `json:"component_type"`
	DXFElement                string              `json:"dxf_element"`
	RefID                     int64               `json:"ref_id"`
	LowerLeftX                int64               `json:"lower_left_x"`
	LowerLeftY                int64               `json:"lower_left_y"`
	OffsetX                   int64               `json:"offset_x"`
	OffsetY                   int64               `json:"offset_y"`
	Width                     int64               `json:"width"`
	Height                    int64               `json:"height"`
	Unit                      string              `json:"unit"`
	DocxAnchor                bool                `json:"docx_anchor"`
	DocxLineAnchor            bool                `json:"docx_line_anchor"`
	FromDXFImport             bool                `json:"from_dxf_import"`
	EmbedAnchor               string              `json:"embed_anchor"`
	EmbedClearFloatingObjects string              `json:"embed_clear_floating_objects"`
	EmbedMarginBottom         int64               `json:"embed_margin_bottom"`
	EmbedMarginLeft           int64               `json:"embed_margin_left"`
	EmbedMarginRight          int64               `json:"embed_margin_right"`
	EmbedMarginTop            int64               `json:"embed_margin_top"`
	EmbedMethod               string              `json:"embed_method"`
	LineColor                 DecodedContentColor `json:"line_color"`
	LineWeight                int64               `json:"line_weight"`
}
