package payload

// ButtonRecord is the derived class of a live control: the button, check box and
// radio group a person interacts with in an editable document. It is COMPTYPE
// 38, 39 and 40.
//
// It has no object framing of its own: the fields are plain and stop without a
// terminator. The version is a plain word rather than an object version, and the
// gates compare against it directly.
//
// The first string is the tooltip, the second is the caption, and the
// version-4 trailing string is the caption-down.

// A ButtonRecord is the derived part of a live control.
type ButtonRecord struct {
	// Version is the class's own format word, not an archive object version.
	// DXF reports it as the object's local-version.
	Version int32
	// Caption is the label the control shows, the second string the class stores.
	Caption string
	// ClickedValue is the value the control gives its content variable when
	// it is clicked, DXF's value-if-clicked. It is a bounded string rather
	// than a number: stored values include booleans, decimals and free text.
	ClickedValue string
	// ContentVariable is the OI of the variable the control's value is bound
	// to, DXF's content-variable-oi.
	ContentVariable int32
	// Tooltip is the class's first string, the tooltip attribute.
	Tooltip    string
	HasTooltip bool
	// EdgeSize and FrameWidth are the first two words after the clicked value,
	// DXF's button-edge-size and frame-width in logical units. HasSizing
	// reports the version gate that carries them.
	EdgeSize, FrameWidth int32
	HasSizing            bool
	// FontOI is the FONT row the control's text is set in, and StandardSize
	// DXF's standard-button-size. Each is behind its own version gate.
	FontOI          int32
	HasFontOI       bool
	StandardSize    int32
	HasStandardSize bool
	// ButtonStyle is the stored style selector. The raw value 2 selects the inline
	// bitmap form.
	ButtonStyle int32
	// ButtonBorderStyle is the stored border-style selector.
	ButtonBorderStyle int32
	// HasImages reports that the image form is present.
	HasImages bool
	// SignatureScope and SignatureMethod are the two signature words. They are
	// present in the version-4 tail even when their stored value is zero.
	SignatureScope, SignatureMethod       int32
	HasSignatureScope, HasSignatureMethod bool
	// CaptionDown is the version-4 trailing string.
	CaptionDown    string
	HasCaptionDown bool
	// ClickOn, Toggle and IsLockedOnSign are the three boolean words. Their stored
	// values must be 0 or 1; an out-of-domain word fails the sequential read.
	ClickOn, Toggle, IsLockedOnSign          int32
	HasClickOn, HasToggle, HasIsLockedOnSign bool
	// DownImagePlaceholder and SelectionsVariable are the two reference words
	// DXF reports as down-image-placeholder-variable and selections-variable.
	// Zero is a present stored reference, not an absent field.
	DownImagePlaceholder, SelectionsVariable       int32
	HasDownImagePlaceholder, HasSelectionsVariable bool
	// Words are the scalars this package locates but cannot name.
	Words []int32
	// End is the offset the reader reached, which for a live control is the
	// end of the payload.
	End int
}

// buttonRecordBitmapStyle is the button-style value that puts three bitmaps in
// the stream. It is a button-style enum value, not a separate image source
// field.
const buttonRecordBitmapStyle int32 = 2
