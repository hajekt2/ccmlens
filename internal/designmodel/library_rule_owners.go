package designmodel

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// RuleOwnedRow preserves exact stored owner/version/TN fields. A versionless
// component edge keeps missing fields missing, not a selected header version.
type RuleOwnedRow struct {
	fields  rowstore.Row
	ownerTN int32
}

func (row RuleOwnedRow) StoredFields() rowstore.Row         { return cloneRow(row.fields) }
func (row RuleOwnedRow) Stored(field string) rowstore.Value { return row.fields[field] }
func (row RuleOwnedRow) Text(field string) string           { return scalarReadText(row.Stored(field)) }
func (row RuleOwnedRow) Integer(field string, required bool) (int64, error) {
	if row.Stored(field).IsNull() {
		if required {
			return 0, fmt.Errorf("rule component %s must not be NULL", field)
		}
		return 0, nil
	}
	return strconv.ParseInt(row.Text(field), 10, 64)
}
func (model *Model) LibraryRuleRelationRows(ctx context.Context, table string, projection rowstore.Projection) ([]RuleOwnedRow, LoadStats, error) {
	owner := ""
	if strings.HasPrefix(table, "LIBRARYRULE_X_") {
		owner = "LIBRARYRULE"
	} else if strings.HasSuffix(table, "_X_RULE") && table != "COMPONENT_X_RULE" {
		for _, link := range model.catalog.DatabaseRelations() {
			if link.ForeignTable != table {
				continue
			}
			oi, version := false, false
			for _, field := range link.Fields {
				oi = oi || field.Name == "OI" && field.ForeignName == "OWNER_OI"
				version = version || field.Name == "VERSION" && field.ForeignName == "OWNER_VERSION"
			}
			if oi && version {
				if owner != "" && owner != link.Table {
					return nil, LoadStats{}, fmt.Errorf("ambiguous rule owner %s", table)
				}
				owner = link.Table
			}
		}
	}
	tn := int32(0)
	if owner != "" {
		definition, ok := model.catalog.Table(owner)
		if !ok || definition.TableNumber == nil {
			return nil, LoadStats{}, fmt.Errorf("missing rule owner %s", table)
		}
		tn = int32(*definition.TableNumber)
	} else if table != "COMPONENT_X_RULE" {
		return nil, LoadStats{}, fmt.Errorf("unsupported rule relation %s", table)
	}
	rows, stats, err := model.libraryRuleProjection(ctx, table, projection)
	var result []RuleOwnedRow
	for _, row := range rows {
		result = append(result, RuleOwnedRow{fields: cloneRow(row), ownerTN: tn})
	}
	return result, stats, err
}
func (model *Model) LibraryRuleComponentPresence(ctx context.Context) (bool, LoadStats, error) {
	return componentPresenceStats(model.store.ReadLibraryRuleComponentPresence(ctx))
}

// LibraryRuleComponentUses reads the components that name any of the rules it is
// given, keyed by the rule each row names. limit caps the rows each statement
// returns and zero reads every row. A read of many rules names each of them in
// one IN-list, so the answer is split by the reference column the statement
// projects for it.
func (model *Model) LibraryRuleComponentUses(ctx context.Context, ois []int64, column string, relation bool, tables map[string]string, mode VersionMode, limit int, content bool) (map[int64][]RuleOwnedRow, LoadStats, error) {
	ids := referenceIDs(ois)
	result := make(map[int64][]RuleOwnedRow, len(ids))
	if len(ids) == 0 {
		return result, LoadStats{}, nil
	}
	references := make([]int32, len(ids))
	for index, id := range ids {
		references[index] = int32(id)
	}
	rows, n, err := model.store.ReadLibraryRuleComponentUses(ctx, references, column, relation, tables, mode == ModeApproved, limit, content)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}
	if err != nil {
		return nil, stats, err
	}
	batched := len(ids) > 1
	for _, row := range rows {
		owned := RuleOwnedRow{fields: cloneRow(row)}
		ref := ids[0]
		if batched {
			if ref, err = owned.Integer("REF_OI", true); err != nil {
				return nil, stats, err
			}
		}
		result[ref] = append(result[ref], owned)
	}
	return result, stats, nil
}
func (model *Model) LibraryRuleLabelOwners(ctx context.Context, request rowstore.LibraryRuleLabelRequest) ([]RuleOwnedRow, LoadStats, error) {
	rows, n, err := model.store.ReadLibraryRuleLabelOwners(ctx, request)
	var result []RuleOwnedRow
	for _, row := range rows {
		result = append(result, RuleOwnedRow{fields: cloneRow(row)})
	}
	return result, LoadStats{Batches: 1, RowsRead: len(rows), RowsReturned: len(rows), Statements: n}, err
}
