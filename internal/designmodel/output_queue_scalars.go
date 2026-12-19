package designmodel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// OutputQueueScalars retains stored values, including opaque CONTENT, unknown
// codes, NULL, whitespace and column absence. Read labels are not stored defaults.
type OutputQueueScalars struct{ stored rowstore.Row }

func InterpretOutputQueue(row rowstore.Row) OutputQueueScalars {
	return OutputQueueScalars{stored: cloneRow(row)}
}
func (queue OutputQueueScalars) StoredFields() rowstore.Row          { return cloneRow(queue.stored) }
func (queue OutputQueueScalars) Present(column string) bool          { _, ok := queue.stored[column]; return ok }
func (queue OutputQueueScalars) Stored(column string) rowstore.Value { return queue.stored[column] }
func (queue OutputQueueScalars) Text(column string) string {
	return scalarReadText(queue.Stored(column))
}
func (queue OutputQueueScalars) Integer(column string) int64 {
	value, _ := strconv.ParseInt(strings.TrimSpace(queue.Text(column)), 10, 64)
	return value
}

// ValidateIdentity applies the same header domain to complete stored values and
// read projections. A projection may omit either identity column; a present
// malformed/NULL key must not become a fabricated zero.
func (queue OutputQueueScalars) ValidateIdentity() error {
	for _, field := range []string{"OI", "VERSION"} {
		if !queue.Present(field) {
			continue
		}
		value, err := strconv.ParseInt(strings.TrimSpace(queue.Text(field)), 10, 32)
		if queue.Stored(field).IsNull() || err != nil || value < 0 || (field == "VERSION" && value == 0) {
			return fmt.Errorf("OUTPUT_QUEUE row has invalid %s", field)
		}
	}
	return nil
}
