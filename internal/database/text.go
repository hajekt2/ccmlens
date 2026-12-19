package database

import (
	"fmt"
	"time"
)

// LegacyColumnText adapts scanned values to a read view's scalar text. The
// caller supplies its calendar spelling; this helper does not select a backend
// or convert a wall clock to UTC. NULL and empty values share the empty-text
// view, and byte values retain their exact string bytes. This lossy formatter
// is not a logical type decoder.
func LegacyColumnText(value any, timeLayout string) string {
	switch v := value.(type) {
	case nil:
		return ""
	case []byte:
		return string(v)
	case time.Time:
		return v.Format(timeLayout)
	default:
		return fmt.Sprint(v)
	}
}
