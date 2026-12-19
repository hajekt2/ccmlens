package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// LiveAuthoringImage is an exact-version stored-fact read. Opaque icon bytes,
// hidden-command text and unknown settings remain unchanged. This is not an
// effective settings calculation or an application ownership projection.
type LiveAuthoringImage struct {
	Header Header
	owned  map[string][]rowstore.Row
}

func (image LiveAuthoringImage) OwnedRows(table string) []rowstore.Row {
	rows := image.owned[table]
	result := make([]rowstore.Row, len(rows))
	for i, row := range rows {
		result[i] = cloneRow(row)
	}
	return result
}

// The roster follows the owned arrays, not incoming references. In particular,
// LDUIN_X_LDACT belongs to LIVE_UINTERFACE, not to LIVE_ACTION.
func liveAuthoringArrays(table string) ([]string, bool) {
	switch table {
	case "LIVE_ACTION":
		return nil, true
	case "LIVE_CTOOLBAR":
		return []string{"LIVE_CTOOLBTN"}, true
	case "LIVE_THEME":
		return []string{"LIVE_STYLE"}, true
	case "LIVE_UINTERFACE":
		return []string{"LDUIN_X_LDACT", "LIVE_VIEW_X_FILTER"}, true
	default:
		return nil, false
	}
}

// ReadLiveAuthoring reads one physical version and its owned rows on one read
// transaction. It makes no latest/approved substitution and never resolves
// referenced objects. A store that serves only projected rows refuses this
// read. LIVE_SETTINGS and EMPOWER_SETTINGS use LoadInteractiveSettings instead.
func (model *Model) ReadLiveAuthoring(ctx context.Context, table string, target ObjectVersion) (*LiveAuthoringImage, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	arrays, ok := liveAuthoringArrays(table)
	if !ok || target.OI <= 0 || target.Version <= 0 {
		return nil, LoadStats{}, fmt.Errorf("live authoring read requires a known table and positive exact OI/VERSION")
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, err
	}
	defer tx.Rollback()
	stats := LoadStats{Batches: 1}
	key := rowstore.Row{"OI": rowstore.Int32Value(target.OI), "VERSION": rowstore.Int32Value(target.Version)}
	row, err := tx.ReadByPrimaryKey(ctx, table, key)
	stats.Statements = tx.Counters().Statements
	if err != nil {
		return nil, stats, err
	}
	entry, ok := model.catalog.Table(table)
	if !ok {
		return nil, stats, fmt.Errorf("catalog has no live authoring table %s", table)
	}
	if err := validateCompleteImage(entry, row); err != nil {
		return nil, stats, err
	}
	header, err := newHeader(entry, row, 0, false)
	if err != nil {
		return nil, stats, err
	}
	if header.OI() != target.OI || header.Version() != target.Version {
		return nil, stats, fmt.Errorf("live authoring header identity mismatch")
	}
	image := &LiveAuthoringImage{Header: header, owned: make(map[string][]rowstore.Row, len(arrays))}
	stats.RowsRead, stats.RowsReturned = 1, 1
	for _, array := range arrays {
		rows, truncated, readErr := tx.ReadWhere(ctx, array, rowstore.Predicate{
			{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(target.OI)}},
			{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(target.Version)}},
		}, maxRowsPerBatch)
		stats.Batches++
		stats.Statements = tx.Counters().Statements
		stats.RowsRead += len(rows)
		if readErr != nil {
			return nil, stats, readErr
		}
		if truncated {
			return nil, stats, fmt.Errorf("live authoring owned rows exceed read bound for %s", array)
		}
		childTable, ok := model.catalog.Table(array)
		if !ok {
			return nil, stats, fmt.Errorf("catalog has no live authoring owned table %s", array)
		}
		seen := make(map[int32]bool, len(rows))
		for _, child := range rows {
			if err := validateCompleteImage(childTable, child); err != nil {
				return nil, stats, err
			}
			sequence, err := int32FromValue(child["SEQ_NUM"])
			if err != nil || seen[sequence] {
				return nil, stats, fmt.Errorf("live authoring invalid or duplicate SEQ_NUM for %s", array)
			}
			seen[sequence] = true
			oi, oiErr := int32FromValue(child["OWNER_OI"])
			version, versionErr := int32FromValue(child["OWNER_VERSION"])
			if oiErr != nil || versionErr != nil || oi != target.OI || version != target.Version {
				return nil, stats, fmt.Errorf("live authoring owned identity mismatch for %s", array)
			}
			image.owned[array] = append(image.owned[array], cloneRow(child))
		}
		stats.RowsReturned += len(rows)
	}
	return image, stats, nil
}
