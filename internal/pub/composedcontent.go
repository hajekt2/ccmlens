package pub

import (
	"bytes"
	"strings"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The composed-presentation node class inside catalog type-71 records.
//
// A type-71 record carries its wording in one of two established forms. The
// first nests logical-object trees, whose -131 store-version words the scan in
// logicalcontent.go locates. The second flattens the composition into
// positioned glyph runs: the record stores each paragraph's characters without
// their spaces, because every glyph carries its own coordinate and needs no
// word boundaries, together with one placement entry per positioned group. The
// same composition read from the design repository retains spaces in its
// authored text; this packaged form omits them.
//
// The node grammar is:
//	a0 00 00 00               the structure word every node opens with
//	01                        node kind 1, the positioned-text kind
//	u16 entryCount            placement entries following the characters
//	u16 charCount             characters of wording
//	charCount bytes           CP1252 characters, spaces already removed
//	entryCount x              i32 x, i32 y for the group's first character,
//	  13-byte entries         u8 coverage (>= 1), then the literal 00 ff 00 00
//	u32                       presence word, value not established
//	18 zero bytes             padding to the next node
//
// Two structural facts close the reader: the coverage counts sum exactly to
// charCount, so an entry can never be dropped or doubled silently, and the
// trailing padding is zero. A node that fails any part is
// stepped over whole; a record whose nodes all fail yields no wording and stays
// declared unread by the graphic side.

// composedNodeMarker prefixes every composed-presentation node: the 0xa0
// structure word followed by node kind 1.
var composedNodeMarker = []byte{0xa0, 0x00, 0x00, 0x00, 0x01}

// composedNodeTailSize covers the presence word and the zero padding that
// closes a node.
const composedNodeTailSize = 22

// composedPresentationWordingReason is the declaration an owner carries when
// its wording comes from the composed-presentation form of the logical-content
// record.
const composedPresentationWordingReason = "this owner's wording is read from the packaged " +
	"logical-content record's composed presentation, which stores the composition's " +
	"characters as positioned glyphs without space characters, so every character is " +
	"reported while word boundaries stay implicit"

// readComposedNodeTexts walks one type-71 record span for positioned-text
// nodes and returns the wording each carries. The walk is bounded by the span
// the catalog declares. A candidate that does not validate as a whole node is
// skipped by its own declared extent when one is readable, so the walk never
// rescans inside a failed node and bytes within it cannot surface as wording
// of their own; without a readable extent it steps past the marker.
func readComposedNodeTexts(data []byte, start, bound int) []string {
	var texts []string
	position := start
	for position+5 <= bound {
		relative := bytes.Index(data[position:bound], composedNodeMarker)
		if relative < 0 {
			break
		}
		at := position + relative
		text, next, ok := readComposedNode(data, at, bound)
		if text != "" && ok {
			// A node whose characters are all spaces carries no wording;
			// flow-page placeholder records hold such nodes between their
			// boxes.
			if strings.TrimSpace(text) != "" {
				texts = append(texts, text)
			}
		}
		position = next
	}
	return texts
}

// readComposedNode validates one node at at. It returns the node's wording
// plus the offset the scan continues from: just past the node when it
// validates, otherwise past the node's whole declared extent when the header
// numbers are readable and land inside the bound, or past the marker itself
// when they do not. Every gate is structural: declared counts against the
// span, character legality, summed coverage, entry tails, closing padding.
func readComposedNode(data []byte, at, bound int) (string, int, bool) {
	step := at + len(composedNodeMarker)
	if at+9 > bound {
		return "", step, false
	}
	entries := int(u16(data, at+5))
	chars := int(u16(data, at+7))
	end := at + 9 + chars + entries*13 + composedNodeTailSize
	// Each entry positions at least one character, so entries can never
	// exceed characters; zero on either side is not a text node.
	if entries <= 0 || chars <= 0 || entries > chars || end > bound {
		return "", step, false
	}
	// The declared extent is readable and bounded: a failure from here on
	// skips the whole candidate, never rescan inside it.
	step = end
	raw := data[at+9 : at+9+chars]
	for _, value := range raw {
		if value < 0x20 || value == 0x7f {
			return "", step, false
		}
	}
	offset := at + 9 + chars
	covered := 0
	for i := 0; i < entries; i++ {
		if offset+13 > bound {
			return "", step, false
		}
		coverage := int(data[offset+8])
		// The four bytes after the coverage count are a literal the format
		// emits on every entry.
		if coverage <= 0 ||
			data[offset+9] != 0x00 || data[offset+10] != 0xff ||
			data[offset+11] != 0x00 || data[offset+12] != 0x00 {
			return "", step, false
		}
		covered += coverage
		offset += 13
	}
	if covered != chars {
		return "", step, false
	}
	if offset+composedNodeTailSize > bound {
		return "", step, false
	}
	for _, value := range data[offset+4 : offset+composedNodeTailSize] {
		if value != 0 {
			return "", step, false
		}
	}
	return payload.DecodeANSI(raw), end, true
}
