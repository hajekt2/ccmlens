package designmodel

import (
	"sync"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Model loads catalog-backed projections and complete rows, then applies shared
// design-model rules.
type Model struct {
	store         rowstore.ReadStore
	schema        *rowstore.PhysicalSchema
	catalog       *catalog.Catalog
	foldersMu     sync.Mutex
	foldersLoaded bool
	folderNodes   []FolderNode
	foldersErr    error
}
