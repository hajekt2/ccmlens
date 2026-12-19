package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) libraryComponentDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("library component reads require the shared read model")
	}
	selectedMode := designmodel.ModeLatest
	if mode == string(designmodel.ModeApproved) {
		selectedMode = designmodel.ModeApproved
	}
	// Keep internal read statistics out of the public description shape.
	header, _, err := s.readModel.LibraryComponentDescription(ctx, name, selectedMode)
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("library_component %q not found for mode %q", label, mode)
	}
	columns := make(map[string]string)
	for field, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}
