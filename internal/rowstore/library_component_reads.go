package rowstore

import "context"

// LibraryComponentReader reads one physical LIBRARYCOMPONENT header. It does
// not read owned COMPONENT rows or decode CONTENT.
type LibraryComponentReader interface {
	ReadLibraryComponentDescription(context.Context, string, any, bool) (PhysicalRow, uint64, error)
}
