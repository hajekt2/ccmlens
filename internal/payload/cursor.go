// Package payload reads repository CONTENT values as the sequential byte
// stream they are.
//
// A CONTENT payload is not a fixed C struct. Strings carry their own length
// prefix, records carry their own size, and word- and half-word-sized fields
// are interleaved without padding, so a field's position depends on the
// lengths of everything before it. Reading such a stream at absolute offsets
// works only while every preceding field is the same size as assumed; one
// optional or variable-length field upstream shifts the rest.
//
// Cursor makes that dependency explicit. A decoder states the field order and
// the cursor tracks the position, so a variable-length field relocates the
// fields after it instead of invalidating them.
package payload

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ErrShort reports a read past the end of the payload. Callers distinguish it
// from a structural mismatch only through the reader they used; both are
// decode failures and both must fail closed.
var ErrShort = errors.New("payload read past end")

// ErrEncoding reports a length-prefixed string whose bytes are not valid
// UTF-16LE.
var ErrEncoding = errors.New("payload string is not valid UTF-16LE")

// ErrExtendedLength reports a string length that does not fit the addressable
// payload. The escalating length forms are all decoded; this is the residual
// case of a declared length no payload could hold.
var ErrExtendedLength = errors.New("payload string length is out of range")

// ErrMismatch reports a structural constant that did not hold, which means the
// cursor is no longer aligned with the record it was reading.
var ErrMismatch = errors.New("payload structural constant did not match")

// CharWidth is the number of bytes the archive spends on one character.
//
// A string is stored at one of two character widths, and the stream does not
// record which. So the width cannot be recovered from the bytes, and a reader
// that assumes one silently misreads every string stored at the other. The
// caller knows where the payload came from, so the caller states the width.
type CharWidth uint8

const (
	// WideChars is UTF-16LE, two bytes per character. It is the zero value because
	// it is what the design repository's CONTENT payloads use throughout: every
	// string in them carries the 0xfffe width tag.
	WideChars CharWidth = iota
	// NarrowChars is one byte per character. Package payloads are stored this
	// way unless the archive is in double-byte mode.
	NarrowChars
)

// bytesPerChar returns the width in bytes.
func (w CharWidth) bytesPerChar() int {
	if w == NarrowChars {
		return 1
	}
	return 2
}

// New returns a cursor positioned at the start of data, reading wide
// characters. The cursor does not copy data and never writes to it.
func New(data []byte) *Cursor { return &Cursor{data: data} }

// NewWithWidth returns a cursor that reads untagged strings at the given
// character width. Use it for payloads whose archive was not in wide mode; a
// caller that cannot say which mode the archive was in has to try both and
// require exactly one to consume the record's fields exactly, because the
// stream does not say.
func NewWithWidth(data []byte, width CharWidth) *Cursor {
	return &Cursor{data: data, width: width}
}

// EnableBlockHeaders opts in to retaining object spans and block headers visited
// by Object.Block and Object.End. Normal semantic reads do not retain them.
// Enable this before reading an object, not partway through its block list.
func (c *Cursor) EnableBlockHeaders() { c.blockHeaders = true }

// Width returns the character width this cursor reads untagged strings at.
func (c *Cursor) Width() CharWidth { return c.width }

// CharBytes returns how many bytes one character costs at this cursor's width.
// A decoder bounding a character count against the remaining payload has to
// multiply by this rather than by two, or it rejects a narrow string that fits.
func (c *Cursor) CharBytes() int { return c.width.bytesPerChar() }

// At returns the current offset. It is meaningful after a successful read and
// is the value a decoder records when it needs to anchor a later slice.
func (c *Cursor) At() int { return c.at }

// Len returns the total payload size.
func (c *Cursor) Len() int { return len(c.data) }

// Remaining returns the number of unread bytes, or zero once the cursor has
// failed.
func (c *Cursor) Remaining() int {
	if c.err != nil {
		return 0
	}
	return len(c.data) - c.at
}

// Err returns the first error, or nil if every read so far succeeded.
func (c *Cursor) Err() error { return c.err }

// Ok reports whether every read so far succeeded.
func (c *Cursor) Ok() bool { return c.err == nil }

// Fail records a structural mismatch the cursor cannot detect itself, so a
// decoder's own checks share the sticky-error path.
func (c *Cursor) Fail(err error) {
	if c.err == nil && err != nil {
		c.err = err
	}
}

// FailWith records a failure together with the name of what stopped the reader.
//
// Most failures are named by the caller that notices them, because only it
// knows which record it was in the middle of. A version ceiling is the
// exception: it is checked deep inside a nested class whose caller has no field
// of its own to record it in, and the name is the whole value of the check -
// "outside the supported range" with no class and no version says nothing an
// operator can act on. Carrying it on the cursor puts it where every caller up
// the stack can read it without threading a return value through classes that
// have no other reason to change.
func (c *Cursor) FailWith(err error, stop string) {
	if c.err != nil || err == nil {
		return
	}
	c.err = err
	c.stop = stop
}

// Stop returns the name recorded with the first failure, empty when the failure
// was not a named one.
func (c *Cursor) Stop() string { return c.stop }

// Seek moves to an absolute offset. Seeking outside the payload fails rather
// than clamping, because a computed offset that lands outside is a decode
// failure, not a position to recover from.
func (c *Cursor) Seek(offset int) {
	if c.err != nil {
		return
	}
	if offset < 0 || offset > len(c.data) {
		c.err = ErrShort
		return
	}
	c.at = offset
}

// Skip advances by n bytes. A decoder uses it for regions whose field layout
// is not established, so the bytes stay unread rather than being assigned
// invented names.
func (c *Cursor) Skip(n int) { c.take(n) }

// take advances by n and returns the consumed slice, or nil on failure.
func (c *Cursor) take(n int) []byte {
	if c.err != nil {
		return nil
	}
	if n < 0 || c.at+n > len(c.data) {
		c.err = ErrShort
		return nil
	}
	out := c.data[c.at : c.at+n]
	c.at += n
	return out
}

// U8 reads one byte.
func (c *Cursor) U8() uint8 {
	b := c.take(1)
	if b == nil {
		return 0
	}
	return b[0]
}

// U16 reads a little-endian half word.
func (c *Cursor) U16() uint16 {
	b := c.take(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

// U32 reads a little-endian word.
func (c *Cursor) U32() uint32 {
	b := c.take(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

// I32 reads a little-endian signed word. Payload fields that carry a sentinel
// such as -1 need the signed reading.
func (c *Cursor) I32() int32 { return int32(c.U32()) }

// F32 reads a little-endian IEEE-754 single. Payloads mix these with integer
// fields, so a decoder must know which reader a field needs.
func (c *Cursor) F32() float32 { return math.Float32frombits(c.U32()) }

// U64 reads a little-endian double word.
func (c *Cursor) U64() uint64 {
	b := c.take(8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

// F64 reads a little-endian IEEE-754 double. These are stored unaligned like
// every other field.
func (c *Cursor) F64() float64 { return math.Float64frombits(c.U64()) }

// Bytes reads n raw bytes without interpreting them.
func (c *Cursor) Bytes(n int) []byte { return c.take(n) }

// PeekI32 returns the next word without consuming it, or zero if the cursor has
// failed or fewer than four bytes remain. It is for a length a later record
// needs but the reader that consumes it does not return.
func (c *Cursor) PeekI32() int32 {
	b := c.Peek(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}

// Peek returns the next n bytes without advancing, or nil if fewer remain. It
// does not set the error, so a decoder can test for an optional record.
func (c *Cursor) Peek(n int) []byte {
	if c.err != nil || n < 0 || c.at+n > len(c.data) {
		return nil
	}
	return c.data[c.at : c.at+n]
}

// TextMarker is the three-byte prefix that introduces a wide length-prefixed
// string: the 0xff length escape followed by the 0xfffe width tag.
var TextMarker = [3]byte{0xff, 0xfe, 0xff}

// HasText reports whether a wide length-prefixed string starts at the cursor,
// without consuming it or setting the error.
//
// A narrow string carries no tag at all, so this cannot see one. Callers that
// need a narrow string must know the field is there from the field order.
func (c *Cursor) HasText() bool {
	head := c.Peek(4)
	return head != nil && head[0] == TextMarker[0] && head[1] == TextMarker[1] && head[2] == TextMarker[2]
}

// textLength reads one length in the archive's escalating encoding and reports
// whether the 0xfffe width tag preceded it.
//
// The encoding:
//
//	b := u8; if b < 0xff        -> b
//	w := u16; if w == 0xfffe    -> width tag, read another length
//	          if w != 0xffff    -> w
//	          else              -> u32
func (c *Cursor) textLength() (count int, tagged bool) {
	for pass := 0; pass < 2; pass++ {
		first := c.U8()
		if c.err != nil {
			return 0, tagged
		}
		if first < 0xff {
			return int(first), tagged
		}
		short := c.U16()
		if c.err != nil {
			return 0, tagged
		}
		switch short {
		case 0xfffe:
			// Width tag. The length itself follows, in the same encoding.
			tagged = true
			continue
		case 0xffff:
			long := c.U32()
			if c.err != nil {
				return 0, tagged
			}
			if long > uint32(len(c.data)) {
				c.err = ErrExtendedLength
				return 0, tagged
			}
			return int(long), tagged
		default:
			return int(short), tagged
		}
	}
	// Two width tags in a row is not a length.
	c.err = ErrEncoding
	return 0, tagged
}

// Text reads one length-prefixed wide string and leaves the cursor after its
// last code unit. The count comes from the payload, so a string of any length
// keeps the following fields addressable.
//
// All three length forms are decoded. The 255-unit boundary matters in
// practice: an inline usage-rule script can cross it, and refusing the longer
// forms would relocate every field after such a string.
//
// An empty string is valid and returns "" with no error; callers that require
// a value must check the result rather than relying on the cursor.
func (c *Cursor) Text() string {
	value, _, _ := c.TextAt()
	return value
}

// TextAt returns the decoded string and the half-open byte range of its
// complete serialized field, including its length and width tag. On failure
// the offsets are zero; the cursor's sticky error explains the failure.
func (c *Cursor) TextAt() (value string, start, end int) {
	if c.err != nil {
		return "", 0, 0
	}
	start = c.At()
	value = c.readText()
	if c.err != nil {
		return "", 0, 0
	}
	return value, start, c.At()
}

func (c *Cursor) readText() string {
	if c.err != nil {
		return ""
	}
	count, tagged := c.textLength()
	if c.err != nil {
		return ""
	}
	if !tagged {
		if count == 0 {
			// An empty string is the same zero bytes either way, so there is nothing here
			// to guess at. The width tag is present only when there are characters to tag,
			// and a logical cell's trailing name is often empty.
			return ""
		}
		// An untagged non-empty string is narrow. In a wide archive that cannot
		// happen, so it is a misread field and must not be guessed at; in a
		// narrow one it is the ordinary case.
		if c.width == NarrowChars {
			return c.NarrowText(count)
		}
		c.err = ErrEncoding
		return ""
	}
	body := c.take(count * 2)
	if body == nil {
		return ""
	}
	value, ok := DecodeUTF16(body)
	if !ok {
		c.err = ErrEncoding
		return ""
	}
	return value
}

// NarrowText reads a string of count single-byte characters. An archive in
// SBCS mode stores these without any tag, so the caller must know both that
// the field is narrow and how long it is.
func (c *Cursor) NarrowText(count int) string {
	body := c.take(count)
	if body == nil {
		return ""
	}
	return DecodeANSI(body)
}

// cp1252Upper maps the bytes where CP1252 and Latin-1 disagree.
//
// Single-byte strings use the Windows ANSI code page, not Latin-1. The two agree everywhere except 0x80-0x9f, which is where CP1252
// keeps the curly quotes, the dashes, and the ellipsis - the characters that
// actually occur in correspondence wording. Decoding those as Latin-1 yields
// C1 control characters, so the difference is not cosmetic.
var cp1252Upper = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
	0x88: 'ˆ', 0x89: '‰', 0x8a: 'Š', 0x8b: '‹', 0x8c: 'Œ', 0x8e: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	0x98: '˜', 0x99: '™', 0x9a: 'š', 0x9b: '›', 0x9c: 'œ', 0x9e: 'ž', 0x9f: 'Ÿ',
}

// DecodeANSI decodes single-byte characters in the Windows ANSI code page.
//
// A byte that CP1252 leaves undefined becomes U+FFFD. That is a real decode
// failure rather than a value, but it cannot be reported as one here: the byte
// is inside a string whose length the record already declared, so refusing it
// would relocate every field after the string over one unmapped character.
func DecodeANSI(data []byte) string {
	ascii := true
	for _, value := range data {
		if value >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(data)
	}
	var out strings.Builder
	out.Grow(len(data))
	for _, value := range data {
		if value < 0x80 {
			_ = out.WriteByte(value)
			continue
		}
		out.WriteRune(decodeANSIUnit(value))
	}
	return out.String()
}

func decodeANSIUnit(value byte) rune {
	if value < 0x80 || value >= 0xa0 {
		return rune(value)
	}
	if r, ok := cp1252Upper[value]; ok {
		return r
	}
	return utf8.RuneError
}

func decodeANSIWithUnits(data []byte) (string, []uint16) {
	units := make([]uint16, len(data))
	ascii := true
	var out strings.Builder
	for i, value := range data {
		if value < 0x80 {
			units[i] = uint16(value)
			if !ascii {
				out.WriteByte(value)
			}
			continue
		}
		if ascii {
			out.Grow(len(data))
			_, _ = out.Write(data[:i])
			ascii = false
		}
		units[i] = uint16(decodeANSIUnit(value))
		out.WriteRune(rune(units[i]))
	}
	if ascii {
		return string(data), units
	}
	return out.String(), units
}

// CountedText reads a word-counted run of characters.
//
// This is the archive's other string form: a plain count followed by the
// characters, with none of the escapes Text decodes. The count is a field of
// the record rather than part of the string, and a reader that mistakes one
// form for the other loses the position rather than just the value.
//
// The characters are stored at the archive's character width, which is not in
// the stream, so the count is in characters and the cursor's mode says how many
// bytes each one costs.
func (c *Cursor) CountedText() string {
	value, _, _ := c.CountedTextAt()
	return value
}

// CountedTextAt returns the decoded string and its full count-plus-body byte
// range, even when the string is empty.
func (c *Cursor) CountedTextAt() (value string, start, end int) {
	if c.err != nil {
		return "", 0, 0
	}
	start = c.At()
	value = c.readCountedText()
	if c.err != nil {
		return "", 0, 0
	}
	return value, start, c.At()
}

func (c *Cursor) readCountedText() string {
	count := c.I32()
	if c.err != nil {
		return ""
	}
	if count < 0 || int64(count)*int64(c.width.bytesPerChar()) > int64(c.Remaining()) {
		c.err = ErrMismatch
		return ""
	}
	return c.RawText(int(count))
}

// CountedTextUnits reads the same field as CountedText and also returns its
// UTF-16 code units. The extra result is for text bodies whose control track is
// indexed in that domain; other counted strings should keep using CountedText
// so they do not pay for a representation they do not need.
func (c *Cursor) CountedTextUnits() (string, []uint16) {
	count := c.I32()
	if c.err != nil {
		return "", nil
	}
	if count < 0 || int64(count)*int64(c.width.bytesPerChar()) > int64(c.Remaining()) {
		c.err = ErrMismatch
		return "", nil
	}
	body := c.take(int(count) * c.width.bytesPerChar())
	if body == nil {
		return "", nil
	}
	if c.width == NarrowChars {
		return decodeANSIWithUnits(body)
	}
	units, ok := decodeUTF16Units(body)
	if !ok {
		c.err = ErrEncoding
		return "", nil
	}
	return string(utf16.Decode(units)), units
}

// RawText reads count characters with no length prefix, at the cursor's
// character width. Some records store their length in a separate earlier field
// and then store the characters directly; a hyperlink destination is the
// clearest case.
func (c *Cursor) RawText(count int) string {
	if c.width == NarrowChars {
		return c.NarrowText(count)
	}
	body := c.take(count * 2)
	if body == nil {
		return ""
	}
	value, ok := DecodeUTF16(body)
	if !ok {
		c.err = ErrEncoding
		return ""
	}
	return value
}

// Expect reads a word and fails unless it equals want. It is for structural
// constants such as record markers and typed trailers, never for a field whose
// value the payload is supposed to carry.
func (c *Cursor) Expect(want uint32) {
	if got := c.U32(); c.err == nil && got != want {
		c.err = ErrMismatch
	}
}

// DecodeUTF16 decodes little-endian UTF-16 bytes. It rejects an odd length and
// any unpaired surrogate rather than substituting a replacement character, so
// a misread slice cannot surface as text. A literal U+FFFD in the payload is
// still valid text and is preserved.
func DecodeUTF16(data []byte) (string, bool) {
	units, ok := decodeUTF16Units(data)
	if !ok {
		return "", false
	}
	return string(utf16.Decode(units)), true
}

func decodeUTF16Units(data []byte) ([]uint16, bool) {
	if len(data)%2 != 0 {
		return nil, false
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	for i := 0; i < len(units); i++ {
		switch {
		case 0xd800 <= units[i] && units[i] <= 0xdbff:
			if i+1 >= len(units) || units[i+1] < 0xdc00 || units[i+1] > 0xdfff {
				return nil, false
			}
			i++
		case 0xdc00 <= units[i] && units[i] <= 0xdfff:
			return nil, false
		}
	}
	return units, true
}
