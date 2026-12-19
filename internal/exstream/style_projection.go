package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) styleDescriptionColumns(ctx context.Context, table, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("style reads require the shared read model")
	}
	header, _, err := s.readModel.StyleDescription(ctx, table, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("%s %q not found for mode %q", objectKindForTable(table), label, mode)
	}
	columns := map[string]string{}
	for field, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}
