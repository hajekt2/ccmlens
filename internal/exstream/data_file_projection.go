package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) dataFileDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("EX_DATAFILE reads require the shared read model")
	}
	selectedMode := designmodel.ModeLatest
	if mode == string(designmodel.ModeApproved) {
		selectedMode = designmodel.ModeApproved
	}
	// Keep internal read statistics out of the public description shape.
	header, _, err := s.readModel.DataFileDescription(ctx, name, selectedMode)
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("data_file %q not found for mode %q", label, mode)
	}
	columns := make(map[string]string)
	for field, raw := range header.ReadFields() {
		value, err := repositoryRowValue("EX_DATAFILE", field, raw)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}
