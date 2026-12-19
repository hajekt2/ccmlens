package designmodel

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// UserEncodingDelta exposes stored mapping text, not decoded character bytes.
// Precision codes are not interpreted. Sparse sequence values are kept.
type UserEncodingDelta struct {
	ScalarReadRow
	OwnerOI, OwnerVersion, Sequence int32
	CodepageValue, UnicodeValue     string
	MappingPrecision                int32
}

func userEncodingDeltas(rows []rowstore.Row, oi, version int32) ([]UserEncodingDelta, error) {
	result := make([]UserEncodingDelta, 0, len(rows))
	for _, row := range rows {
		delta := UserEncodingDelta{ScalarReadRow: ScalarReadRow{fields: cloneRow(row)}}
		for _, field := range []struct {
			column string
			target *int32
		}{
			{"OWNER_OI", &delta.OwnerOI}, {"OWNER_VERSION", &delta.OwnerVersion},
			{"SEQ_NUM", &delta.Sequence}, {"MAPPING_PRECISION", &delta.MappingPrecision},
		} {
			value, ok := row[field.column].Int32()
			if !ok {
				return nil, fmt.Errorf("USER_ENCODE_DELTA has missing or malformed integer %s", field.column)
			}
			*field.target = value
		}
		for _, field := range []struct {
			column string
			target *string
		}{{"CODEPAGE_VALUE", &delta.CodepageValue}, {"UNICODE_VALUE", &delta.UnicodeValue}} {
			value, ok := row[field.column].Text()
			if !ok {
				return nil, fmt.Errorf("USER_ENCODE_DELTA has missing or malformed text %s", field.column)
			}
			*field.target = value
		}
		if delta.OwnerOI != oi || delta.OwnerVersion != version {
			return nil, fmt.Errorf("USER_ENCODE_DELTA owner differs from selected USER_ENCODING (%d, %d)", oi, version)
		}
		if len(result) > 0 && delta.Sequence <= result[len(result)-1].Sequence {
			return nil, fmt.Errorf("USER_ENCODE_DELTA rows are not in unique SEQ_NUM order")
		}
		result = append(result, delta)
	}
	return result, nil
}
