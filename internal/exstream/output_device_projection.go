package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) outputDeviceDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("output device reads require the shared read model")
	}
	header, _, err := s.readModel.OutputDeviceDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("output_device %q not found for mode %q", label, mode)
	}
	columns := map[string]string{}
	for field, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}
