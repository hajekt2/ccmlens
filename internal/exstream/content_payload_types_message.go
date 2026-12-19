package exstream

// DecodedMessageContent exposes the byte-level framing and the two nested
// objects of MESSAGE.CONTENT. Outer block 102 is a zero-length compatibility
// block in version-104 payloads.
type DecodedMessageContent struct {
	ExtensionOffset             int64                                      `json:"extension_offset"`
	ExtensionBytes              int64                                      `json:"extension_bytes"`
	ExtensionAlignment          int64                                      `json:"extension_alignment_bytes"`
	TerminalEnvelopeOffset      int64                                      `json:"terminal_envelope_offset"`
	TerminalEnvelopeBytes       int64                                      `json:"terminal_envelope_bytes"`
	TerminalRecords             []DecodedMessageContentRecord              `json:"terminal_records"`
	StoredLiveControlProperties *DecodedMessageStoredLiveControlProperties `json:"stored_live_control_properties,omitempty"`
	Accessibility               *DecodedContentAccessibility               `json:"accessibility,omitempty"`
}

// DecodedMessageStoredLiveControlProperties is the nested editable-properties
// record in MESSAGE block 103. EditablePropertyOI is the OI of the
// EDITABLE_PROPERTY row the message's live editing settings use.
type DecodedMessageStoredLiveControlProperties struct {
	Version            int64 `json:"version"`
	EditablePropertyOI int64 `json:"editable_property_oi"`
}

// DecodedMessageContentRecord is one structurally bounded record in the
// terminal MESSAGE.CONTENT envelope. Marker values and byte ranges describe the
// framing only; the contained values are not interpreted.
type DecodedMessageContentRecord struct {
	Marker        int64 `json:"marker"`
	RecordOffset  int64 `json:"record_offset"`
	PayloadOffset int64 `json:"payload_offset"`
	PayloadBytes  int64 `json:"payload_bytes"`
}
