package exstream

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) paperLanguageUses(ctx context.Context, column string, oi int64, frames, paper bool, mode string, limit int) ([]rowstore.PhysicalRow, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("paper/language uses require the shared read model")
	}
	owners, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, err
	}
	rows, _, err := s.readModel.PaperLanguageUses(ctx, rowstore.PaperLanguageUsesRequest{Column: column, ReferenceOI: oi, Frames: frames, HasPaperType: paper, Approved: mode == "approved", OwnerTables: owners, RequiredScalars: frames && column != "LANGUAGE_OI" && column != "PAPERTYPE_OI", Limit: limit})
	return rows, err
}

func paperLanguageInteger(row rowstore.PhysicalRow, field string, required bool) (int64, error) {
	var value sql.NullInt64
	if err := value.Scan(row[field]); err != nil {
		return 0, err
	}
	if required && !value.Valid {
		return 0, fmt.Errorf("paper/language use %s must not be NULL", field)
	}
	return value.Int64, nil
}
func paperLanguageText(row rowstore.PhysicalRow, field string) (string, error) {
	var value sql.NullString
	if err := value.Scan(row[field]); err != nil {
		return "", err
	}
	return value.String, nil
}

func (s Store) languageComponentUses(ctx context.Context, oi int64, mode string, bound int) ([]ComponentUse, bool, error) {
	rows, err := s.paperLanguageUses(ctx, "LANGUAGE_OI", oi, false, false, mode, componentUseReadLimit(bound))
	if err != nil {
		return nil, false, err
	}
	rows, truncated := readWithinComponentUseBound(rows, bound)
	var items []ComponentUse
	for _, row := range rows {
		var item ComponentUse
		integers := map[string]*int64{"OWNER_OI": &item.OwnerOI, "OWNER_VERSION": &item.OwnerVersion, "SEQ_NUM": &item.Seq, "CONTENT_BYTES": &item.ContentBytes}
		for field, target := range integers {
			*target, err = paperLanguageInteger(row, field, field != "CONTENT_BYTES")
			if err != nil {
				return nil, false, err
			}
		}
		for field, target := range map[string]*string{"OWNER_TN": &item.OwnerTN, "LANGUAGE_OI": &item.LanguageOI, "COMPTYPE": &item.ComponentType} {
			*target, err = paperLanguageText(row, field)
			if err != nil {
				return nil, false, err
			}
		}
		present, err := paperLanguageInteger(row, "CONTENT_PRESENT", false)
		if err != nil {
			return nil, false, err
		}
		item.HasContent = present == 1
		item.OwnerKind = componentOwnerKind(item.OwnerTN)
		if strings.TrimSpace(item.LanguageOI) == "0" {
			item.LanguageName = "Default"
		}
		item.ComponentTypeLabel = componentTypeLabel(item.ComponentType)
		item.DXFElement, item.DXFReference = componentDXFElement(item.ComponentType), componentDXFReference(item.ComponentType)
		item.ComponentKind, item.RefColumn = componentKindForRefColumn("LANGUAGE_OI"), "LANGUAGE_OI"
		items = append(items, item)
	}
	uses, err := s.resolveComponentUses(ctx, items, mode)
	if err != nil {
		return nil, false, err
	}
	return uses, truncated, nil
}

func (s Store) paperLanguageFrameUses(ctx context.Context, column, role string, oi int64, paper bool, mode string, bound int) ([]LayoutFrameUse, bool, error) {
	rows, err := s.paperLanguageUses(ctx, column, oi, true, paper, mode, componentUseReadLimit(bound))
	if err != nil {
		return nil, false, err
	}
	rows, truncated := readWithinComponentUseBound(rows, bound)
	var items []LayoutFrameUse
	for _, row := range rows {
		var item LayoutFrameUse
		for field, target := range map[string]*int64{"OWNER_OI": &item.OwnerOI, "OWNER_VERSION": &item.OwnerVersion, "SEQ_NUM": &item.Seq} {
			*target, err = paperLanguageInteger(row, field, true)
			if err != nil {
				return nil, false, err
			}
		}
		for field, target := range map[string]*string{"OWNER_TN": &item.OwnerTN, "LANGUAGE_OI": &item.LanguageOI, "TEMPLATE_OI": &item.TemplateOI, "MESSAGETYPE_OI": &item.MessageTypeOI, "NAMEDFLOW_OI": &item.NamedFlowOI, "PAPERTYPE_OI": &item.PaperTypeOI, "REFNAME": &item.RefName} {
			*target, err = paperLanguageText(row, field)
			if err != nil {
				return nil, false, err
			}
		}
		item.OwnerKind = componentOwnerKind(item.OwnerTN)
		item.DXFElement, item.DXFReference, item.RefColumn, item.Role = "page-frame", "page-frame", column, role
		item.CanBeGraphic, item.CanBeText = truthyDBValue(row["CANBEGRAPHIC"]), truthyDBValue(row["CANBETEXT"])
		item.CanBeTableFlow, item.CanBeTOC = truthyDBValue(row["CANBETABLEFLOW"]), truthyDBValue(row["CANBETOC"])
		items = append(items, item)
	}
	uses, err := s.resolveLayoutFrameUses(ctx, items, mode)
	if err != nil {
		return nil, false, err
	}
	return uses, truncated, nil
}
