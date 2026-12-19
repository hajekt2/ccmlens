package sqlstore

import (
	"context"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.FontFaceReader = (*Store)(nil)

func (store *Store) ReadFontFaceSizes(ctx context.Context, ownerOI int64) ([]rowstore.PhysicalRow, uint64, error) {
	fields := []string{"SEQ_NUM", "RESTRICT_TYPE", "SIZE_START", "SIZE_END", "INCREMENT_BY"}
	selects := make([]string, len(fields))
	for i, field := range fields {
		selects[i] = "sizes." + store.config.QuoteIdentifier(field)
	}
	query := "select " + strings.Join(selects, ", ") + " from " + store.config.TableName("FONTFACE_SIZE") + " sizes where sizes." + store.config.QuoteIdentifier("OWNER_OI") + " = " + store.config.Parameter(1) + " order by sizes." + store.config.QuoteIdentifier("SEQ_NUM")
	rows, err := store.readFamilyPhysical(ctx, "FONTFACE_SIZE", query, fields, ownerOI)
	return rows, 1, err
}
