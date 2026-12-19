package pub

import (
	"bytes"
	"fmt"
	"strings"
)

// Fixed package header fields. Offsets are read directly instead of being
// searched for.
const (
	headerCreationDateOffset = 0x44 // f64, OLE automation date in SBCS mode
	headerCreatedByOffset    = 0x50 // MFC length-prefixed string in SBCS mode
	headerAsOfDateOffset     = 0x70 // f64, OLE automation date in SBCS mode
	headerAppVersionOffset   = 0x85 // u32, application version times 100 in SBCS mode

	// headerCreatedByEnd is where the created-by string ends. The fields after it
	// are only read when the string ends here, because a different length could
	// shift them or leave them in place.
	headerCreatedByEnd = 0x58
)

// applicationRecordSearchLimit bounds the search for the application record.
const applicationRecordSearchLimit = 0x10000

// applicationTypeCode is the object type of the application record. It has no
// report section, so it never appears in the catalog.
const applicationTypeCode uint32 = 1

// packageHeader holds the values carried by the fixed header area.
type packageHeader struct {
	creationDate   *string
	createdBy      *string
	appLocalID     *uint32
	asOfDate       *string
	appVersionX100 *uint32
	appName        *string
	appRevisedDate *string
}

// readPackageHeader reads the fixed header and, using the application id it
// carries, the application record.
func readPackageHeader(data []byte) packageHeader {
	var header packageHeader
	markerEnd, ok := packageHeaderEnd(data)
	hasPackageMarker := ok
	if !ok {
		// Without a full package marker the header fields are read at the fixed
		// single-byte-string offsets.
		if len(data) < headerCreatedByOffset+1 {
			return header
		}
		markerEnd = headerCreationDateOffset
	}

	creationDateOffset := markerEnd
	createdByOffset := markerEnd + 12
	if value, ok := oleDateText(data, creationDateOffset); ok {
		header.creationDate = &value
	}

	createdBy, next, ok := readEncodedString(data, createdByOffset)
	if !ok || !visibleTextBytes([]byte(createdBy)) {
		return header
	}
	header.createdBy = &createdBy

	// Everything past the variable-length string is only trusted at the
	// established layout.
	if !hasPackageMarker && next != headerCreatedByEnd {
		return header
	}
	if next+44 >= len(data) {
		return header
	}

	if next+4 <= len(data) {
		localID := u32(data, next)
		header.appLocalID = &localID
	}
	if value, ok := oleDateText(data, next+24); ok {
		header.asOfDate = &value
	}
	_, appVersionOffset, ok := readEncodedString(data, next+44)
	if !ok || appVersionOffset+4 > len(data) {
		return header
	}
	if appVersionOffset+4 <= len(data) {
		version := u32(data, appVersionOffset)
		header.appVersionX100 = &version
	}

	if header.appLocalID != nil {
		if name, revised, ok := readApplicationRecord(data, *header.appLocalID); ok {
			header.appName = &name
			if revised != "" {
				header.appRevisedDate = &revised
			}
		}
	}
	return header
}

// readApplicationRecord finds the application object and returns its name and
// revision date.
//
// The record is located by the three-word object header every object carries,
// keyed on the application id read from the file header, so the match is checked
// against the file rather than guessed from surrounding text:
//
//	f64  revised            // 24 bytes before the name
//	u32  _
//	u32  version            // 0x68
//	u32  type               // 1
//	u32  local_id           // matches the id at header offset 0x58
//	String name
func readApplicationRecord(data []byte, localID uint32) (string, string, bool) {
	needle := make([]byte, 12)
	putU32(needle[0:], 0x68)
	putU32(needle[4:], applicationTypeCode)
	putU32(needle[8:], localID)

	limit := min(len(data), applicationRecordSearchLimit)
	for start := 0; start < limit; {
		rel := bytes.Index(data[start:limit], needle)
		if rel < 0 {
			return "", "", false
		}
		offset := start + rel
		name, _, ok := readEncodedString(data, offset+12)
		if ok && name != "" && nameTextBytes([]byte(name)) {
			revised, _ := oleDateText(data, offset-12)
			return name, revised, true
		}
		start = offset + 1
	}
	return "", "", false
}

// The application path is a variable-length block. Its payload is a single
// length-prefixed string that fills the block exactly, the block that follows is
// the next level, and the block before it ends where it starts. Those three
// constraints identify it without ranking candidates by how path-like they look.
const (
	applicationPathLevel = 0x83
	applicationPathNext  = 0x84
	applicationPathPrev  = 0x82

	applicationPathSearchStart = 0x400
	applicationPathSearchEnd   = 0x8000
	applicationPathMaxLength   = 1024
)

// readApplicationPath reads the stored application path.
//
// The block payload is a length-prefixed string, so its first byte is a length
// and not part of the path. Reading the block as raw text would yield a
// spurious leading character.
func readApplicationPath(data []byte) *string {
	end := min(applicationPathSearchEnd, len(data)-12)
	for offset := applicationPathSearchStart; offset < end; offset++ {
		if u32(data, offset) != applicationPathLevel {
			continue
		}
		length := int(u32(data, offset+4))
		if length < 4 || length > applicationPathMaxLength || offset+8+length+4 > len(data) {
			continue
		}
		blockEnd := offset + 8 + length
		if u32(data, blockEnd) != applicationPathNext {
			continue
		}
		path, next, ok := readEncodedString(data, offset+8)
		if !ok || next != blockEnd {
			continue
		}
		if !strings.ContainsAny(path, `/\`) || !visibleTextBytes([]byte(path)) {
			continue
		}
		if !blockPrecedes(data, offset, applicationPathPrev) {
			continue
		}
		return &path
	}
	return nil
}

// blockPrecedes reports whether a block of the given level ends exactly where the
// block at offset begins, which is what block contiguity requires.
func blockPrecedes(data []byte, offset int, level uint32) bool {
	start := max(0, offset-applicationPathMaxLength)
	for candidate := start; candidate+8 < offset; candidate++ {
		if u32(data, candidate) != level {
			continue
		}
		if candidate+8+int(u32(data, candidate+4)) == offset {
			return true
		}
	}
	return false
}

// oleDateText reads an OLE automation date and formats it the way the format's
// overview block does. Values outside a plausible range are rejected so that
// zeroed or unrelated bytes do not produce a date.
func oleDateText(data []byte, offset int) (string, bool) {
	if offset < 0 || offset+8 > len(data) {
		return "", false
	}
	value := f64(data, offset)
	if value < 30000 || value > 80000 {
		return "", false
	}
	return oleToTime(value).Format("01/02/2006  15:04"), true
}

func putU32(buf []byte, value uint32) {
	buf[0] = byte(value)
	buf[1] = byte(value >> 8)
	buf[2] = byte(value >> 16)
	buf[3] = byte(value >> 24)
}

// headerAppOI renders the application's object id, which the header stores as
// the local id it locates the application record by.
//
// A local id is the database OI the object was built from - the same fact the
// catalog rows carry for every other object - so this is the application's OI
// in the repository lineage the package was built from, and it is what pairs a
// package's design-state subject with a repository's. It is rendered as a
// decimal string because every other overview value is a string, and a stored
// report has to read back as the same value it was written from.
func headerAppOI(header packageHeader) *string {
	if header.appLocalID == nil || *header.appLocalID == 0 {
		return nil
	}
	return stringPtr(fmt.Sprint(*header.appLocalID))
}

// headerAppVersion renders the application version stored as hundredths.
func headerAppVersion(header packageHeader) *string {
	if header.appVersionX100 == nil || *header.appVersionX100 == 0 {
		return nil
	}
	value := *header.appVersionX100
	if value%100 == 0 {
		return stringPtr(fmt.Sprint(value / 100))
	}
	return stringPtr(fmt.Sprintf("%d.%02d", value/100, value%100))
}
