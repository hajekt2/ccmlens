package payload

// ReadButtonRecord reads the derived part of a live control, starting at the
// offset the base class finished on.
func ReadButtonRecord(c *Cursor) ButtonRecord {
	var b ButtonRecord
	visit := func(_ string, field *codecField, value codecProjectionValue, _ bool) {
		word := int32(value.word)
		switch field.name {
		case "Version":
			b.Version = word
		case "Tooltip":
			b.Tooltip, b.HasTooltip = value.text.string(), true
		case "ClickOn":
			b.ClickOn, b.HasClickOn = word, true
		case "ContentVariable":
			b.ContentVariable = word
		case "Caption":
			b.Caption = value.text.string()
		case "ButtonStyle":
			b.ButtonStyle = word
			b.HasImages = word == buttonRecordBitmapStyle
		case "ButtonBorderStyle":
			b.ButtonBorderStyle = word
		case "ClickedValue":
			b.ClickedValue = value.text.string()
		case "EdgeSize":
			b.EdgeSize = word
		case "FrameWidth":
			b.FrameWidth, b.HasSizing = word, true
		case "FontOI":
			b.FontOI, b.HasFontOI = word, true
		case "StandardSize":
			b.StandardSize, b.HasStandardSize = word, true
		case "CaptionDown":
			b.CaptionDown, b.HasCaptionDown = value.text.string(), true
		case "SignatureScope":
			b.SignatureScope, b.HasSignatureScope = word, true
		case "SignatureMethod":
			b.SignatureMethod, b.HasSignatureMethod = word, true
		case "Toggle":
			b.Toggle, b.HasToggle = word, true
		case "IsLockedOnSign":
			b.IsLockedOnSign, b.HasIsLockedOnSign = word, true
		case "RawWord1", "RawWord2":
			b.Words = append(b.Words, word)
		case "DownImagePlaceholder":
			b.DownImagePlaceholder, b.HasDownImagePlaceholder = word, true
		case "SelectionsVariable":
			b.SelectionsVariable, b.HasSelectionsVariable = word, true
		}
	}
	decodeCodecMode(c, &buttonRecordCodec, 0, false, visit, "")
	if c.Ok() {
		b.End = c.At()
	}
	return b
}
