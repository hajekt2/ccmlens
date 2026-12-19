package rowstore

import (
	"fmt"
	"unicode/utf8"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

// ValidateCatalogRowValue validates transport representation only. It imposes
// no column requiredness, key policy, text trimming or enum allowlist.
func ValidateCatalogRowValue(value Value) error {
	if err := value.validateRepresentation(); err != nil {
		return err
	}
	if value.IsNull() {
		return nil
	}
	switch value.Kind() {
	case catalog.TypeText, catalog.TypeMemo:
		text, _ := value.value.(string)
		if !utf8.ValidString(text) {
			return fmt.Errorf("invalid UTF-8 transport")
		}
	case catalog.TypeDateTime:
		if text, ok := value.OriginalDateTimeStorageText(); ok && !utf8.ValidString(text) {
			return fmt.Errorf("invalid calendar storage text transport")
		}
	}
	return nil
}

// CatalogRowPageOverhead conservatively reserves JSON envelope, descriptors,
// selector, key names and continuation structure for the logical row format.
// This is not a measurement of the driver's wire format.
func CatalogRowPageOverhead(table catalog.Table) int64 {
	size := int64(4096 + 12*len(table.Name))
	for _, column := range table.Columns {
		size += int64(512 + 12*(len(column.Name)+len(column.Type.Kind)))
	}
	return size
}

// CatalogRowEncodedCellBytes bounds the design's JSON cell representation:
// six bytes per UTF-8 byte covers JSON escaping, padded base64 uses four bytes
// per three raw bytes, and 512 bytes reserves names, kinds, states, scalar
// fields and punctuation. Doubling the value allowance also covers a complete
// last-row continuation key without a second unbounded counter.
func CatalogRowEncodedCellBytes(name string, value Value) int64 {
	size := int64(512 + 12*(len(name)+len(value.Kind())))
	if value.IsNull() {
		return size
	}
	switch value.Kind() {
	case catalog.TypeText, catalog.TypeMemo:
		text, _ := value.value.(string)
		size += 12 * int64(len(text))
	case catalog.TypeBlob:
		data, _ := value.value.([]byte)
		size += 8 * ((int64(len(data)) + 2) / 3)
	case catalog.TypeDateTime:
		if text, ok := value.OriginalDateTimeStorageText(); ok {
			size += 12 * int64(len(text))
		}
	}
	return size
}
