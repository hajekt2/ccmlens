package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) paperLanguageDescriptionColumns(ctx context.Context, table, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("paper/language descriptions require the shared read model")
	}
	var header *designmodel.PaperLanguageHeader
	var err error
	if table == "E_PAPERTYPE" {
		header, _, err = s.readModel.PaperTypeDescription(ctx, name, designmodel.VersionMode(mode))
	} else {
		header, _, err = s.readModel.LanguageDescription(ctx, name, designmodel.VersionMode(mode))
	}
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
	return paperLanguageColumns(header), nil
}

// LanguageDescriptionByOI keeps exact OI selection separate from numeric name
// parsing, so stored OI zero and the literal name "0" remain distinct.
func (s Store) LanguageDescriptionByOI(ctx context.Context, oi int64, mode string) (ObjectDescription, error) {
	if s.readModel == nil {
		return ObjectDescription{}, fmt.Errorf("paper/language descriptions require the shared read model")
	}
	header, _, err := s.readModel.LanguageDescriptionByOI(ctx, oi, designmodel.VersionMode(mode))
	if err != nil {
		return ObjectDescription{}, err
	}
	if header == nil {
		return ObjectDescription{}, notFoundf("language %q not found for mode %q", fmt.Sprintf("OI %d", oi), mode)
	}
	return s.WithMode(mode).supportObjectDescriptionFromRow(ctx, paperLanguageColumns(header), mode, languageDescriptionOptions())
}

func paperLanguageColumns(header *designmodel.PaperLanguageHeader) map[string]string {
	columns := map[string]string{}
	for field, value := range header.ReadFields() {
		text := valueString(value)
		if strings.TrimSpace(text) != "" {
			columns[field] = text
		}
	}
	return columns
}
