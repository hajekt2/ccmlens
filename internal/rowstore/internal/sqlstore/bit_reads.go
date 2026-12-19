package sqlstore

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// bitReadValue gives a physical read view the value a native driver returns for
// a catalog bit column. SQLite conversions store a bit as INTEGER, so an
// untyped read would publish 1/0 where SQL Server and Access publish
// true/false. Only columns the catalog declares as bool are converted; an
// ordinary integer column that happens to hold 0 or 1 keeps its spelling, and
// NULL stays absent. A value outside the bit domain is left exactly as the
// driver returned it, because the typed decoders own that rejection.
func (store *Store) bitReadValue(table, name string, raw any) any {
	if raw == nil || !store.bitColumn(table, name) {
		return raw
	}
	switch state, ok := rowstore.BitState(raw); {
	case !ok:
		return raw
	case state == rowstore.BoolTrue:
		return true
	case state == rowstore.BoolFalse:
		return false
	default:
		return raw
	}
}

// bitColumn reports whether the catalog declares table.column as a bit. The
// catalog is the only source for that decision: no read names its bit columns,
// because a name list and the catalog disagree as soon as one of them is wrong
// (LIBRARYRULE.ADVANCED is an Integer column, not a bit). ColumnType reads the
// shared descriptor, because this runs per column of every physical row.
func (store *Store) bitColumn(table, name string) bool {
	if store.catalog == nil {
		return false
	}
	column, ok := store.catalog.ColumnType(table, strings.ToUpper(name))
	return ok && column.Kind == catalog.TypeBool
}

// bitReadTextRow applies the published bit spelling to every catalog bit column
// of one text-transported row. The text is replaced as well as its read text, so
// a caller that reads the value's Text cannot reach the driver's code. A column
// that is not in the catalog, such as a joined alias, and a NULL cell are left
// exactly as the driver handed them over.
func (store *Store) bitReadTextRow(table string, row rowstore.Row) rowstore.Row {
	if store.catalog == nil {
		return row
	}
	for name, value := range row {
		text, ok := value.Text()
		if !ok || !store.bitColumn(table, name) {
			continue
		}
		published := bitPublishedText(value, text)
		row[name] = rowstore.TextValue(published)
	}
	return row
}

// bitReadRow applies bitReadValue to every column of one physical row.
func (store *Store) bitReadRow(table string, row rowstore.PhysicalRow) rowstore.PhysicalRow {
	if store.catalog == nil {
		return row
	}
	for name, raw := range row {
		row[name] = store.bitReadValue(table, name, raw)
	}
	return row
}
