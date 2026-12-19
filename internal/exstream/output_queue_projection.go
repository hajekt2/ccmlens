package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) outputQueueDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("OUTPUT_QUEUE descriptions require the shared read model")
	}
	row, _, err := s.readModel.OutputQueueDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if row == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("output_queue %q not found for mode %q", label, mode)
	}
	columns := map[string]string{}
	for field, value := range row {
		text, err := repositoryRowValue("OUTPUT_QUEUE", field, value)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) != "" {
			columns[field] = text
		}
	}
	return columns, nil
}
func (s Store) outputQueueRows(ctx context.Context, projection rowstore.Projection) ([]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("OUTPUT_QUEUE fields require the shared read model")
	}
	projection.TextFields = projection.Fields
	queues, _, err := s.readModel.OutputQueueRows(ctx, projection)
	if err != nil {
		return nil, err
	}
	var result []map[string]string
	for _, queue := range queues {
		row := map[string]string{}
		for _, field := range projection.Fields {
			row[field] = queue.Text(field)
		}
		result = append(result, row)
	}
	return result, nil
}
func (s Store) contentTreeOutputQueueColumnRefs(ctx context.Context, owners []objectVersion, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	projection := rowstore.Projection{}
	for _, ref := range refs {
		projection.Fields = append(projection.Fields, ref.Column)
	}
	for _, owner := range owners {
		oi, version := functionValues([]int64{owner.OI}), functionValues([]int64{owner.Version})
		if len(oi) > 0 && len(version) > 0 {
			projection.Any = append(projection.Any, rowstore.Predicate{{Column: "OI", Values: oi}, {Column: "VERSION", Values: version}})
		}
	}
	if len(projection.Any) == 0 {
		return nil, nil
	}
	rows, err := s.outputQueueRows(ctx, projection)
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, row := range rows {
		for _, field := range refs {
			if oi := parseInt(row[field.Column]); oi != 0 {
				ref, err := s.lookupObjectRef(ctx, field.Kind, field.TargetTable, field.Role, oi)
				if err != nil {
					return nil, err
				}
				result = append(result, ref)
			}
		}
	}
	return result, nil
}

// General queue metadata stays preview-only. The projection is not a stored
// image; existing folder/lifecycle readers retain complete guarded images.
func (s Store) outputQueuePreviewFields(ctx context.Context, fields []string, oi, version int64) (map[string]any, error) {
	projection := rowstore.Projection{Fields: fields, TextFields: fields, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues([]int64{oi})}}}
	if len(projection.Predicate[0].Values) == 0 {
		return nil, fmt.Errorf("output_queue oi %d was not found", oi)
	}
	if version != 0 {
		values := functionValues([]int64{version})
		if len(values) == 0 {
			return nil, fmt.Errorf("output_queue version %d is outside the identity domain", version)
		}
		projection.Predicate = append(projection.Predicate, rowstore.Term{Column: "VERSION", Values: values})
	} else {
		projection.Order = []rowstore.OrderTerm{{Column: "VERSION", Descending: true}}
		projection.Limit = 1
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("OUTPUT_QUEUE previews require the shared read model")
	}
	queues, _, err := s.readModel.OutputQueueRows(ctx, projection)
	if err != nil {
		return nil, ProjectionDatabaseError(err)
	}
	if len(queues) == 0 {
		return nil, fmt.Errorf("output_queue oi %d was not found", oi)
	}
	if len(queues) > 1 {
		return nil, fmt.Errorf("output_queue oi %d has multiple matching versions; specify version", oi)
	}
	table, _ := catalog.Current().Table("OUTPUT_QUEUE")
	before := map[string]any{}
	for _, field := range fields {
		value := queues[0].Stored(field)
		if value.IsNull() {
			before[field] = nil
			continue
		}
		column, _ := table.Column(field)
		switch column.Type.Kind {
		case catalog.TypeInt32, catalog.TypeInt16, catalog.TypeByte:
			if number, err := int64FromValue(queues[0].Text(field)); err == nil {
				before[field] = number
			} else {
				before[field] = queues[0].Text(field)
			}
		default:
			before[field] = queues[0].Text(field)
		}
	}
	return before, nil
}
