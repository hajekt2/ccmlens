package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) sourceMetadataRows(ctx context.Context, table string, projection rowstore.Projection) ([]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("source metadata requires the shared read model")
	}
	rows, _, err := s.readModel.SourceMetadataRows(ctx, table, projection)
	if err != nil {
		return nil, err
	}
	var result []map[string]string
	for _, facts := range rows {
		row := map[string]string{}
		for _, field := range projection.Fields {
			row[field] = facts.Text(field)
		}
		result = append(result, row)
	}
	return result, nil
}
