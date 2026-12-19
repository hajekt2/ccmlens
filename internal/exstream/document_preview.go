package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

// General DOCUMENT metadata is preview-only. Facts are read through the
// family loader and keep the JSON scalar shape, not a stored default.
func (s Store) documentPreviewFields(ctx context.Context, fields []string, oi, version int64) (map[string]any, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("document reads require the shared read model")
	}
	docs, _, err := s.readModel.DocumentPreviewFields(ctx, fields, oi, version)
	if err != nil {
		return nil, ProjectionDatabaseError(err)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("document oi %d was not found", oi)
	}
	if len(docs) > 1 {
		return nil, fmt.Errorf("document oi %d has multiple matching versions; specify version", oi)
	}
	table, _ := catalog.Current().Table("DOCUMENT")
	before := make(map[string]any, len(fields))
	for _, field := range fields {
		value := docs[0].Stored(field)
		if value.IsNull() {
			before[field] = nil
			continue
		}
		column, _ := table.Column(field)
		switch column.Type.Kind {
		case catalog.TypeInt32, catalog.TypeInt16, catalog.TypeByte:
			// Previews expose numbers for integer columns. Keep malformed
			// transport text visible to the caller checks.
			if number, err := int64FromValue(docs[0].Text(field)); err == nil {
				before[field] = number
			} else {
				before[field] = docs[0].Text(field)
			}
		default:
			before[field] = docs[0].Text(field)
		}
	}
	return before, nil
}
