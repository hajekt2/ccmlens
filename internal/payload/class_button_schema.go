package payload

// buttonRecordCodec declares the plain derived form. The own version is a plain
// field, not a framed object version: neither an object header nor a terminator
// surrounds these fields.
const (
	buttonRecordSizingAfter       int64 = 0
	buttonRecordFontAfter         int64 = 1
	buttonRecordStandardSizeAfter int64 = 2
	buttonRecordTailFrom          int64 = 4
	buttonRecordClickTypeFrom     int64 = 4
)

var buttonRecordCodec = codecClass{
	plainDerived: true,
	fields: []codecField{
		{name: "Version", kind: codecU32, allowed: []int32{0, 1, 2, 3, 4, 5}, failureStop: boundaryButtonVersion},
		pvText("Tooltip"),
		tdDomain(pvScalar("ClickOn"), 0, 1),
		pvScalar("ContentVariable"),
		pvText("Caption"),
		pvScalar("ButtonStyle"), pvScalar("ButtonBorderStyle"),
		pvText("ClickedValue"),
		// Style 2 carries up/down/hover presence selectors. Only absence is declared;
		// a present bitmap is a form this declaration does not read.
		{name: "UpImagePresent", kind: codecU32, conditions: []codecCondition{pvGate("ButtonStyle", int64(buttonRecordBitmapStyle), int64(buttonRecordBitmapStyle))}, allowed: []int32{0}, failureStop: boundaryButtonUpBitmap},
		{name: "DownImagePresent", kind: codecU32, conditions: []codecCondition{pvGate("ButtonStyle", int64(buttonRecordBitmapStyle), int64(buttonRecordBitmapStyle))}, allowed: []int32{0}, failureStop: boundaryButtonDownBitmap},
		{name: "HoverImagePresent", kind: codecU32, conditions: []codecCondition{pvGate("ButtonStyle", int64(buttonRecordBitmapStyle), int64(buttonRecordBitmapStyle))}, allowed: []int32{0}, failureStop: boundaryButtonHoverBitmap},
		pvScalar("EdgeSize", pvGate("Version", buttonRecordSizingAfter+1, 1<<31-1)),
		pvScalar("FrameWidth", pvGate("Version", buttonRecordSizingAfter+1, 1<<31-1)),
		pvScalar("FontOI", pvGate("Version", buttonRecordFontAfter+1, 1<<31-1)),
		pvScalar("StandardSize", pvGate("Version", buttonRecordStandardSizeAfter+1, 1<<31-1)),
		pvText("CaptionDown", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		pvScalar("SignatureScope", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		pvScalar("SignatureMethod", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		tdDomain(pvScalar("Toggle", pvGate("Version", buttonRecordTailFrom, 1<<31-1)), 0, 1),
		pvScalar("RawWord1", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		tdDomain(pvScalar("IsLockedOnSign", pvGate("Version", buttonRecordTailFrom, 1<<31-1)), 0, 1),
		pvScalar("RawWord2", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		pvScalar("DownImagePlaceholder", pvGate("Version", buttonRecordTailFrom, 1<<31-1)),
		pvScalar("SelectionsVariable", pvGate("Version", buttonRecordClickTypeFrom+1, 1<<31-1)),
	},
}

func init() {
	compileCodecWordPlan(&buttonRecordCodec)
}
