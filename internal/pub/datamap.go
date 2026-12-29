package pub

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// A File's per-field datamap is a counted list of layout records. Each record
// declares record type 0x6a and literal version 0x73, so each record reads:
//
//	u32 0x73;
//	u32 ordinal;              // 1..count, consecutive
//	u32 name_length;          // a plain u32, not an MFC length prefix
//	byte name[name_length];
//	byte _[8];
//	u32 has_alias;
//	String alias;             // always written; empty when has_alias is 0
//	byte _[16];
//	u32 depth;
//	u32 depth;                // repeated
//	String parent_path;       // ancestors, space separated
//	byte _;
//	u32 _;
//	u32 field_count;
//	field_count x Field;      // the same framed Field record as RecordLayout
//	u32 attribute_count;
//	attribute_count x Attribute {
//	    u32 0x65;
//	    u32 ordinal;          // the ordinal of the element's record
//	    String name;
//	    String value;         // a sample
//	    u32 required;
//	    u32 terminator;       // the one every record ends with
//	}
//
// A Field's part number says which part of the element its variable reads: the
// zero-based position of an attribute in that list, or -2 for the text.
//
// Four things cross-check every node, so a list either walks exactly or is
// rejected: the declared count equals the number of consecutive ordinals, has_alias
// is set exactly when the alias has content, and depth equals the number of
// components in parent_path; the declared field count must walk through complete
// framed Field records.
const (
	datamapNodeVersion   uint32 = 0x73
	datamapNameGap              = 8
	datamapAliasGap             = 16
	datamapFieldCountGap        = 5
	datamapFieldsGap            = 9
	// datamapAttributeVersion opens each entry of an element's attribute list.
	datamapAttributeVersion uint32 = 0x65
	// maxDatamapNodes bounds a declared count so a corrupt word cannot drive a long
	// walk.
	maxDatamapNodes = 1 << 16
)

// datamapNode is one field of a file's datamap.
type datamapNode struct {
	name             string
	parent           string
	variableLocalIDs []uint32
	// parts holds the part of the element each of those variables reads.
	parts []int32
	// attributes names the element's attributes in stored order. It is nil when
	// the list did not read, and empty when the element has none.
	attributes []string
}

// path renders the node as the slash-separated path the report uses.
func (node datamapNode) path() string {
	if node.parent == "" {
		return node.name
	}
	return strings.Join(append(strings.Fields(node.parent), node.name), "/")
}

// readDatamapNode reads one XMLLayout record at offset, returning the node and
// the offset after its declared Field records, where the next ordinal search begins.
func readDatamapNode(data []byte, offset, limit int) (datamapNode, int, bool) {
	if limit > len(data) || offset+12 > limit || u32(data, offset) != datamapNodeVersion {
		return datamapNode{}, 0, false
	}
	nameLength := int(u32(data, offset+8))
	nameEnd := offset + 12 + nameLength
	if nameLength < 0 || nameEnd > limit {
		return datamapNode{}, 0, false
	}
	node := datamapNode{name: decodeText(data[offset+12 : nameEnd])}

	cursor := nameEnd + datamapNameGap
	if cursor+4 > limit {
		return datamapNode{}, nameEnd, false
	}
	hasAlias := u32(data, cursor)
	alias, cursor, ok := readEncodedString(data, cursor+4)
	if !ok || (hasAlias != 0) != (alias != "") {
		return datamapNode{}, nameEnd, false
	}
	cursor += datamapAliasGap
	if cursor+8 > limit {
		return datamapNode{}, nameEnd, false
	}
	depth, repeated := u32(data, cursor), u32(data, cursor+4)
	parent, cursor, ok := readEncodedString(data, cursor+8)
	if !ok || depth != repeated {
		return datamapNode{}, nameEnd, false
	}
	if depth != uint32(len(strings.Fields(parent))) {
		return datamapNode{}, nameEnd, false
	}
	node.parent = parent
	if cursor+datamapFieldsGap > limit {
		return datamapNode{}, nameEnd, false
	}
	declared := int(u32(data, cursor+datamapFieldCountGap))
	if declared < 0 || declared > maxLayoutFields {
		return datamapNode{}, nameEnd, false
	}
	fieldCursor := cursor + datamapFieldsGap
	for index := 0; index < declared; index++ {
		field, next, ok := readLayoutField(data, fieldCursor, limit)
		if !ok {
			return datamapNode{}, nameEnd, false
		}
		node.variableLocalIDs = append(node.variableLocalIDs, field.variableLocalID)
		node.parts = append(node.parts, field.part)
		fieldCursor = next
	}
	node.attributes = readDatamapAttributes(data, fieldCursor, limit)
	return node, fieldCursor, true
}

// readDatamapAttributes reads the attribute names listed at offset, or nil when
// the list does not walk to its end.
func readDatamapAttributes(data []byte, offset, limit int) []string {
	if offset+4 > limit {
		return nil
	}
	count := int(u32(data, offset))
	if count < 0 || count > maxLayoutFields {
		return nil
	}
	names := []string{}
	cursor := offset + 4
	for index := 0; index < count; index++ {
		if cursor+8 > limit || u32(data, cursor) != datamapAttributeVersion {
			return nil
		}
		name, next, ok := readBoundedEncodedString(data, cursor+8, limit)
		if !ok {
			return nil
		}
		_, next, ok = readBoundedEncodedString(data, next, limit)
		if !ok || next+8 > limit || u32(data, next+4) != objectTerminator {
			return nil
		}
		names = append(names, name)
		cursor = next + 8
	}
	return names
}

// readDatamapNodes walks the whole list in [low, high). The list is anchored on its
// ordinal-1 record, with the count in the word immediately before it; anchoring on
// the version word alone finds a coincidental match and reads a meaningless count.
func readDatamapNodes(data []byte, low, high int) ([]datamapNode, bool) {
	if low < 0 || high > len(data) || low >= high {
		return nil, false
	}
	var anchor [8]byte
	binary.LittleEndian.PutUint32(anchor[0:], datamapNodeVersion)
	binary.LittleEndian.PutUint32(anchor[4:], 1)
	start := indexIn(data, low, high, anchor[:])
	if start < 0 || start < low+4 {
		return nil, false
	}
	declared := int(u32(data, start-4))
	if declared <= 0 || declared > maxDatamapNodes {
		return nil, false
	}
	nodes := make([]datamapNode, 0, declared)
	cursor := start
	for ordinal := 1; ordinal <= declared; ordinal++ {
		var wanted [8]byte
		binary.LittleEndian.PutUint32(wanted[0:], datamapNodeVersion)
		binary.LittleEndian.PutUint32(wanted[4:], uint32(ordinal))
		at := indexIn(data, cursor, high, wanted[:])
		if at < 0 {
			return nil, false
		}
		node, next, ok := readDatamapNode(data, at, high)
		if !ok {
			return nil, false
		}
		nodes = append(nodes, node)
		cursor = next
	}
	return nodes, true
}

func indexIn(data []byte, low, high int, pattern []byte) int {
	if low < 0 || high > len(data) || low >= high {
		return -1
	}
	relative := bytes.Index(data[low:high], pattern)
	if relative < 0 {
		return -1
	}
	return low + relative
}
