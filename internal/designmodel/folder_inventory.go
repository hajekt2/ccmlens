package designmodel

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// FolderNode is a read-only graph projection, never a complete row.
type FolderNode struct {
	OI, ParentOI int64
	Name         string
}

// FolderInventory reads only the three columns needed for ancestor paths and
// children. The graph is cached per model; callers receive their own slice.
func (model *Model) FolderInventory(ctx context.Context) ([]FolderNode, LoadStats, error) {
	model.foldersMu.Lock()
	defer model.foldersMu.Unlock()
	if model.foldersLoaded {
		return append([]FolderNode(nil), model.folderNodes...), LoadStats{}, model.foldersErr
	}
	stats := LoadStats{}
	exists, statements, err := model.hasPhysicalTable(ctx, "FOLDER")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil || !exists {
		model.foldersLoaded, model.foldersErr = true, err
		return nil, stats, err
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, stats, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	rows, err := tx.ReadScalarColumns(ctx, "FOLDER", []string{"OI", "FOLDER_OI", "NAME"}, []string{"FOLDER_OI"})
	stats.Batches++
	stats.Statements += tx.Counters().Statements
	stats.RowsRead = len(rows)
	if err != nil {
		model.foldersLoaded, model.foldersErr = true, err
		return nil, stats, err
	}
	var nodes []FolderNode
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, stats, fmt.Errorf("folder inventory OI: %w", err)
		}
		name, ok := row["NAME"].Text()
		if !ok {
			return nil, stats, fmt.Errorf("folder inventory NAME is NULL")
		}
		parent, _ := strconv.ParseInt(strings.TrimSpace(row["FOLDER_OI"].ReadText()), 10, 64)
		nodes = append(nodes, FolderNode{OI: int64(oi), ParentOI: parent, Name: name})
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, err
	}
	done = true
	model.foldersLoaded, model.folderNodes = true, nodes
	stats.RowsReturned = len(nodes)
	return append([]FolderNode(nil), nodes...), stats, nil
}

// FolderMember is one stored row a folder holds. A folder holds one row per
// stored version of an object, so one object appears once per version.
// HasVersion says whether the row's table stores a version at all: a message
// type and a named flow have no VERSION column. Name is the stored text, empty
// for a row stored without one, such as the inline rule an owner carries.
type FolderMember struct {
	Kind, Table string
	OI          int64
	Name        string
	Version     int64
	HasVersion  bool
}

var folderObjectTables = []struct{ kind, table string }{
	{"application", "APPLICATION"}, {"document", "DOCUMENT"}, {"page", "MESSAGE"},
	{"section", "SECTION"}, {"variable", "E_VARIABLE"}, {"data_file", "EX_DATAFILE"},
	{"output_queue", "OUTPUT_QUEUE"}, {"library_component", "LIBRARYCOMPONENT"},
	{"rule", "LIBRARYRULE"}, {"function", "EFUNCTION"}, {"field", "FORM_FIELD"},
	{"style_sheet", "STYLE_SHEET"}, {"paper_type", "E_PAPERTYPE"},
	{"page_template", "PAGETEMPLATE"}, {"template", "E_TEMPLATE"},
	{"message_type", "MESSAGETYPE"}, {"named_flow", "NAMED_FLOW"},
	{"banner_page", "BANNER_PAGE"}, {"output_device", "OUTDEV"}, {"inserter", "INSERT_DEVICE"},
}

// folderCandidate is one table that can hold rows of a folder, and whether that
// table's family stores a version.
type folderCandidate struct {
	kind       string
	table      string
	hasVersion bool
}

// folderObjectCandidates walks the candidate tables in a fixed order, and stops
// at the first table the repository does not have or that has no FOLDER_OI
// column.
func (model *Model) folderObjectCandidates(ctx context.Context) ([]folderCandidate, LoadStats, error) {
	stats := LoadStats{}
	var candidates []folderCandidate
	for _, candidate := range folderObjectTables {
		exists, statements, err := model.hasPhysicalTable(ctx, candidate.table)
		stats.Statements += statements
		stats.PhysicalSchemaStatements += statements
		if err != nil {
			return candidates, stats, err
		}
		if !exists {
			break
		}
		columns, statements, err := model.physicalColumns(ctx, candidate.table)
		stats.Statements += statements
		stats.PhysicalSchemaStatements += statements
		if err != nil {
			return candidates, stats, err
		}
		if !columns["FOLDER_OI"] {
			break
		}
		candidates = append(candidates, folderCandidate{kind: candidate.kind, table: candidate.table, hasVersion: columns["VERSION"]})
	}
	return candidates, stats, nil
}

// folderMemberFromRow projects one stored row of a candidate table. A version the
// row does not record as a readable integer is left zero, so the published entry
// omits it the way every other published identity reports an unrecorded version.
func folderMemberFromRow(candidate folderCandidate, row rowstore.Row) (FolderMember, error) {
	oi, err := int32FromValue(row["OI"])
	if err != nil {
		return FolderMember{}, fmt.Errorf("%s folder member OI: %w", candidate.table, err)
	}
	version, _ := row["VERSION"].Int32()
	return FolderMember{
		Kind:       candidate.kind,
		Table:      candidate.table,
		OI:         int64(oi),
		Name:       row["NAME"].ReadText(),
		Version:    int64(version),
		HasVersion: candidate.hasVersion,
	}, nil
}

// FolderMembers reads the rows a folder holds instead of only counting them, in
// one filtered scalar read per candidate table. It preserves candidate order and
// zero omission, and returns the rows grouped by kind in that order.
func (model *Model) FolderMembers(ctx context.Context, folderOI int64) ([]FolderMember, LoadStats, error) {
	stats := LoadStats{}
	if folderOI < math.MinInt32 || folderOI > math.MaxInt32 {
		return nil, stats, fmt.Errorf("folder OI exceeds signed 32-bit range")
	}
	candidates, probeStats, err := model.folderObjectCandidates(ctx)
	addStats(&stats, probeStats)
	if err != nil {
		return nil, stats, err
	}
	var result []FolderMember
	if len(candidates) == 0 {
		return nil, stats, nil
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, stats, err
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	predicate := rowstore.Predicate{{Column: "FOLDER_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(folderOI))}}}
	for _, candidate := range candidates {
		fields := []string{"OI", "NAME"}
		if candidate.hasVersion {
			fields = append(fields, "VERSION")
		}
		rows, _, err := tx.ReadFieldsWhere(ctx, candidate.table, fields, predicate, 0)
		stats.Batches++
		stats.RowsRead += len(rows)
		if err != nil {
			stats.Statements += tx.Counters().Statements
			return result, stats, fmt.Errorf("read %s rows of folder %d: %w", candidate.table, folderOI, err)
		}
		for _, row := range rows {
			member, err := folderMemberFromRow(candidate, row)
			if err != nil {
				stats.Statements += tx.Counters().Statements
				return result, stats, err
			}
			result = append(result, member)
		}
	}
	stats.Statements += tx.Counters().Statements
	stats.RowsReturned = len(result)
	if err := tx.Rollback(); err != nil {
		return result, stats, err
	}
	done = true
	return result, stats, nil
}

func (model *Model) physicalColumns(ctx context.Context, table string) (map[string]bool, uint64, error) {
	return model.schema.ColumnSet(ctx, table)
}
