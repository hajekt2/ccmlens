package designmodel

import (
	"context"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// PaperLanguageHeader retains stored facts without applying language or paper
// defaults. Physical fields include NULL, empty text, unknown codes and bytes;
// this shape is not a complete stored row.
type PaperLanguageHeader struct{ fields rowstore.PhysicalRow }

func (header PaperLanguageHeader) ReadFields() rowstore.PhysicalRow {
	result := make(rowstore.PhysicalRow, len(header.fields))
	for field, value := range header.fields {
		if body, ok := value.([]byte); ok {
			value = append([]byte{}, body...)
		}
		result[field] = value
	}
	return result
}

func (model *Model) PaperTypeDescription(ctx context.Context, name string, mode VersionMode) (*PaperLanguageHeader, LoadStats, error) {
	return model.paperLanguageDescription(ctx, "E_PAPERTYPE", name, mode)
}
func (model *Model) LanguageDescription(ctx context.Context, name string, mode VersionMode) (*PaperLanguageHeader, LoadStats, error) {
	return model.paperLanguageDescription(ctx, "E_LANGUAGE", name, mode)
}

// LanguageDescriptionByOI selects an exact stored identity, including OI zero.
// The name-or-OI route deliberately keeps "0" as a literal name.
func (model *Model) LanguageDescriptionByOI(ctx context.Context, oi int64, mode VersionMode) (*PaperLanguageHeader, LoadStats, error) {
	return model.readPaperLanguageDescription(ctx, "E_LANGUAGE", "OI", oi, mode)
}

func (model *Model) paperLanguageDescription(ctx context.Context, table, name string, mode VersionMode) (*PaperLanguageHeader, LoadStats, error) {
	field, value := "NAME", any(name)
	// Numeric zero remains a name lookup. A wide numeric identity is still
	// looked up and reads as absent.
	if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi != 0 {
		field, value = "OI", oi
	}
	return model.readPaperLanguageDescription(ctx, table, field, value, mode)
}

func (model *Model) readPaperLanguageDescription(ctx context.Context, table, field string, value any, mode VersionMode) (*PaperLanguageHeader, LoadStats, error) {
	row, n, err := model.store.ReadPaperLanguageDescription(ctx, table, field, value, mode == ModeApproved)
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	result := &PaperLanguageHeader{fields: row}
	result.fields = result.ReadFields()
	return result, stats, nil
}

// LocaleName is latest-only for REGIONAL_SETTINGS and E_LANGUAGE and transports
// NAME alone. Strict descriptions and owner-approved references keep their policies.
func (model *Model) LocaleName(ctx context.Context, table string, oi int64) (rowstore.PhysicalRow, LoadStats, error) {
	row, n, err := model.store.ReadLocaleName(ctx, table, oi)
	stats := LoadStats{Batches: 1, Statements: n}
	if row != nil {
		stats.RowsRead, stats.RowsReturned = 1, 1
	}
	return row, stats, err
}
