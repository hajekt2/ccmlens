package designmodel

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// BundleOwnedRows is one owned child array a bundle read loaded: the physical
// table and its stored rows. Each row keeps every stored column, and the order
// is the adapter's primary-key order, which for every array in this group is
// (OWNER_OI, OWNER_VERSION, SEQ_NUM), so no read-side sort reorders anything.
type BundleOwnedRows struct {
	Table string
	Rows  []rowstore.Row
}

// BundleUnsupportedRelation names an owned child array the read reports but
// does not load, together with the reason. It is an explicit unsupported
// result: an empty array would read as "this owner stores no such rows", and
// the ownership key for this table is not established.
type BundleUnsupportedRelation struct {
	Table  string
	Reason string
}

// BundleObjectRead is one stored owner row and the owned arrays read with it.
// It holds the stored rows as read: nothing is decoded, defaulted or resolved.
type BundleObjectRead struct {
	Header      rowstore.Row
	Owned       []BundleOwnedRows
	Unsupported []BundleUnsupportedRelation
}

// The design-pack group reads one versioned owner row plus the child arrays the
// catalog relations link to it by OWNER_OI and OWNER_VERSION. A REF_OI on
// a child row is an outgoing reference, so it stays a stored OI and is never
// replaced by the referenced object's rows.

// ReadConnector reads one CONNECTOR at an exact (OI, VERSION).
func (model *Model) ReadConnector(ctx context.Context, oi, version int32) (*BundleObjectRead, error) {
	return model.readBundleOwner(ctx, "CONNECTOR", oi, version)
}

// ReadResourcePack reads one RESOURCE_PACK at an exact (OI, VERSION). The
// product calls this object a Design Pack.
func (model *Model) ReadResourcePack(ctx context.Context, oi, version int32) (*BundleObjectRead, error) {
	return model.readBundleOwner(ctx, "RESOURCE_PACK", oi, version)
}

// ReadRecipientProfile reads one RECIPIENT_PROFILE at an exact (OI, VERSION).
func (model *Model) ReadRecipientProfile(ctx context.Context, oi, version int32) (*BundleObjectRead, error) {
	return model.readBundleOwner(ctx, "RECIPIENT_PROFILE", oi, version)
}

// ReadTagSet reads one TAG_SET at an exact (OI, VERSION).
func (model *Model) ReadTagSet(ctx context.Context, oi, version int32) (*BundleObjectRead, error) {
	return model.readBundleOwner(ctx, "TAG_SET", oi, version)
}

// bundleRelationReason is the reason reported for an owned array the owner
// stores but the catalog relation registry does not link to it. It says what is
// missing, so the caller does not read the empty array as "this owner stores
// none".
const bundleRelationReason = "no ownership relation is defined for this table, so its rows are not selected by a guessed owner key"

// bundleUnsupportedRelations names owned child arrays the catalog relation
// registry does not link to the owner. TAGTEXT_COLOR, TAGTEXT_FONT and
// TAGTEXT_STYLE are TAG_SET's owned child tables, while the catalog carries
// only the TAG_SET -> TAGTEXT_COLOR link (relation TCLRXTS1). The other two are
// reported as unsupported instead of being read by an ownership predicate
// nothing declares.
var bundleUnsupportedRelations = map[string][]BundleUnsupportedRelation{
	"TAG_SET": {
		{Table: "TAGTEXT_FONT", Reason: bundleRelationReason},
		{Table: "TAGTEXT_STYLE", Reason: bundleRelationReason},
	},
}

// readBundleOwner reads one owner row and every owned array the catalog links
// to it, inside one transaction. A nil result means the exact identity is not
// stored; it is not an empty object.
func (model *Model) readBundleOwner(ctx context.Context, tableName string, oi, version int32) (*BundleObjectRead, error) {
	if oi <= 0 || version <= 0 {
		return nil, fmt.Errorf("%s read requires positive OI and VERSION", strings.ToLower(tableName))
	}
	table, ok := model.catalog.Table(tableName)
	if !ok {
		return nil, fmt.Errorf("catalog has no table %q", tableName)
	}
	if table.Versioning != catalog.Versioned {
		return nil, fmt.Errorf("%s is not a versioned owner", table.Name)
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin %s read: %w", table.Name, err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := model.readApprovalColorFields(ctx, tx, table.Name, rowstore.Predicate{
		{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}},
		{Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(version)}},
	}, 1)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		if err := tx.Rollback(); err != nil {
			return nil, fmt.Errorf("finish %s read: %w", table.Name, err)
		}
		return nil, nil
	}
	// Clone the shared list so a caller that edits one result cannot change
	// the list the next read reports.
	read := &BundleObjectRead{Header: rows[0], Unsupported: slices.Clone(bundleUnsupportedRelations[table.Name])}
	for _, relation := range model.catalog.VersionOwnedRelations(table.Name) {
		if relation.OwnerColumn.Column == "" || relation.OwnerVersionColumn.Column == "" {
			read.Unsupported = append(read.Unsupported, BundleUnsupportedRelation{Table: relation.Table, Reason: bundleRelationReason})
			continue
		}
		children, err := model.readApprovalColorFields(ctx, tx, relation.Table, rowstore.Predicate{
			{Column: relation.OwnerColumn.Column, Values: []rowstore.Value{rowstore.Int32Value(oi)}},
			{Column: relation.OwnerVersionColumn.Column, Values: []rowstore.Value{rowstore.Int32Value(version)}},
		}, 0)
		if err != nil {
			return nil, err
		}
		read.Owned = append(read.Owned, BundleOwnedRows{Table: relation.Table, Rows: children})
	}
	if err := tx.Rollback(); err != nil {
		return nil, fmt.Errorf("finish %s read: %w", table.Name, err)
	}
	return read, nil
}
