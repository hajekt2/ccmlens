package pub

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The package index is reached by a pointer in the file header, so objects never
// have to be discovered by scanning.
const (
	catalogAnchorOffset = 0x0C
	catalogMagic        = 0x009A2112
	catalogHeaderSize   = 12
	catalogRowFixedSize = 40
)

// Types whose rows carry extra payload. Font stores its face, size, and style in
// the row itself; the four content types carry a trailing fixed-width list.
const fontTypeCode = 13

// fontExtrasMinimumVersion is the lowest Design Manager version whose font row
// carries a face string and the size and style block after it.
//
// Below it the row ends after the seventy-two bytes of angle data, eleven bytes
// shorter. That difference is the whole of what stops an older catalog from
// being walked: a font row read at the newer length overruns into the row that
// follows and every row after it lands at the wrong offset, so an older
// package fails partway through the catalog. Versions between the two
// established boundaries are grouped with the older layout, and a package that
// disagrees fails its walk rather than being silently mis-read, because the
// walk has to land exactly on the last row.
const fontExtrasMinimumVersion = 806000

var listRowTypeCodes = map[uint32]bool{10: true, 21: true, 24: true, 206: true}

type catalogRow struct {
	offset int
	size   int
	// typeCode and localID are the object's class and its identity in the Design
	// repository the package was built from: localID is BIN_CONTENTS.OI, which is
	// what the report publishes as oi.
	typeCode    uint32
	localID     uint32
	versionX100 int
	lastEditOLE float64
	pointer     uint32
	// owner is the user the object belongs to, not a parent object.
	// The values are login names, not object names, so nothing here yields an
	// object-to-object owner edge; the only owner edge the container
	// declares by OI is the one a Contents record carries.
	owner string
	font  *fontRowExtras
}

type fontRowExtras struct {
	face   string
	tenths uint32
	bold   bool
	italic bool
}

type packageCatalog struct {
	anchor               int
	designManagerVersion uint32
	// wideStrings is the archive's string width. It is a property of the file,
	// and answering it means locating the header marker, which is a search
	// because the marker's offset varies by generation. Reading it once here keeps
	// that search off the per-variable and per-content-record paths.
	wideStrings bool
	rows        []catalogRow
	end         int
	// sortedPointers is every row's object pointer in file order, built on first
	// use so that a record can be bounded by the object that follows it.
	sortedPointers []int
}

func (r catalogRow) hasPointer() bool {
	return r.pointer != 0 && r.pointer != 0xFFFFFFFF
}

// encodedStringSpan reads the length prefix used by the archive's string reader.
// A prefix may toggle the archive's current width with the 0xfffe word. DBCS
// packages use this tagged form for their wide strings.
func encodedStringSpan(data []byte, offset int) (int, int, bool) {
	start, length, _, ok := encodedStringDetails(data, offset)
	return start, length, ok
}

func encodedStringDetails(data []byte, offset int) (int, int, bool, bool) {
	if offset < 0 || offset >= len(data) {
		return 0, 0, false, false
	}
	length := int(data[offset])
	wide := false
	offset++
	if length == 0xFF {
		if offset+2 > len(data) {
			return 0, 0, false, false
		}
		short := binary.LittleEndian.Uint16(data[offset:])
		offset += 2
		if short == 0xFFFE {
			wide = true
			if offset >= len(data) {
				return 0, 0, false, false
			}
			length = int(data[offset])
			offset++
			if length == 0xFF {
				if offset+2 > len(data) {
					return 0, 0, false, false
				}
				length = int(binary.LittleEndian.Uint16(data[offset:]))
				offset += 2
				if length == 0xFFFF {
					if offset+4 > len(data) {
						return 0, 0, false, false
					}
					length = int(binary.LittleEndian.Uint32(data[offset:]))
					offset += 4
				}
			}
		} else {
			length = int(short)
		}
		if !wide && length == 0xFFFF {
			if offset+4 > len(data) {
				return 0, 0, false, false
			}
			length = int(binary.LittleEndian.Uint32(data[offset:]))
			offset += 4
		}
	}
	if length < 0 {
		return 0, 0, false, false
	}
	byteLength := length
	if wide {
		if length > (len(data)-offset)/2 {
			return 0, 0, false, false
		}
		byteLength *= 2
	}
	if offset+byteLength > len(data) {
		return 0, 0, false, false
	}
	return offset, byteLength, wide, true
}

// readEncodedString reads a length-prefixed string and decodes either its
// single-byte or tagged UTF-16LE representation.
func readEncodedString(data []byte, offset int) (string, int, bool) {
	start, length, wide, ok := encodedStringDetails(data, offset)
	if !ok {
		return "", offset, false
	}
	if wide {
		return decodeWideText(data[start : start+length]), start + length, true
	}
	return decodeText(data[start : start+length]), start + length, true
}

func readCatalogRow(data []byte, offset int, dmVersion uint32) (catalogRow, bool) {
	start := offset
	if offset+catalogRowFixedSize > len(data) {
		return catalogRow{}, false
	}
	row := catalogRow{
		offset:      start,
		typeCode:    u32(data, offset),
		localID:     u32(data, offset+4),
		versionX100: int(u32(data, offset+8)),
		lastEditOLE: f64(data, offset+12),
		pointer:     u32(data, offset+32),
	}
	offset += catalogRowFixedSize

	if row.typeCode == fontTypeCode {
		offset += 72 // angle data, not decoded
		if dmVersion >= fontExtrasMinimumVersion {
			face, next, ok := readEncodedString(data, offset)
			if !ok || next+10 > len(data) {
				return catalogRow{}, false
			}
			offset = next
			row.font = &fontRowExtras{
				face:   face,
				tenths: u32(data, offset+4),
				bold:   data[offset+8] != 0,
				italic: data[offset+9] != 0,
			}
			offset += 10
		}
	}

	offset += 8
	if listRowTypeCodes[row.typeCode] {
		if offset+3 > len(data) {
			return catalogRow{}, false
		}
		count := int(binary.LittleEndian.Uint16(data[offset:]))
		offset += 3 + 12*count
	}

	owner, next, ok := readEncodedString(data, offset)
	if !ok {
		return catalogRow{}, false
	}
	row.owner = owner
	offset = next + 4
	if offset > len(data) {
		return catalogRow{}, false
	}
	row.size = offset - start
	return row, true
}

func readPackageCatalog(data []byte) (*packageCatalog, error) {
	if catalogAnchorOffset+4 > len(data) {
		return nil, fmt.Errorf("invalid package: file shorter than the header")
	}
	anchor := int(u32(data, catalogAnchorOffset))
	if anchor < 0 || anchor+catalogHeaderSize > len(data) {
		return nil, fmt.Errorf("invalid package: catalog anchor 0x%x outside file", anchor)
	}
	if magic := u32(data, anchor); magic != catalogMagic {
		return nil, fmt.Errorf("invalid package: catalog magic 0x%08x at 0x%x", magic, anchor)
	}
	declared := int(u32(data, anchor+8))
	if declared < 0 || declared > (len(data)-anchor)/catalogRowFixedSize+1 {
		return nil, fmt.Errorf("invalid package: catalog declares %d rows", declared)
	}
	catalog := &packageCatalog{
		anchor:               anchor,
		designManagerVersion: u32(data, anchor+4),
		wideStrings:          packageUsesWideStrings(data),
		rows:                 make([]catalogRow, 0, declared),
	}
	offset := anchor + catalogHeaderSize
	for i := 0; i < declared; i++ {
		row, ok := readCatalogRow(data, offset, catalog.designManagerVersion)
		if !ok {
			return nil, fmt.Errorf("invalid package: catalog row %d truncated at 0x%x", i, offset)
		}
		catalog.rows = append(catalog.rows, row)
		offset = row.offset + row.size
	}
	catalog.end = offset
	return catalog, nil
}

// Object records repeat their type code and local id after the version, so a name
// read at a catalog pointer validates the pointer at the same time. A few classes
// prefix the record with one extra word, so both alignments are tried.
var objectHeaderShifts = [...]int{0, 4}

const (
	ruleTypeCode = 30
	// The three types a Contents record can name as its owner.
	messageTypeCode      uint32 = 21
	pageTypeCode         uint32 = 24
	pageTemplateTypeCode uint32 = 175
	// The logical-content class whose records carry a page's composed wording
	// when its graphic wrapper carries none. See logicalcontent.go.
	logicalContentTypeCode uint32 = 71
	// objectHeaderSize covers the version, type code, and local id an object
	// record opens with; the name follows.
	objectHeaderSize = 12
)

// recordBounds returns the offset of the next object record in the file, which
// bounds the record a row points at.
//
// Every object's records lie between its own catalog pointer and the next one in
// file order, so a walk inside a record can be stopped at a boundary the catalog
// declares rather than at an arbitrary span. Without it a bounded search can
// reach into a neighbouring record and find its structure instead.
func (catalog *packageCatalog) recordBounds(row catalogRow) int {
	if catalog == nil {
		return 0
	}
	if catalog.sortedPointers == nil {
		pointers := make([]int, 0, len(catalog.rows))
		for _, other := range catalog.rows {
			if other.hasPointer() {
				pointers = append(pointers, int(other.pointer))
			}
		}
		sort.Ints(pointers)
		catalog.sortedPointers = pointers
	}
	start := int(row.pointer)
	index := sort.SearchInts(catalog.sortedPointers, start+1)
	if index < len(catalog.sortedPointers) {
		return catalog.sortedPointers[index]
	}
	return 0
}

// objectRecordBase resolves a catalog row's pointer to the start of the object
// record it names, using the type code and local id the record repeats as the
// cross-check.
func objectRecordBase(data []byte, row catalogRow) (int, bool) {
	pointer := int(row.pointer)
	if !row.hasPointer() || pointer < 0 || pointer+20 > len(data) {
		return 0, false
	}
	for _, shift := range objectHeaderShifts {
		base := pointer + shift
		if base+16 > len(data) {
			continue
		}
		if u32(data, base+4) == row.typeCode && u32(data, base+8) == row.localID {
			return base, true
		}
	}
	return 0, false
}

func objectNameAt(data []byte, row catalogRow) (string, bool) {
	pointer := int(row.pointer)
	if !row.hasPointer() || pointer < 0 || pointer+20 > len(data) {
		return "", false
	}
	if row.typeCode == fontTypeCode {
		if u32(data, pointer+4) != row.localID || u32(data, pointer+8) != 0 {
			return "", false
		}
		face, _, ok := readEncodedString(data, pointer+objectHeaderSize)
		return face, ok
	}
	base, ok := objectRecordBase(data, row)
	if !ok {
		return "", false
	}
	if row.typeCode == ruleTypeCode {
		return ruleNameAt(data, base)
	}
	name, _, ok := readEncodedString(data, base+objectHeaderSize)
	return name, ok
}

// Rules store extra fields before the name, one of which is a condition
// expression written only when the preceding flag is set.
func ruleNameAt(data []byte, base int) (string, bool) {
	offset := base + 20
	if offset+4 > len(data) {
		return "", false
	}
	hasExpression := u32(data, offset)
	offset += 4
	if hasExpression != 0 {
		offset += 4
		_, next, ok := readEncodedString(data, offset)
		if !ok {
			return "", false
		}
		offset = next
	}
	offset += 8
	name, _, ok := readEncodedString(data, offset)
	return name, ok
}

// fontDisplayName names a Font row the way the stored report does.
//
// A font row carries no name on either side, so the label is rendered from the
// face, the point size and the style flags, and the rule is
// payload.FontLabel's - the design CLI renders the same label from the same
// four fields of the repository's FONT row, and one copy of the format is what
// keeps a package and the repository it was built from calling one font object
// by one name. A row from a generation that carries no face block has no fields
// to render and is left unnamed.
func fontDisplayName(row catalogRow) string {
	if row.font == nil {
		return ""
	}
	return payload.FontLabel(row.font.face, int64(row.font.tenths), row.font.bold, row.font.italic)
}

func fontProperties(row catalogRow) *FontProperties {
	if row.font == nil {
		return nil
	}
	style := "normal"
	if row.font.italic {
		style = "italic"
	}
	weight := int64(400)
	if row.font.bold {
		weight = 700
	}
	return &FontProperties{
		Family: row.font.face, PointSizePT: payload.FontPointSizePT(int64(row.font.tenths)),
		Style: style, Weight: weight,
	}
}
