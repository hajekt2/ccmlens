package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) fontFaceDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("font face reads require the shared read model")
	}
	header, _, err := s.readModel.FontFaceDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if header == nil {
		label := name
		if parseInt(name) != 0 {
			label = "OI " + name
		}
		return nil, notFoundf("font_face %q not found for mode %q", label, mode)
	}
	columns := map[string]string{}
	for field, raw := range header.ReadFields() {
		if value := valueString(raw); strings.TrimSpace(value) != "" {
			columns[field] = value
		}
	}
	return columns, nil
}

func (s Store) fontFaceSizes(ctx context.Context, ownerOI int64) ([]FontFaceSize, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("font face sizes require the shared read model")
	}
	facts, _, err := s.readModel.FontFaceSizes(ctx, ownerOI)
	if err != nil {
		return nil, err
	}
	result := make([]FontFaceSize, 0, len(facts))
	for _, fact := range facts {
		row := fact.ReadFields()
		result = append(result, FontFaceSize{
			Seq:          parseInt(valueString(row["SEQ_NUM"])),
			RestrictType: valueString(row["RESTRICT_TYPE"]),
			SizeStart:    valueString(row["SIZE_START"]),
			SizeEnd:      valueString(row["SIZE_END"]),
			IncrementBy:  valueString(row["INCREMENT_BY"]),
		})
	}
	return result, nil
}
