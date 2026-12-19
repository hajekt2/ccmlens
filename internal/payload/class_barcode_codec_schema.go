package payload

// barcodeRecordCodec declares the derived barcode record. Field1 and Field2
// remain raw stored words: their meanings are not established.
var barcodeRecordCodec = codecClass{
	base: BarcodeRecordBase, versions: BarcodeRecordVersions,
	optionalVersion: true, optionalVersionBelow: barcodeRecordVerBelow,
	fields: []codecField{
		pvScalar("Symbology"), pvText("Text"),
		pvScalar("Field1"), pvScalar("Field2"),
	},
}

func init() { compileCodecWordPlan(&barcodeRecordCodec) }
