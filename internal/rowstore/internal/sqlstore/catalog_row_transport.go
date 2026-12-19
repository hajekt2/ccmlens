package sqlstore

import (
	"database/sql"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// catalogRowScalarProjection describes an expression without a SQL-side byte
// guard. Catalog kind alone cannot prove its physical transport is fixed-size.
type catalogRowScalarProjection struct {
	column        catalog.Column
	position      int
	physicalTypes []string // optional adapter-specific source family
}

// catalogRowScalarTransport checks the actual fetching cursor, before Next can
// materialize a row. Rechecking each key/value cursor also covers physical type
// drift after schema inspection or between independent batches. Unknown metadata
// fails closed. Bounded expressions need no scalar fast-path proof.
func catalogRowScalarTransport(table string, rows *sql.Rows, scalars []catalogRowScalarProjection) error {
	if len(scalars) == 0 {
		return nil
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return catalogRowProviderError(table, err)
	}
	for _, scalar := range scalars {
		matches := false
		if scalar.position < len(types) {
			physical := types[scalar.position].DatabaseTypeName()
			matches = catalogRowPhysicalScalarKindMatches(scalar.column.Type.Kind, physical)
			if len(scalar.physicalTypes) > 0 {
				matches = false
				for _, allowed := range scalar.physicalTypes {
					matches = matches || strings.EqualFold(strings.TrimSpace(physical), allowed)
				}
			}
		}
		if !matches {
			// Never include provider metadata text; it is not a trusted diagnostic.
			return storeErr(rowstore.ErrorUnsupported, "schema", table, "%s has incompatible or unknown physical scalar transport", scalar.column.Name)
		}
	}
	return nil
}

// Only intrinsically fixed-size, compatible physical types qualify. In
// particular, a length reported for an unknown/text/binary type is not proof of
// scalar transport. Drivers lacking type metadata must refuse this fast path.
func catalogRowPhysicalScalarKindMatches(kind catalog.TypeKind, physical string) bool {
	physical = strings.ToUpper(strings.TrimSpace(physical))
	switch kind {
	case catalog.TypeBool:
		return physical == "BIT" || physical == "BOOLEAN" || physical == "YESNO"
	case catalog.TypeByte:
		return physical == "TINYINT" || physical == "BYTE"
	case catalog.TypeInt16:
		return physical == "SMALLINT" || physical == "SHORT"
	case catalog.TypeInt32:
		return physical == "INT" || physical == "INTEGER" || physical == "LONG"
	case catalog.TypeReal:
		return physical == "REAL" || physical == "FLOAT" || physical == "SINGLE" || physical == "DOUBLE"
	case catalog.TypeDateTime:
		// Access may use fixed-size DATETIME/TIMESTAMP transport. SQL Server's
		// converted result uses DATETIME2; its unconverted source companions
		// additionally require the adapter's explicit physicalTypes family.
		return physical == "DATETIME" || physical == "TIMESTAMP" || physical == "DATETIME2"
	default:
		return false
	}
}
