package exstream

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"strings"
)

func (s Store) bannerPageDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("banner page reads require the shared read model")
	}
	header, _, err := s.readModel.BannerPageDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("banner_page %q not found for mode %q", label, mode)
	}
	columns := map[string]string{}
	for field, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}
