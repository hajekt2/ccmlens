package payload

// embeddedBitmapCodec declares the database image form. The leading word is a
// version word (normally -184), not a framed object. The packaged and
// bitmap-button forms are separate.
var embeddedBitmapCodec = codecClass{base: 0, versions: DrawingObjectVersions, plainDerived: true, fields: []codecField{
	pvScalar("LeadVersion"),
	tdGroup("Head", pvScalar("0"), pvScalar("1"), pvScalar("2"), pvScalar("3"), pvScalar("4"), pvScalar("5")),
	tdChild("Palette0", &paraColorCodec), tdChild("Palette1", &paraColorCodec), tdChild("Palette2", &paraColorCodec),
	tdGroup("Mid", pvScalar("0"), pvScalar("1"), pvScalar("2"), pvScalar("3"), pvScalar("4")),
	pvScalar("BitsCount"), {name: "Bits", kind: codecResource, count: "BitsCount"},
	pvScalar("Field1"), pvScalar("OriginalCount"), {name: "Original", kind: codecResource, count: "OriginalCount"},
	pvScalar("Field2", tdUntil(embeddedBitmapColorsBefore-1)),
	tdChild("Fore", &paraColorCodec, tdUntil(embeddedBitmapColorsBefore-1), pvExcept("Field2", 0)),
	tdChild("Back", &paraColorCodec, tdUntil(embeddedBitmapColorsBefore-1), pvExcept("Field2", 0)),
	pvScalar("Field3", tdUntil(embeddedBitmapField3Before-1)),
	pvScalar("Field4", tdUntil(embeddedBitmapField3Before-1)),
	tdChild("Tint", &paraColorCodec), pvScalar("Field5"), pvText("Name"), pvScalar("Field6"), pvText("Path"), pvText("Original2"),
}}

func init() { compileCodecWordPlan(&embeddedBitmapCodec) }
