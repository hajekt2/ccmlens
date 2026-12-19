package sqlstore

import (
	"context"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.StyleReader = (*Store)(nil)

func (store *Store) ReadStyleUses(ctx context.Context, ownerOI, ownerVersion int64) ([]rowstore.PhysicalRow, uint64, error) {
	fields := []string{"SEQ_NUM", "STYLE_OI", "FONT_OI", "COLOR", "COLORTYPE", "ISTYLE", "ITRACKING", "STYLEBLOB", "BULLETFONT_OI", "BULLETCOLOR", "BULLETCOLORTYPE", "UNDERWGT", "UNDERPOS", "SUPERSCRIPT", "SUBSCRIPT"}
	selects := make([]string, len(fields))
	for i, field := range fields {
		selects[i] = "uses." + store.config.QuoteIdentifier(field)
	}
	q := store.config.QuoteIdentifier
	query := "select " + strings.Join(selects, ", ") + " from " + store.config.TableName("STYLE_USE") + " uses where uses." + q("OWNER_OI") + " = " + store.config.Parameter(1) + " and uses." + q("OWNER_VERSION") + " = " + store.config.Parameter(2) + " order by uses." + q("SEQ_NUM")
	rows, err := store.readFamilyPhysical(ctx, "STYLE_USE", query, fields, ownerOI, ownerVersion)
	return rows, 1, err
}
