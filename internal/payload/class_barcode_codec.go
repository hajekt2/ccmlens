package payload

// ReadBarcodeRecord reads the derived part of a barcode component through the
// shared declaration.
func ReadBarcodeRecord(c *Cursor) BarcodeRecord {
	var barcode BarcodeRecord
	visit := func(_ string, field *codecField, value codecProjectionValue, _ bool) {
		switch field.name {
		case "Symbology":
			barcode.Symbology = int32(value.word)
		case "Text":
			barcode.Text = value.text.string()
		case "Field1":
			barcode.Field1 = int32(value.word)
		case "Field2":
			barcode.Field2 = int32(value.word)
		}
	}
	value := decodeCodecMode(c, &barcodeRecordCodec, 0, false, visit, "")
	barcode.Version = value.version
	if c.Ok() {
		barcode.End = c.At()
	}
	return barcode
}
