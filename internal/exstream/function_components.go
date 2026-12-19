package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) functionComponentUses(ctx context.Context, oi int64, relation bool, mode string, bound int) ([]ComponentUse, bool, error) {
	return s.sourceComponentUses(ctx, oi, "MANYFUNC_OI", relation, mode, false, bound)
}

type sourceComponentUseRow interface {
	Text(string) string
	Integer(string, bool) (int64, error)
}

func (s Store) sourceComponentUses(ctx context.Context, oi int64, column string, relation bool, mode string, rule bool, bound int) ([]ComponentUse, bool, error) {
	if s.readModel == nil {
		return nil, false, fmt.Errorf("FUNCTION component uses require the shared read model")
	}
	tables, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, false, err
	}
	var rows []sourceComponentUseRow
	var truncated bool
	// Describe publishes has_content and content_bytes of every use, and the walk
	// publishes neither, so the payload projection follows the caller's bound: a
	// bounded read is a describe list, an unbounded one is a walk.
	content := bound > 0
	if rule {
		items, _, err := s.readModel.LibraryRuleComponentUses(ctx, []int64{oi}, column, relation, tables, designmodel.VersionMode(mode), componentUseReadLimit(bound), content)
		if err != nil {
			return nil, false, err
		}
		items[oi], truncated = readWithinComponentUseBound(items[oi], bound)
		for _, item := range items[oi] {
			rows = append(rows, item)
		}
	} else {
		items, _, err := s.readModel.FunctionComponentUses(ctx, oi, relation, tables, designmodel.VersionMode(mode), componentUseReadLimit(bound), content)
		if err != nil {
			return nil, false, err
		}
		items, truncated = readWithinComponentUseBound(items, bound)
		for _, item := range items {
			rows = append(rows, item)
		}
	}
	kind := componentKindForRefColumn(column)
	if relation {
		kind, column = "content_function_reference", "COMPONENT_X_FUNC.FUNCTION_OI"
		if rule {
			kind, column = "content_rule_reference", "COMPONENT_X_RULE.RULE_OI"
		}
	}
	uses, err := s.componentUsesFromRows(ctx, rows, nil, relation, kind, column, mode)
	if err != nil {
		return nil, false, err
	}
	return uses, truncated, nil
}

// componentUsesFromRows names the owners of component rows. refs names the object
// each row belongs to when one read named many objects; it is parallel to rows and
// is carried on the use as it is created, because resolving owners can drop an
// unapproved one and a shortened list cannot be matched back to its rows.
func (s Store) componentUsesFromRows(ctx context.Context, rows []sourceComponentUseRow, refs []int64, relation bool, kind, column, mode string) ([]ComponentUse, error) {
	var items []ComponentUse
	for index, row := range rows {
		item := ComponentUse{OwnerTN: row.Text("OWNER_TN"), LanguageOI: row.Text("LANGUAGE_OI"), ComponentType: row.Text("COMPTYPE")}
		if refs != nil {
			item.referenceOI = refs[index]
		}
		var err error
		if item.OwnerOI, err = row.Integer("OWNER_OI", true); err != nil {
			return nil, err
		}
		if item.OwnerVersion, err = row.Integer("OWNER_VERSION", true); err != nil {
			return nil, err
		}
		if item.Seq, err = row.Integer("SEQ_NUM", true); err != nil {
			return nil, err
		}
		present, err := row.Integer("CONTENT_PRESENT", false)
		if err != nil {
			return nil, err
		}
		if item.ContentBytes, err = row.Integer("CONTENT_BYTES", false); err != nil {
			return nil, err
		}
		item.HasContent = present == 1
		if relation {
			item.RelationOI, err = row.Integer("RELATION_OI", true)
			if err != nil {
				return nil, err
			}
			item.RelationSeq, err = row.Integer("RELATION_SEQ", true)
			if err != nil {
				return nil, err
			}
		}
		item.ComponentKind, item.RefColumn = kind, column
		item.OwnerKind = componentOwnerKind(item.OwnerTN)
		if strings.TrimSpace(item.LanguageOI) == "0" {
			item.LanguageName = "Default"
		}
		item.ComponentTypeLabel = componentTypeLabel(item.ComponentType)
		item.DXFElement = componentDXFElement(item.ComponentType)
		item.DXFReference = componentDXFReference(item.ComponentType)
		items = append(items, item)
	}
	return s.resolveComponentUses(ctx, items, mode)
}

// Keep physical-table discovery and its cache in the projection until the
// shared schema increment owns that policy. Only existing owners enter SQL.
func (s Store) componentUsageOwnerTables(ctx context.Context, mode string) (map[string]string, error) {
	tables := map[string]string{}
	if mode == "approved" {
		for tn, table := range componentOwnerTables.byTN {
			exists, err := s.tableExists(ctx, table)
			if err != nil {
				return nil, err
			}
			if exists {
				tables[tn] = table
			}
		}
	}
	return tables, nil
}
