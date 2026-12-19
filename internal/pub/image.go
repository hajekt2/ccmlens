package pub

import (
	"fmt"
	"sort"
)

// Image objects are catalog type 75. They follow the other sections in the
// report, and each row's name reads `ID: <image id> (<resource name>)` from the
// object's image id and its resource name.
//
// An image record is:
//
//	u32 0xffffff89       // record marker
//	u32 local_id         // repeats the catalog row's local id
//	String name          // the resource name, "PDF" or "S1E" plus five digits
//	u32 payload_length
//	byte payload[payload_length]
//	u32 x, u32 y, u32, u32
//	u32 image_id         // the id the report row names
//
// The id is a stored field rather than a property of the name. A name of the
// form S1E plus five base-36 digits does encode it, but a payload shared between
// images is stored once under the name "PDF" and carries the id of the image it
// belongs to, which is not always the one whose record precedes it.
const (
	imageTypeCode     uint32 = 75
	imageRecordMarker uint32 = 0xffffff89
	// imageIDTrailerOffset is where the id sits after the declared payload.
	imageIDTrailerOffset = 16
	imageTrailerSize     = imageIDTrailerOffset + 4
)

type imageRecord struct {
	name string
	id   uint32
}

// readImageRecord reads one image record, or reports that the row does not point
// at one. Both the marker and the repeated local id are checked, so a row that
// points somewhere else yields nothing rather than a misread id.
func readImageRecord(data []byte, row catalogRow, bound int) (imageRecord, bool) {
	pointer := int(row.pointer)
	if !row.hasPointer() || pointer < 0 || pointer+8 > len(data) {
		return imageRecord{}, false
	}
	if u32(data, pointer) != imageRecordMarker || u32(data, pointer+4) != row.localID {
		return imageRecord{}, false
	}
	start, length, ok := encodedStringSpan(data, pointer+8)
	if !ok {
		return imageRecord{}, false
	}
	lengthAt := start + length
	if lengthAt+4 > len(data) {
		return imageRecord{}, false
	}
	payloadEnd := lengthAt + 4 + int(u32(data, lengthAt))
	if payloadEnd < lengthAt || payloadEnd+imageTrailerSize > len(data) {
		return imageRecord{}, false
	}
	if bound > 0 && payloadEnd+imageTrailerSize > bound {
		return imageRecord{}, false
	}
	return imageRecord{
		name: decodeText(data[start:lengthAt]),
		id:   u32(data, payloadEnd+imageIDTrailerOffset),
	}, true
}

// imageObjects returns the report's Image rows in ascending catalog local id
// order, which is the order the report emits them in.
//
// A row whose record does not read is skipped rather than guessed at, and
// unsupportedCatalogTypes counts it, so a package this reader cannot follow
// reports the omission instead of a short inventory.
func imageObjects(data []byte, catalog *packageCatalog) []PackageObject {
	rows := make([]catalogRow, 0)
	for _, row := range catalog.rows {
		if row.typeCode == imageTypeCode {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].localID < rows[j].localID })

	objects := make([]PackageObject, 0, len(rows))
	for _, row := range rows {
		record, ok := readImageRecord(data, row, catalog.recordBounds(row))
		if !ok {
			continue
		}
		// The format's row name is the object's identity here, as it is for a Font
		// row and its angle list. The resource name alone would not be: many rows
		// share the name "PDF", because a payload shared between images is stored
		// once.
		name := fmt.Sprintf("ID: %d (%s)", record.id, record.name)
		typeCode, localID, pointer := row.typeCode, row.localID, row.pointer
		objects = append(objects, PackageObject{
			ObjectType:    objectTypeName(imageTypeCode),
			Name:          name,
			ReportLabel:   reportLabels[imageTypeCode],
			ReportName:    name,
			Owner:         row.owner,
			CatalogOffset: row.offset,
			TypeCode:      &typeCode,
			LocalID:       &localID,
			Pointer:       &pointer,
		})
	}
	return objects
}

// unreadableImageRows counts the image rows imageObjects could not read, so the
// report states an omission it cannot avoid rather than hiding it.
func unreadableImageRows(data []byte, catalog *packageCatalog) int {
	var unreadable int
	for _, row := range catalog.rows {
		if row.typeCode != imageTypeCode {
			continue
		}
		if _, ok := readImageRecord(data, row, catalog.recordBounds(row)); !ok {
			unreadable++
		}
	}
	return unreadable
}
