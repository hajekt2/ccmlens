package exstream

import "github.com/hajekt2/ccmlens/internal/payload"

func init() {
	registerSequentialAdapter(13, adaptBarcode)
}

// The family adapter for a barcode use, COMPTYPE 13.
//
// A barcode payload is four fields: a symbology word, the string the barcode
// carries, and two trailing words. The sequential reader consumes the record
// exactly through base, optional version word, symbology and tagged string,
// landing on the terminator afterwards.
//
// # The symbology
//
// The symbology word is the code that selects Code 39, Code 128, a 2D symbology
// and the rest. Which code maps to which symbology is not established, so it is
// reported as the number the object stores under a name that says so. A
// barcode_symbology label can be added beside it when one is established, and
// adding one will not rename this field.
//
// # The two trailing words
//
// In DXF terms the two trailing members are the barcode auto-id flag
// and the show-HRI flag: the first word owns the auto-id attribute and the second
// owns the show-HRI attribute. The DXF schema supplies the boolean meanings. The
// adapter keeps an unrecognized word unknown instead of coercing it to a boolean.
func adaptBarcode(got payload.Component, a *sequentialDecode) {
	if got.Barcode == nil {
		return
	}
	adaptDecodedComponent(got, a)
	a.ownString(&a.result.BarcodeID, got.Barcode.Text, true)
	a.ownInt64(&a.result.BarcodeSymbologyCode,
		int64(got.Barcode.Symbology), true)

	a.result.BarcodeAutoID, a.result.ShowHRI = decodedBarcodeBools(got.Barcode.Field1, got.Barcode.Field2)
	if a.result.BarcodeAutoID == nil || a.result.ShowHRI == nil {
		a.result.BarcodeSettingsStatus = "unknown"
		a.result.BarcodeSettingsReason = "barcode-auto-id or show-hri is not a boolean"
	} else {
		a.result.BarcodeSettingsStatus = "decoded"
		a.result.BarcodeSettingsReason = ""
	}
	a.ownStrings(&a.result.Strings,
		[]string{got.Header.ReferenceName, got.Barcode.Text}, got.Header.HasReferenceName)

	a.ownReportedRect(&a.result.Rect, got.Header.Rect, got.Header.BaseComplete)

}

func decodedBarcodeBools(autoID, showHRI int32) (*bool, *bool) {
	decode := func(value int32) *bool {
		switch value {
		case 0:
			result := false
			return &result
		case 1:
			result := true
			return &result
		default:
			return nil
		}
	}
	return decode(autoID), decode(showHRI)
}
