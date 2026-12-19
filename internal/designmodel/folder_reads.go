package designmodel

import (
	"context"
	"fmt"
	"math"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FolderHeader is the read-only projection used by folder descriptions. It is
// not a complete stored row. The named fields keep their presentation; stored
// retains every typed catalog column the read selects, with no defaults and no
// interpretation.
type FolderHeader struct {
	OI                                                                              int32
	Name, Description, ParentOI                                                     rowstore.Value
	Created, CreatedBy, EditCount, EditedBy, LastEdited                             rowstore.Value
	CheckoutStatus, CheckoutUser, CheckoutDate                                      rowstore.Value
	InheritAccess, WorldAccess, RestrictObjects, ObjectsAllowed, InheritRestrict    rowstore.Value
	IsProject, ScheduledStart, ScheduledEnd, ActualStart, ActualEnd, ProjectManager rowstore.Value
	stored                                                                          rowstore.Row
}

// StoredFields copies every FOLDER column this read selected. It reports the
// stored transport value of each column and never fills an omission, so an
// absent key means the read did not select that column.
func (header FolderHeader) StoredFields() rowstore.Row { return cloneRow(header.stored) }

// FolderHeaderColumns returns the FOLDER columns the header read selects: every
// typed column in the catalog table. Order is stable and keeps the described
// fields first, so a caller that reads positionally is unaffected by the
// retained columns.
func FolderHeaderColumns() []string {
	return []string{
		"OI", "NAME", "DESCRIPTION", "FOLDER_OI",
		"EDIT_CREATED", "EDIT_CREATEDBY", "EDIT_EDITCOUNT", "EDIT_EDITEDBY", "EDIT_LASTEDITED",
		"CHECKOUTSTATUS", "CHECKOUTUSER", "CHECKOUTDATE",
		"INHERITACCESS", "WORLDACCESS", "RESTRICT_OBJECTS", "OBJECTS_ALLOWED", "INHERIT_RESTRICT",
		"IS_PROJECT", "SCH_START_DATE", "SCH_END_DATE", "ACTUAL_START_DATE", "ACTUAL_END_DATE", "PROJECT_MGR",
		"SYSTEM_OI", "EXPIRES", "OLD_FOLDER_OI", "REPO_DB_OI", "REPO_SYNC_TYPE", "REPO_EDIT_COUNT",
		"APPROVALPROCESS_OI", "EMAIL_NOTIFICATION", "EDIT_CREATEDBYOI", "EDIT_EDITEDBYOI", "CHECKOUTUSEROI",
	}
}

// FolderByName and FolderByOI select the lowest OI on a name collision, using
// the backend's name comparison rules. FOLDER is versionless, so mode does not
// affect the selection. A nil header means no matching object.
func (model *Model) FolderByName(ctx context.Context, name string) (*FolderHeader, LoadStats, error) {
	return model.readFolderHeader(ctx, rowstore.Predicate{{Column: "NAME", Values: []rowstore.Value{rowstore.TextValue(name)}}})
}

func (model *Model) FolderByOI(ctx context.Context, oi int64) (*FolderHeader, LoadStats, error) {
	if oi < math.MinInt32 || oi > math.MaxInt32 {
		return nil, LoadStats{}, nil
	}
	return model.readFolderHeader(ctx, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}})
}

func (model *Model) readFolderHeader(ctx context.Context, predicate rowstore.Predicate) (*FolderHeader, LoadStats, error) {
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin folder header read: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	fields := FolderHeaderColumns()
	// The port probes one extra row. Multiple folders may share a name; only
	// the first is selected.
	rows, _, err := tx.ReadFieldsWhere(ctx, "FOLDER", fields, predicate, 1)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read folder header: %w", err)
	}
	var result *FolderHeader
	if len(rows) != 0 {
		row := rows[0]
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("folder header OI: %w", err)
		}
		result = &FolderHeader{
			OI: oi, Name: row["NAME"], Description: row["DESCRIPTION"], ParentOI: row["FOLDER_OI"],
			Created: row["EDIT_CREATED"], CreatedBy: row["EDIT_CREATEDBY"], EditCount: row["EDIT_EDITCOUNT"],
			EditedBy: row["EDIT_EDITEDBY"], LastEdited: row["EDIT_LASTEDITED"],
			CheckoutStatus: row["CHECKOUTSTATUS"], CheckoutUser: row["CHECKOUTUSER"], CheckoutDate: row["CHECKOUTDATE"],
			InheritAccess: row["INHERITACCESS"], WorldAccess: row["WORLDACCESS"], RestrictObjects: row["RESTRICT_OBJECTS"],
			ObjectsAllowed: row["OBJECTS_ALLOWED"], InheritRestrict: row["INHERIT_RESTRICT"],
			IsProject: row["IS_PROJECT"], ScheduledStart: row["SCH_START_DATE"], ScheduledEnd: row["SCH_END_DATE"],
			ActualStart: row["ACTUAL_START_DATE"], ActualEnd: row["ACTUAL_END_DATE"], ProjectManager: row["PROJECT_MGR"],
			stored: cloneRow(row),
		}
		stats.RowsReturned = 1
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish folder header read: %w", err)
	}
	done = true
	return result, stats, nil
}
