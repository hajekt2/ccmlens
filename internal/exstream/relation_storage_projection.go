package exstream

import "github.com/hajekt2/ccmlens/internal/catalog"

// These helpers bind storage facts only. Every caller still supplies its own
// projected kind and role, and retains its own version selection and cap.
func storageResourceRelation(owners []objectVersion, relationKind, kind, role string) contentTreeResourceRelation {
	storage := resourceStorage(relationKind)
	return contentTreeResourceRelation{Owners: owners, RelationTable: storage.Table, TargetColumn: storage.TargetColumn, TargetTable: storage.TargetTable, Kind: kind, Role: role}
}

func storageObjectUse(relationKind, ownerKind, role string) SupportObjectUse {
	storage := resourceStorage(relationKind)
	return SupportObjectUse{RelationTable: storage.Table, RelationColumn: storage.TargetColumn, Table: storage.OwnerTable, Kind: ownerKind, Role: role}
}

func resourceStorage(kind string) catalog.RelationDescriptor {
	storage, ok := catalog.RelationDescriptorForKind(kind)
	if !ok || storage.TargetTable == "" {
		panic("unregistered resource storage: " + kind)
	}
	return storage
}
