package payload

import "fmt"

// Object framing.
//
// Every value in a CONTENT column is an archive object, and objects nest. The
// shape is:
//
//	Object := version:i32  <plain fields>  Block*  0x42f00757
//	Block  := ordinal:i32  size:i32  body[size]
//
// The version is the first word. A block numbered n is present exactly when
// |version| >= |n|, and ordinals run consecutively from the class base plus
// two, stepping away from zero so that a negative version numbers its blocks
// downward. Because every block declares its own byte count, a reader that
// stops understanding the format can still step over the rest and finish on
// the terminator.
//
// That last property is what makes this layer worth having on its own. A
// decoder that knows nothing about a class can still bound its blocks, and a
// decoder that knows a class up to version N reads what it knows and skips the
// rest. The format supports the same partial read.

// Terminator ends an object's block list.
var Terminator uint32 = 0x42f00757

// A Version is an object's format version, read from its first word. It is
// signed, and the sign selects the direction its block ordinals run.
type Version int32

// Has reports whether the object carries the block with this ordinal.
func (v Version) Has(ordinal int32) bool { return abs32(int32(v)) >= abs32(ordinal) }

// Negative reports whether this object numbers its blocks downward.
func (v Version) Negative() bool { return v < 0 }

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// An Object tracks one object's framing while a decoder reads its fields.
//
// A decoder creates it from the class base, reads the plain fields itself, then
// either asks for each block it knows or calls End to step over all of them.
type Object struct {
	c *Cursor
	// Version is the version word read from the payload.
	Version Version
	// base is the class base; the first block ordinal is base+2.
	base int32
	// ordinal is the last block ordinal consumed.
	ordinal int32
	start   int
	// Blocks retains headers seen by Block and End in stream order when the
	// cursor opted in with EnableBlockHeaders, including skipped blocks.
	// Bodies remain in the cursor's input.
	Blocks         []BlockHeader
	EndOffset      int
	Terminated     bool
	captured       bool
	hasVersionWord bool
	tailOffset     int
	hasTail        bool
	ended          bool
}

// BlockHeader locates a block without interpreting its body. DeclaredSize is
// the stored size, which may be smaller than the body some records actually
// carry. BodyEnd is the first byte after the body span consumed by the record
// reader.
type BlockHeader struct {
	Ordinal      int32
	DeclaredSize int32
	HeaderOffset int
	BodyOffset   int
	BodyEnd      int
}

// ReadObject reads an object's version word and returns the framing state for
// the given class base. The caller reads the plain fields next.
func ReadObject(c *Cursor, base int32) *Object {
	start := c.At()
	object := ObjectAt(c, base, Version(c.I32()), start)
	object.hasVersionWord = true
	return object
}

// readObjectValue is for hot readers that need framing behavior but do not
// retain the Object pointer. Returning the value lets the compiler keep it on
// the stack instead of allocating once per nested object.
func readObjectValue(c *Cursor, base int32) Object {
	start := c.At()
	object := objectAtValue(c, base, Version(c.I32()), start)
	object.hasVersionWord = true
	return object
}

func objectAtValue(c *Cursor, base int32, version Version, start int) Object {
	obj := Object{c: c, Version: version, base: base, start: start}
	obj.ordinal = base
	if base > 0 {
		obj.ordinal = base + 1
	} else if base < 0 {
		obj.ordinal = base - 1
	} else {
		obj.ordinal = -1
	}
	return obj
}

// ObjectAt returns framing state for an object whose version the caller
// established itself.
//
// Some classes make the version word conditional on its own value: they read
// one word and treat it as the version only if it looks like one, otherwise it
// is the first field and the version is the class base. Only the caller can
// make that decision, and this lets such a class still close through the same
// block walk as any other.
func ObjectAt(c *Cursor, base int32, version Version, start int) *Object {
	obj := &Object{c: c, Version: version, base: base, start: start}
	// The counter starts one step past the base; the first Block call steps it
	// again, so the first ordinal is base+2.
	obj.ordinal = base
	if base > 0 {
		obj.ordinal = base + 1
	} else if base < 0 {
		obj.ordinal = base - 1
	} else {
		obj.ordinal = -1
	}
	return obj
}

// Start reports the payload offset of the object's version word.
func (o *Object) Start() int { return o.start }

// ReadOptionalVersion reads the leading word of a class whose version word is
// conditional on its own value, and returns the framing plus the class's first
// field.
//
// A word beyond versionBelow is the version and the field follows; anything
// else is the field itself and the version is the class base. The threshold is
// chosen per class because it does not follow the base. An object whose version
// equals its base stores no terminator, so End consumes nothing for the older
// form.
func ReadOptionalVersion(c *Cursor, base, versionBelow int32) (obj *Object, first int32) {
	start := c.At()
	word := c.I32()
	if c.Err() != nil {
		return ObjectAt(c, base, Version(base), start), 0
	}
	if word < versionBelow {
		obj := ObjectAt(c, base, Version(word), start)
		obj.hasVersionWord = true
		return obj, c.I32()
	}
	return ObjectAt(c, base, Version(base), start), word
}

// nextOrdinal advances the running counter away from zero, matching the
// archive's own step.
func (o *Object) retain() {
	if o.c.blockHeaders && !o.captured {
		o.captured = true
		o.c.objects = append(o.c.objects, o)
	}
}

func (o *Object) nextOrdinal() int32 {
	if o.ordinal > 0 {
		o.ordinal++
	} else {
		o.ordinal--
	}
	return o.ordinal
}

// Block reads the header of the next block and reports whether it is present.
//
// When the object's version predates this block, nothing is read and the
// caller skips the fields that block would have carried. When it is present,
// the ordinal and the declared size must both agree with the stream, and the
// cursor is left on the block's first body byte.
//
// wantSize is the block's fixed byte count, or SizeVariable when the record
// stores it as a variable-length block. The returned size is the declared one.
func (o *Object) Block(wantSize int32) (size int, present bool) {
	if o.c.err != nil {
		return 0, false
	}
	ordinal := o.nextOrdinal()
	if !o.Version.Has(ordinal) {
		// Roll the counter back: an absent block consumes no ordinal in the
		// stream, and the next call must ask for this same one again.
		o.ordinal = rollback(o.ordinal)
		return 0, false
	}
	o.retain()
	headerOffset := o.c.At()
	o.closeLastBlock(headerOffset)
	if got := o.c.I32(); o.c.Ok() && got != ordinal {
		o.c.reject(NativeRejection, fmt.Sprintf("block ID expected %d got %d", ordinal, got), ErrMismatch)
		return 0, false
	}
	declared := o.c.I32()
	if o.c.err != nil {
		return 0, false
	}
	if wantSize != SizeVariable && declared != wantSize {
		o.c.reject(NativeRejection, fmt.Sprintf("block %d fixed size expected %d got %d", ordinal, wantSize, declared), ErrMismatch)
		return 0, false
	}
	if declared < 0 || int64(declared) > int64(o.c.Remaining()) {
		o.c.reject(BoundedReaderSafety, fmt.Sprintf("block %d declared size %d", ordinal, declared), ErrMismatch)
		return 0, false
	}
	if o.c.blockHeaders {
		o.Blocks = append(o.Blocks, BlockHeader{Ordinal: ordinal, DeclaredSize: declared, HeaderOffset: headerOffset, BodyOffset: o.c.At(), BodyEnd: -1})
	}
	return int(declared), true
}

// BlockBody reads the header of the next block and returns the offset its body
// ends at, which is where the following block starts.
//
// It is for a decoder that reads some fields of a block and then calls
// EndBlock. It is only correct where the declared size is the content length;
// some records declare less than they store and must be read field by field to
// the end instead.
func (o *Object) BlockBody(wantSize int32) (end int, present bool) {
	size, present := o.Block(wantSize)
	if !present {
		return 0, false
	}
	return o.c.At() + size, true
}

// EndBlock positions the cursor at the end of a block opened with BlockBody.
//
// Reading past the declared end is an error because the block boundary and the
// field list disagree. Stopping short is normal for a block only partly read.
func (o *Object) EndBlock(end int) {
	if o.c.err != nil {
		return
	}
	if o.c.At() > end {
		o.c.reject(BoundedReaderSafety, "block body exceeds declared span", ErrMismatch)
		return
	}
	o.c.Seek(end)
}

// MarkTail records the start of class fields stored after the block list.
func (o *Object) MarkTail() {
	o.retain()
	o.tailOffset = o.c.At()
	o.hasTail = true
	o.closeLastBlock(o.tailOffset)
}

// SkipBlock steps over the next block without reading its body, and reports
// whether it was there.
//
// It is for a class that carries plain fields after its blocks. The reader
// walks the block list itself and then reads those fields.
func (o *Object) SkipBlock() bool {
	size, present := o.Block(SizeVariable)
	if !present {
		return false
	}
	o.c.Skip(size)
	return o.c.err == nil
}

// SizeVariable marks a block whose size the class does not fix.
const SizeVariable int32 = -1

func rollback(ordinal int32) int32 {
	if ordinal > 0 {
		return ordinal - 1
	}
	return ordinal + 1
}

// End steps over every block the decoder did not read and consumes the
// terminator.
//
// This is the whole forward-compatibility mechanism: a block stored by a newer
// version than the decoder understands is bounded by its own declared size, so
// it can be skipped without losing position. An object whose blocks are all
// known still ends here, because the terminator is part of the object.
//
// An object whose version does not exceed its class base stores no terminator
// at all and End consumes nothing. That is the format's own gate: a record at
// the base version carries no framing, and every framed version lies past it.
func (o *Object) closeLastBlock(end int) {
	if !o.c.blockHeaders || len(o.Blocks) == 0 {
		return
	}
	last := &o.Blocks[len(o.Blocks)-1]
	if last.BodyEnd < 0 {
		last.BodyEnd = end
	}
}

func (o *Object) End() bool {
	if o.c.err == nil {
		o.retain()
	}
	if abs32(o.base) >= abs32(int32(o.Version)) {
		if o.c.err == nil {
			o.closeLastBlock(o.c.At())
			o.EndOffset = o.c.At()
			o.ended = true
		}
		return o.c.err == nil
	}
	for o.c.err == nil {
		head := o.c.Peek(4)
		if head == nil {
			o.c.Fail(ErrShort)
			return false
		}
		if leUint32(head) == Terminator {
			o.closeLastBlock(o.c.At())
			o.Terminated = true
			o.c.Skip(4)
			o.EndOffset = o.c.At()
			o.ended = o.c.err == nil
			return o.c.err == nil
		}
		ordinal := o.nextOrdinal()
		if !o.Version.Has(ordinal) {
			o.c.reject(NativeRejection, "active object END", ErrMismatch)
			return false
		}
		headerOffset := o.c.At()
		o.closeLastBlock(headerOffset)
		if got := o.c.I32(); o.c.Ok() && got != ordinal {
			o.c.reject(NativeRejection, fmt.Sprintf("block ID expected %d got %d", ordinal, got), ErrMismatch)
			return false
		}
		size := o.c.I32()
		if o.c.err != nil {
			return false
		}
		if size < 0 || int64(size) > int64(o.c.Remaining()) {
			o.c.reject(BoundedReaderSafety, fmt.Sprintf("block %d declared size %d", ordinal, size), ErrMismatch)
			return false
		}
		if o.c.blockHeaders {
			o.Blocks = append(o.Blocks, BlockHeader{Ordinal: ordinal, DeclaredSize: size, HeaderOffset: headerOffset, BodyOffset: o.c.At(), BodyEnd: -1})
		}
		o.c.Skip(int(size))
		o.closeLastBlock(o.c.At())
	}
	return false
}

// AtTerminator reports whether the cursor sits on an object terminator.
func (c *Cursor) AtTerminator() bool {
	head := c.Peek(4)
	return head != nil && leUint32(head) == Terminator
}

func leUint32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
