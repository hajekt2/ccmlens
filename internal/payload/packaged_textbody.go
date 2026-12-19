package payload

import "strconv"

// The packaged text box: a text body, the embedded-object wrapper around it,
// and the small text-box tail.
//
// A packaged text box stores the base object, a whole text body through the
// embedded-object slot, and the text-box derived tail. So the record between
// the base class and the derived tail is a whole text body plus the wrapper
// around its embedded objects, and a decode that goes straight from base to
// tail is a text box out of step.
//
// The text body uses the same stored layout class_textbody.go already
// reads, and the packaged stream differs from the design-repository one in
// exactly one place: a revision note's two words are behind the archive's
// wide-string flag as well as their version gates, so a narrow package stores
// neither. That gate is the archive's, so the reader applies it from the
// cursor's character width instead of a second copy of the class.

// The embedded-object states stored, one per text-body slot.
//
// Only the state decides what follows, and the four values are not four
// alternatives to one record. State zero is the whole record; every other state
// stores a ComposedRecord first and then its own object, and every other state also
// carries the two trailing content flags that state zero does not.
//
// This reader reads state zero and the ComposedRecord state; states 2 and 0x40
// stop with a named boundary.
const (
	// textRecordSlotStateObject is the slot object alone: the form that carries no
	// ComposedRecord and no trailing flags.
	//
	// State-zero slots store the ordinary packaged base.
	textRecordSlotStateObject int32 = 0
	// textRecordSlotStateComposedRecord stops at the ComposedRecord: no object follows it.
	textRecordSlotStateComposedRecord int32 = 1
	// textRecordSlotStateBase stores the ComposedRecord, then the base class alone, and
	// then a second record at the second slot. The reader does not read that
	// second record, so this state stops with a named boundary.
	textRecordSlotStateBase int32 = 2
	// textRecordSlotStateDirect stores the ComposedRecord and then the slot object's own
	// record, in the same packaged base form a direct package component uses.
	textRecordSlotStateDirect int32 = 0x40
)

// packagedSlotFrame is the one object type an embedded slot reaches that a
// direct package component child does not, so it has no PackagedType constant
// of its own. textFrameRecordVersion is the literal its derived record stores.
const (
	packagedSlotFrame      int32 = 8
	textFrameRecordVersion int32 = -102
)

// A PackagedTextObject is one text-body record together with the embedded
// objects stored after it.
type PackagedTextObject struct {
	// Text is the record itself.
	Text TextRecord
	// WrapperPresent reports the presence word stored when the slot count is not
	// zero.
	WrapperPresent int32
	// SlotStates are the per-slot state words, in stored order.
	SlotStates []int32
	// Embedded are the text objects the slots reach, flattened in stored
	// order. Text itself is not in this list.
	Embedded []*TextRecord
	// Stopped names the structure the reader could not cross.
	Stopped string
}

// A PackagedTextBox is one whole packaged text box: the base class's text
// object and the derived tail after it.
type PackagedTextBox struct {
	PackagedTextObject
	// PointCount and PointCapacity are the two half words the tail opens with,
	// and Points the pairs behind the count.
	PointCount, PointCapacity int
	Points                    [][2]int32
	// WrapAroundCode, PolyTextFlag and DocxPartCode are the three words the tail ends with.
	WrapAroundCode, PolyTextFlag, DocxPartCode int32
}

// ReadPackagedTextObject reads a text-body record and the embedded-object
// wrapper around it.
func ReadPackagedTextObject(c *Cursor) PackagedTextObject {
	return readPackagedTextObject(c, false)
}

func readPackagedTextObjectForTable(c *Cursor) PackagedTextObject {
	return readPackagedTextObject(c, true)
}

func readPackagedTextObject(c *Cursor, rejectUnsupportedTableParts bool) PackagedTextObject {
	var out PackagedTextObject
	if rejectUnsupportedTableParts && c.PeekI32() != TextRecordVersion {
		version := c.PeekI32()
		c.FailWith(ErrVersion, "a packaged text body at version "+strconv.Itoa(int(version))+", not the composed version 113")
		out.Stopped = "a packaged text body at version " + strconv.Itoa(int(version)) +
			", not the composed version 113"
		return out
	}
	out.Text = ReadTextRecord(c)
	if c.Err() != nil {
		out.Stopped = out.Text.Stopped
		if out.Stopped == "" {
			out.Stopped = "the packaged text object"
		}
		return out
	}
	if rejectUnsupportedTableParts && int32(out.Text.Version) != TextRecordVersion {
		c.FailWith(ErrVersion, "a packaged text body at version "+strconv.Itoa(int(out.Text.Version))+", not the composed version 113")
		out.Stopped = "a packaged text body at version " + strconv.Itoa(int(out.Text.Version)) +
			", not the composed version 113"
		return out
	}
	if rejectUnsupportedTableParts {
		for _, note := range out.Text.Accessibility.Notes {
			if note.Props != nil && int32(note.Props.Version) != 125 {
				c.FailWith(ErrVersion, "packaged editable-properties version "+strconv.Itoa(int(note.Props.Version))+" is not the supported 125")
				out.Stopped = "a packaged editable-properties version " + strconv.Itoa(int(note.Props.Version)) +
					" is not the supported 125"
				return out
			}
		}
		for _, props := range out.Text.Accessibility.LiveControlProperties {
			if int32(props.Version) != 125 {
				c.FailWith(ErrVersion, "packaged editable-properties version "+strconv.Itoa(int(props.Version))+" is not the supported 125")
				out.Stopped = "a packaged editable-properties version " + strconv.Itoa(int(props.Version)) +
					" is not the supported 125"
				return out
			}
		}
	}
	slots := out.Text.Accessibility.Slots
	if len(slots) == 0 {
		// The wrapper exists only when the slot count is not zero: the test and the presence word follow each other.
		return out
	}
	out.WrapperPresent = c.I32()
	if c.Err() != nil {
		out.Stopped = "the packaged text object's embedded-object presence word"
		return out
	}
	if out.WrapperPresent != 0 && out.WrapperPresent != 1 {
		c.Fail(ErrMismatch)
		out.Stopped = "an embedded-object presence word that is neither present nor absent"
		return out
	}
	if out.WrapperPresent == 0 {
		return out
	}
	for _, slot := range slots {
		state := c.I32()
		if c.Err() != nil {
			out.Stopped = "an embedded-object state word"
			return out
		}
		out.SlotStates = append(out.SlotStates, state)
		if state == textRecordSlotStateObject {
			// The zero state is the object alone: no ComposedRecord before it and neither
			// content flag after it.
			embedded := readPackagedSlotObject(c, slot.Words[0], rejectUnsupportedTableParts)
			out.Embedded = append(out.Embedded, embedded.texts...)
			if c.Err() != nil {
				out.Stopped = embedded.stopped
				if out.Stopped == "" {
					out.Stopped = "an embedded drawing object of a packaged text object"
				}
				return out
			}
			continue
		}
		if state != textRecordSlotStateComposedRecord && state != textRecordSlotStateBase &&
			state != textRecordSlotStateDirect {
			c.Fail(ErrMismatch)
			out.Stopped = "an embedded-object state word this build does not read: " +
				strconv.Itoa(int(state))
			return out
		}
		// Every non-zero state opens with a ComposedRecord.
		var list ComposedRecord
		if rejectUnsupportedTableParts {
			list = ReadComposedRecordForTable(c)
		} else {
			list = ReadComposedRecord(c)
		}
		out.Embedded = append(out.Embedded, list.Texts...)
		if c.Err() != nil {
			out.Stopped = list.Stopped
			if out.Stopped == "" {
				out.Stopped = "an embedded drawing list of a packaged text object"
			}
			return out
		}
		switch state {
		case textRecordSlotStateDirect:
			embedded := readPackagedSlotObject(c, slot.Words[0], rejectUnsupportedTableParts)
			out.Embedded = append(out.Embedded, embedded.texts...)
			if c.Err() != nil {
				out.Stopped = embedded.stopped
				if out.Stopped == "" {
					out.Stopped = "an embedded drawing object of a packaged text object"
				}
				return out
			}
		case textRecordSlotStateBase:
			c.Fail(ErrMismatch)
			out.Stopped = boundaryPackagedTextEmbedded
			return out
		}
		// Every non-zero state then carries the logical-content flag and the
		// DOCX-content flag. Both admit the same record: a packaged logical object.
		// The two differ in what their contents represent, not in their stored
		// shape.
		for _, arm := range [...]string{"logical-content object",
			"DOCX-content object"} {
			if c.U32() == 0 {
				continue
			}
			logical := ReadPackagedLogicalObject(c)
			if c.Err() != nil {
				out.Stopped = logical.Stopped
				if out.Stopped == "" {
					out.Stopped = "an embedded slot's " + arm
				}
				return out
			}
		}
	}
	return out
}

// ReadPackagedTextBox reads a whole packaged text box: the text object and the
// text-box tail after it.
//
// The tail in a package is a count and a capacity, that many eight-byte
// entries, and three words; the second list is not stored.
func ReadPackagedTextBox(c *Cursor) PackagedTextBox {
	return readPackagedTextBox(c, false)
}

func readPackagedTextBox(c *Cursor, rejectUnsupportedTableParts bool) PackagedTextBox {
	var box PackagedTextBox
	if rejectUnsupportedTableParts {
		box.PackagedTextObject = readPackagedTextObjectForTable(c)
	} else {
		box.PackagedTextObject = ReadPackagedTextObject(c)
	}
	if c.Err() != nil {
		return box
	}
	box.PointCount = int(c.U16())
	box.PointCapacity = int(c.U16())
	if c.Err() != nil {
		box.Stopped = "the packaged text box's tail counts"
		return box
	}
	if box.PointCount*8 > c.Remaining() {
		c.Fail(ErrMismatch)
		box.Stopped = "a packaged text box tail count the payload cannot hold"
		return box
	}
	for i := 0; i < box.PointCount && c.Ok(); i++ {
		box.Points = append(box.Points, [2]int32{c.I32(), c.I32()})
	}
	box.WrapAroundCode = c.I32()
	box.PolyTextFlag = c.I32()
	box.DocxPartCode = c.I32()
	if c.Err() != nil && box.Stopped == "" {
		box.Stopped = "the packaged text box's tail"
	}
	return box
}

// packagedSlotResult is what one embedded slot object contributed.
type packagedSlotResult struct {
	texts   []*TextRecord
	stopped string
}

// readPackagedSlotObject reads one embedded drawing object: its base class in
// the packaged form, then the derived class its type selects.
//
// Three types are read. Any other type is reported by its number rather than
// approximated, because the slot's leading word establishes the class and not
// its layout.
func readPackagedSlotObject(c *Cursor, objectType int32, rejectUnsupportedTableParts bool) packagedSlotResult {
	var out packagedSlotResult
	base := ReadPackagedDrawingObject(c)
	if c.Err() != nil {
		out.stopped = base.Stopped
		return out
	}
	version := int32(base.Version)
	switch objectType {
	case PackagedTypeImage:
		readPackagedSlotImage(c, version, &out)
	case packagedSlotFrame:
		readPackagedTextFrameTail(c, version, &out)
	case PackagedTypeTable:
		table := ReadPackagedTableRecord(c, version)
		out.texts = append(out.texts, table.Texts...)
		out.stopped = table.Stopped
	case PackagedTypeTextBox:
		box := readPackagedTextBox(c, rejectUnsupportedTableParts)
		out.texts = append(out.texts, &box.Text)
		out.texts = append(out.texts, box.Embedded...)
		out.stopped = box.Stopped
	case 38, 39, 40, 41:
		readPackagedButtonRecord(c, &out, objectType)
	default:
		c.Fail(ErrMismatch)
		out.stopped = "an embedded drawing object of type " + strconv.Itoa(int(objectType)) +
			", whose packaged derived class is not implemented"
	}
	return out
}

// readPackagedButtonRecord reads the packaged button derived record. The three
// optional nested drawing objects are accepted only when their presence words
// are zero.
func readPackagedButtonRecord(c *Cursor, out *packagedSlotResult, objectType int32) {
	what := "a packaged button of type " + strconv.Itoa(int(objectType))
	if version := c.I32(); version != 5 {
		c.FailWith(ErrVersion, what+" version "+strconv.Itoa(int(version))+" is not the supported 5")
		out.stopped = c.Stop()
		return
	}
	c.Text() // caption
	c.I32()
	c.I32() // variable OI
	c.Text()
	kind := c.I32()
	c.I32()
	c.Text()
	if kind == 2 {
		for _, label := range []string{"first nested-object word", "second nested-object word", "third nested-object word"} {
			if c.U32() != 0 {
				c.Fail(ErrMismatch)
				out.stopped = what + " " + label + ": " + boundaryPackagedTextNested
				return
			}
		}
	}
	for range 4 {
		c.I32()
	}
	c.Text()
	for range 8 {
		c.I32()
	}
}

// readPackagedTextFrameTail reads the packaged text-frame derived record for a
// slot: a version word, three scalars, one version-gated skipped word and
// the terminator.
func readPackagedTextFrameTail(c *Cursor, baseVersion int32, out *packagedSlotResult) {
	if version := c.I32(); version != textFrameRecordVersion {
		c.FailWith(ErrVersion, "an embedded text frame past the version this build reads, -102")
		out.stopped = "an embedded text frame at a version other than the supported -102"
		return
	}
	c.Skip(3 * 4)
	if baseVersion < textFrameRecordSpaceUseBelow {
		c.Skip(4)
	}
	if c.U32() != Terminator {
		c.Fail(ErrMismatch)
		out.stopped = "an embedded text frame's terminator"
	}
}

// textFrameRecordSpaceUseBelow is the base-class version below which the frame
// carries one skipped word.
const textFrameRecordSpaceUseBelow int32 = -83
