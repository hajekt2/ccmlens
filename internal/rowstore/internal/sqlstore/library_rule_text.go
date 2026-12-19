package sqlstore

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// A rule row spells its catalog bit conditions as a logical boolean. The catalog
// decides which columns those are: CONDBIT, DEFAULTINCLUDE and INLIBRARY are
// bits, while ADVANCED is an Integer column that keeps its own 0/1 code. Access
// transports may return bool while SQLite returns integers; NULL is absent and
// arbitrary values are rejected rather than converted to a read default. The
// published spelling comes from rowstore.BoolText, the one place a catalog bit
// decides its text.
func ruleReadText(column catalog.Column, raw any) (string, error) {
	if column.Type.Kind != catalog.TypeBool {
		return projectedReadText(raw), nil
	}
	if raw == nil {
		return "", nil
	}
	if bytes, ok := raw.([]byte); ok && bytes == nil {
		return "", nil
	}
	// One domain covers every backend: Access states true as -1, SQL Server as 1,
	// a SQLite conversion as 1, and ODBC may hand over the boolean itself.
	if state, ok := rowstore.BitState(raw); ok {
		return rowstore.BoolText(state), nil
	}
	return "", fmt.Errorf("%s has invalid boolean value %v", column.Name, raw)
}
