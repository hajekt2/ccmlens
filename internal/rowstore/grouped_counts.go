package rowstore

import "context"

// ScalarCount retains one database group and its row count. Value uses the
// driver's nullable transport text, not a typed decode or an ordinal allowlist.
// NULL and empty text remain distinct groups.
type ScalarCount struct {
	Value Value
	Rows  int64
}

// GroupedCounter counts registered scalar fields on the server. It returns
// groups in count-descending, stored-value-ascending order and the number of
// pooled statements dispatched. No source rows or LOBs cross this boundary.
type GroupedCounter interface {
	CountGroups(context.Context, string, string) ([]ScalarCount, uint64, error)
}
