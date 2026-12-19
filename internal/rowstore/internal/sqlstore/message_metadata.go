package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.MessageReader = (*Store)(nil)

func (store *Store) ReadMetadataValues(ctx context.Context, spec rowstore.MetadataValuesRead) ([]rowstore.Row, uint64, error) {
	// The two value slots are optional per repository, so an absent one is a
	// constant and a present one is the bare column. Neither carries an alias:
	// Access rejects a SELECT-list item that aliases a column the same item
	// reads, and the scan below binds every slot by position, so the alias was
	// never what named the result. This matches the Variable usage reads in
	// variable_usage.go, which already select bare columns or '' positionally.
	valueText, valueVariable := "''", "0"
	for _, field := range spec.Fields {
		switch field {
		case "VALUE_TEXT":
			valueText = "rel.VALUE_TEXT"
		case "VALUE_VARIABLE_OI":
			valueVariable = "rel.VALUE_VARIABLE_OI"
		default:
			return nil, 0, fmt.Errorf("unsupported metadata value field %s", field)
		}
	}
	filter, err := store.ownerApprovalFilter("rel.", spec.OwnerTables, spec.Approved)
	if err != nil {
		return nil, 0, err
	}
	query := fmt.Sprintf(`select %s rel.OWNER_TN, rel.OWNER_OI, rel.OWNER_VERSION, rel.SEQ_NUM, %s, %s
 from %s as rel where rel.REF_OI = %s%s
 order by rel.OWNER_TN, rel.OWNER_OI, rel.OWNER_VERSION, rel.SEQ_NUM%s`, store.config.TopClause(spec.Limit), valueText, valueVariable, store.config.TableName("OBJECT_X_METADATA"), store.config.Parameter(1), filter, store.config.LimitSuffix(spec.Limit))
	fields := []string{"OWNER_TN", "OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "VALUE_TEXT", "VALUE_VARIABLE_OI"}
	return store.scanLegacyScalarRows(ctx, query, legacyScalarScan{fields: fields, text: fields}, spec.MetadataOI)
}
