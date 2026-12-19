package payload

// BarcodeRecord is the derived class of a barcode component, COMPTYPE 13.
//
// Its class base is -101, and it uses the optional-version idiom with a
// threshold of 1: a leading word below 1 is the version and the first field
// follows it, anything else is that field.
type BarcodeRecord struct {
	Version Version
	// Symbology is the field the optional version sits in front of.
	Symbology int32
	// Text is the value the barcode encodes.
	Text string
	// Field1 and Field2 are the two words it ends with.
	Field1, Field2 int32
	// End is the offset after the object's terminator.
	End int
}

// BarcodeRecordBase is the class base, and barcodeRecordVerBelow the value the
// leading word must be under to be a version.
const (
	BarcodeRecordBase     int32 = -101
	barcodeRecordVerBelow int32 = 1
)
