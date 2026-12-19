package payload

// Class readers.
//
// A class reader here reads one record layout directly from stored bytes. It is
// not a pattern matcher: it states what the format is and fails where the
// stream disagrees. Where a field's meaning is not established, the raw value is
// carried through rather than named.
//
// Colour is the smallest such class and the most common. It appears nested
// inside nearly every drawing object, which is why it is worth having as a
// shared reader rather than as a per-family pattern.

// A Color is one nested colour object.
//
// The record stores its version, two words, and the terminator, so it is
// always sixteen bytes. The second word is a Windows COLORREF with red in the
// low byte. The first is a selector whose non-zero meanings are not
// established.
type Color struct {
	Selector uint32
	Value    uint32
}

// ColorBase is the class base for the colour object. Its version is 101, two
// past the base, so the record carries no blocks.
const ColorBase int32 = 100

// Red, Green, and Blue split the COLORREF.
func (c Color) Red() uint8   { return uint8(c.Value) }
func (c Color) Green() uint8 { return uint8(c.Value >> 8) }
func (c Color) Blue() uint8  { return uint8(c.Value >> 16) }

// ReadColor reads one nested colour object at the cursor.
//
// The version is read through the object framing, so an older colour object
// still decodes and still leaves the cursor on the field after it. A stored
// colour can carry version 0, below the class base, where the object carries
// its two words and no terminator. A version past 101 is the other
// direction and stops the read: it would carry blocks this reader would step
// over silently. See version.go.
func ReadColor(c *Cursor) Color {
	obj := ReadObject(c, ColorBase)
	RequireVersion(c, ColorVersions, obj.Version)
	var out Color
	out.Selector = c.U32()
	out.Value = c.U32()
	obj.End()
	return out
}

// HasColor reports whether a colour object starts at the cursor. It is for
// records where the field is optional; a decoder that knows the field is
// present should call ReadColor and let the cursor fail.
func (c *Cursor) HasColor() bool {
	head := c.Peek(16)
	return head != nil && leUint32(head) == 101 && leUint32(head[12:]) == Terminator
}
