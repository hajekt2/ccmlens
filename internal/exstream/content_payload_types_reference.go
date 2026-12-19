package exstream

// DecodedContentReferenceSettings contains the payload-owned properties of a
// library-component reference.
type DecodedContentReferenceSettings struct {
	RuleOverridden    *bool  `json:"rule_overridden,omitempty"`
	SortVariableOI    *int64 `json:"sort_variable_oi,omitempty"`
	SortVariableIndex *int64 `json:"sort_variable_index,omitempty"`
	TabIndex          *int64 `json:"tab_index,omitempty"`
	PageNumber        *bool  `json:"page_number,omitempty"`
	// ImageOI is the version-gated image object instance of the reference record,
	// the image OI of the library-component reference.
	ImageOI *int64 `json:"image_oi,omitempty"`
	// Raw groups one scalar word and three counted int32 runs of the reference
	// record. Each run's label ("slot 1" to "slot 3") names the list its
	// elements are stored in, not the separate count stored before it. The
	// record establishes each value's order, count, and element type, but no
	// meaning for any of them.
	Raw *DecodedContentRaw `json:"raw,omitempty"`
}
