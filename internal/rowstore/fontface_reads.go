package rowstore

import "context"

// FontFaceReader loads stored sizes; DescriptionReader loads physical headers.
// Sizes belong to OWNER_OI alone; no owner version is inferred.
type FontFaceReader interface {
	ReadFontFaceSizes(context.Context, int64) ([]PhysicalRow, uint64, error)
}
