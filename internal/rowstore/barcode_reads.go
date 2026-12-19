package rowstore

import "context"

// BarcodeReader reads stored build sections; DescriptionReader loads headers.
type BarcodeReader interface {
	// Exact owner tuple; all rows in SEQ_NUM order, including duplicates.
	ReadBarcodeSections(context.Context, int64, int64) ([]PhysicalRow, uint64, error)
}
