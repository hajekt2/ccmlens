package payload

// textFrameRecordCodec reads the derived text-frame record. The final word is
// read and not reported.
var textFrameRecordCodec = codecClass{
	base: TextFrameRecordBase, versions: TextFrameRecordVersions,
	optionalVersion: true, optionalVersionBelow: textFrameRecordVerBelow,
	usesExternalTextVersion: true,
	fields: []codecField{
		pvScalar("Field1"), pvScalar("Field2"), pvScalar("Field3"),
		pvScalar("SpaceUse", pvGate("$textVersion", -1<<31, int64(textFrameRecordDiscardBefore)-1)),
	},
}

func init() { compileCodecWordPlan(&textFrameRecordCodec) }
