package sqlstore

import (
	"context"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"strings"
)

var _ rowstore.BarcodeReader = (*Store)(nil)

func (store *Store) ReadBarcodeSections(ctx context.Context, ownerOI, ownerVersion int64) ([]rowstore.PhysicalRow, uint64, error) {
	q := store.config.QuoteIdentifier
	fields := []string{"SEQ_NUM", "REF_OI", "DIGITS", "PARTTYPE", "USEMAP", "ALLOWZERO", "TEXT_VALUE"}
	selected := make([]string, len(fields))
	for i, field := range fields {
		selected[i] = "barcodesection." + q(field)
	}
	query := "select " + strings.Join(selected, ", ") + " from " + store.config.TableName("E_BARCODE_SECTION") + " barcodesection where barcodesection." + q("OWNER_OI") + " = " + store.config.Parameter(1) + " and barcodesection." + q("OWNER_VERSION") + " = " + store.config.Parameter(2) + " order by barcodesection." + q("SEQ_NUM")
	rows, err := store.readFamilyPhysical(ctx, "E_BARCODE_SECTION", query, fields, ownerOI, ownerVersion)
	return rows, 1, err
}
