package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadPaperLanguageUses(ctx context.Context, request rowstore.PaperLanguageUsesRequest) ([]rowstore.PhysicalRow, uint64, error) {
	allowed := request.Column == "LANGUAGE_OI" || request.Frames && (request.Column == "PAPERTYPE_OI" || request.Column == "TEMPLATE_OI" || request.Column == "MESSAGETYPE_OI" || request.Column == "NAMEDFLOW_OI")
	if !allowed {
		return nil, 0, fmt.Errorf("unsupported paper/language incoming column %s", request.Column)
	}
	filter, err := store.ownerApprovalFilter("", request.OwnerTables, request.Approved)
	if err != nil {
		return nil, 0, err
	}
	table := "COMPONENT"
	fields := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE", "CONTENT_PRESENT", "CONTENT_BYTES"}
	selects := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE"}
	present := store.dialect.Present("CONTENT")
	size, contentBytes := store.dialect.ContentBytes("CONTENT")
	selects = append(selects, present+" as CONTENT_PRESENT", size+" as CONTENT_BYTES")
	if request.Frames {
		table = "PAGEFRAME"
		fields = []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "TEMPLATE_OI", "MESSAGETYPE_OI", "NAMEDFLOW_OI", "PAPERTYPE_OI", "CANBEGRAPHIC", "CANBETEXT", "CANBETABLEFLOW", "CANBETOC", "REFNAME"}
		paper := "''"
		if request.HasPaperType {
			paper = store.config.QuoteIdentifier("PAPERTYPE_OI")
		}
		selects = []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "TEMPLATE_OI", "MESSAGETYPE_OI", "NAMEDFLOW_OI", paper, "CANBEGRAPHIC", "CANBETEXT", "CANBETABLEFLOW", "CANBETOC", "REFNAME"}
	}
	query := "select " + store.config.TopClause(request.Limit) + strings.Join(selects, ", ") + " from " + store.config.TableName(table) + " where " + store.config.QuoteIdentifier(request.Column) + " = " + store.config.Parameter(1) + filter + " order by OWNER_TN, OWNER_OI, OWNER_VERSION, SEQ_NUM, LANGUAGE_OI" + store.config.LimitSuffix(request.Limit)
	if request.RequiredScalars {
		texts := append([]string(nil), fields[2:4]...)
		texts = append(texts, fields[5:]...)
		rows, n, err := store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: texts, required: true, contentBytesPayload: contentBytes}, request.ReferenceOI)
		var result []rowstore.PhysicalRow
		for _, row := range rows {
			item := rowstore.PhysicalRow{}
			for field, value := range row {
				if !value.IsNull() {
					item[field] = value.ReadText()
				}
			}
			result = append(result, item)
		}
		return result, n, err
	}
	rows, err := store.readFamilyPhysical(ctx, table, query, fields, request.ReferenceOI)
	return rows, 1, err
}
