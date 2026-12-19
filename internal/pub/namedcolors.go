package pub

import (
	"encoding/binary"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The package's named-colour palette: the payload of the one type-142 catalog
// row every package carries.
//
// The record is a counted list of colour definitions, and each definition
// carries what the design repository stores in its NAMED_COLOR rows: a name, a
// colour value, and a grouping. A text run selects one entry by storing
// selector 50 and the entry's one-based ordinal, which is how a package run
// names a colour object without any OI link - the ordinal is the link.
//
// Field order per entry:
//
//	u32 lead                // position is format-defined; meaning not established
//	u32 version = 0x69
//	u32 ordinal             // one-based, 1..count in stored order
//	u32 _                   // zero
//	nested colour:
//	    u32 version = 0x65  // always present
//	    u32 selector        // 0: direct RGB form, 1: four percentage channels
//	    u32 value           // selector 0: 0x00BBGGRR; selector 1: C, M, Y, K bytes
//	    u32 stamp           // constant 0x42f00757, not an edit date
//	u16 x3                  // zero
//	MFC string name         // byte length; 0xFF u16 escape for long strings,
//	                        // and that u16 may be the 0xFFFE width tag that
//	                        // opens the UTF-16LE form wide packages write
//	u32 count + bytes       // secondary string, empty in stored payloads
//	u32 count + bytes group // the display group entries are grouped under
//	u32 family              // small int that follows the grouping
//	u32 0x69
//	u32 4
//	u32 _
//	u32 100
//	u32 _
//	u32 stamp               // the same stamp value again
//
// The record itself opens version 0x66, states its count, and ends on one more
// copy of the stamp. A record whose framing does not hold fails
// closed, and the caller treats the palette as absent rather than guessing.

// namedColorsRecordVersion is the outer record version the format stores.
const namedColorsRecordVersion = uint32(0x66)

// namedColorEntryVersion is the per-entry version the format stores.
const namedColorEntryVersion = uint32(0x69)

// namedColorStamp is the constant stored where a date would sit. It appears
// once inside each entry's colour, once in the entry tail, and once after the
// last entry. It is not a timestamp: every record form stores it, so validating
// it checks framing rather than sample identity.
const namedColorStamp = uint32(0x42f00757)

// NamedColor is one entry of the package's named-colour palette.
//
// Ordinal is the entry's one-based position, which is what a run's selector-50
// value names, so it is published: it is the record's own numbering of its
// entries rather than a position inside the file, and it is what makes the
// selection mechanism legible. It is still not an identity - the design state's
// named-colour reference carries the entry's name and no oi, because an ordinal
// is a position in one package's record and not a Design repository identity.
//
// Colour is reported in the same nested form every run colour uses, not as the
// record's packed COLORREF, so a reader never has to know the payload's byte
// order. An entry whose stored colour this contract cannot represent keeps its
// name and reports no colour, rather than costing every run in the package the
// name it resolved.
//
// An entry's colour is stored in one of the two direct models a run colour can
// use: selector 0 holds red, green and blue, and selector 1 holds cyan,
// magenta, yellow and black as percentages. The decoded entry reports the
// model it stores.
type NamedColor struct {
	Ordinal int64     `json:"ordinal"`
	Name    string    `json:"name"`
	Group   string    `json:"group,omitempty"`
	Color   *RunColor `json:"color,omitempty"`
}

// namedColorPalette decodes the type-142 record between row pointer and bound.
// It returns nil when the bytes do not hold the expected layout, which the
// caller reports rather than approximating.
// The bound is the catalog's next-pointer answer, which is zero when this row
// has the greatest pointer in the package - the record then runs to the end of
// the file, the same reading every other record reader gives a zero bound. A
// pointer or bound outside the file is a catalog this reader cannot trust, and
// fails closed rather than slicing.
func namedColorPalette(data []byte, start, bound int) []NamedColor {
	if start < 0 || start > len(data) {
		return nil
	}
	if bound <= 0 || bound > len(data) {
		bound = len(data)
	}
	if bound <= start {
		return nil
	}
	palette, _ := decodeNamedColors(data[start:bound])
	return palette
}

// decodeNamedColors parses one palette record and names the field where it
// stopped holding the expected layout, without publishing positions.
func decodeNamedColors(region []byte) ([]NamedColor, string) {
	at := 0
	fail := func(why string) ([]NamedColor, string) {
		return nil, why
	}
	word := func() (uint32, bool) {
		if at+4 > len(region) {
			return 0, false
		}
		value := binary.LittleEndian.Uint32(region[at:])
		at += 4
		return value, true
	}
	half := func() (uint16, bool) {
		if at+2 > len(region) {
			return 0, false
		}
		value := binary.LittleEndian.Uint16(region[at:])
		at += 2
		return value, true
	}
	// The name is an MFC length-prefixed string, which carries its length in
	// the archive's escalating encoding under an optional 0xFFFE width tag.
	// encodedStringDetails reads every form of that prefix, so the name goes through
	// it rather than through a second copy that would drift from it: a
	// wide-string package stores its names tagged, and a reader that does not
	// handle the tag refuses the whole record and costs every run its named colour.
	text := func() (string, bool) {
		start, length, wide, ok := encodedStringDetails(region, at)
		if !ok {
			return "", false
		}
		bytes := region[start : start+length]
		at = start + length
		if wide {
			return decodeWideText(bytes), true
		}
		return string(bytes), true
	}

	version, ok := word()
	if !ok {
		return fail("record version unreadable")
	}
	if version != namedColorsRecordVersion {
		return fail("record version mismatch")
	}
	count, ok := word()
	if !ok {
		return fail("count unreadable")
	}
	if count == 0 || count > 4096 {
		return fail("count out of range")
	}
	palette := make([]NamedColor, 0, count)
	for index := uint32(0); index < count; index++ {
		// The entry opens with a word whose stored value is one. Its position is fixed by
		// the stored value, its meaning is not, so it is consumed and not validated: any
		// value still frames the entry.
		if _, ok := word(); !ok {
			return fail("entry lead unreadable")
		}
		entryVersion, ok := word()
		if !ok {
			return fail("entry version unreadable")
		}
		if entryVersion != namedColorEntryVersion {
			return fail("entry version mismatch")
		}
		ordinal, ok := word()
		if !ok {
			return fail("ordinal unreadable")
		}
		// The ordinal is what a run's selector-50 value names, and the layout
		// is only understood while it is the entry's own one-based position. A
		// record that numbers its entries any other way is a record this reader
		// does not recognise, and resolving a run through it would name the wrong
		// colour rather than none.
		if ordinal != index+1 {
			return fail("ordinal out of stored order")
		}
		if _, ok := word(); !ok { // reserved, zero in stored payloads
			return fail("reserved word unreadable")
		}
		colourVersion, ok := word()
		if !ok {
			return fail("colour version unreadable")
		}
		if colourVersion != 0x65 {
			return fail("colour version mismatch")
		}
		selector, ok := word()
		if !ok {
			return fail("colour selector unreadable")
		}
		value, ok := word()
		if !ok {
			return fail("colour value unreadable")
		}
		stamp, ok := word()
		if !ok || stamp != namedColorStamp {
			return fail("colour stamp mismatch")
		}
		for i := 0; i < 3; i++ {
			if _, ok := half(); !ok {
				return fail("half-word unreadable")
			}
		}
		name, ok := text()
		if !ok {
			return fail("name unreadable")
		}
		skip, ok := word()
		if !ok || skip > 4096 || at+int(skip) > len(region) {
			return fail("secondary string unreadable")
		}
		at += int(skip)
		// The group string is written like the secondary one: a u32 count of
		// narrow bytes, not the MFC form the name uses.
		raw, ok := word()
		if !ok || raw > 4096 || at+int(raw) > len(region) {
			return fail("group unreadable")
		}
		group := string(region[at : at+int(raw)])
		at += int(raw)
		family, ok := word()
		if !ok {
			return fail("family unreadable")
		}
		blockVersion, okA := word()
		blockLevel, okB := word()
		tail1, okC := word()
		tail2, okD := word()
		tail3, okE := word()
		stamp2, okF := word()
		if !(okA && okB && okC && okD && okE && okF) {
			return fail("entry tail unreadable")
		}
		// The block header words and the trailing stamp are checked; the three
		// fields between are data and are consumed unchecked.
		if blockVersion != namedColorEntryVersion || blockLevel != 4 || stamp2 != namedColorStamp {
			return fail("entry tail framing mismatch")
		}
		_, _, _, _ = tail1, tail2, tail3, family
		entry := NamedColor{Ordinal: int64(ordinal), Name: name, Group: group}
		// Only the two direct models are a colour an entry can define. Selector
		// 50 is the reference form a run uses to reach this palette, and an
		// entry that pointed back into it would define nothing.
		if selector == 0 || selector == 1 {
			if colour, ok := runColor(payload.Color{Selector: selector, Value: value}, nil); ok {
				entry.Color = &colour
			}
		}
		palette = append(palette, entry)
	}
	if trailing, ok := word(); !ok || trailing != namedColorStamp {
		return fail("record tail mismatch")
	}
	return palette, ""
}
