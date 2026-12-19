package rowstore

import "context"

// StyleReader loads stored uses; DescriptionReader loads physical headers.
// STYLE_USE belongs to the exact selected OWNER_OI/OWNER_VERSION pair.
type StyleReader interface {
	ReadStyleUses(context.Context, int64, int64) ([]PhysicalRow, uint64, error)
}
