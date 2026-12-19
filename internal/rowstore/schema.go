package rowstore

import "context"

// TableSchema describes physical names without assigning domain semantics.
// Inspectors include tables and views, including names absent from the catalog.
type TableSchema struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"` // TABLE or VIEW; views do not own independently stored rows.
	Columns []string `json:"columns"`
}

// TableInspector supplies one catalog table's physical column names. It does
// not read row values.
type TableInspector interface {
	InspectTable(context.Context, string) (TableSchema, uint64, error)
}
