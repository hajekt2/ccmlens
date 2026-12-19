package payload

// Reading a whole component payload.
//
// A COMPONENT row is one archive object: the drawing-object base class, then
// the derived class the component type selects, then that class's terminator.
// The derived class is chosen by the row's COMPTYPE and not by anything in the
// payload, which is why the type has to be passed in.
//
// Because the derived class stores the terminator, a correct read consumes the
// payload exactly. That is the only check this package needs: both halves have
// to be right to land on the last byte. ReadComponent reports the offset it
// reached so a caller can apply it.

// A Component is one decoded COMPONENT or LIBRARYCOMPONENT payload.
//
// Exactly one of the derived fields is set, and only when this package can
// read that component type. Stopped names what it could not read, so a caller
// can tell an unsupported shape from bytes that disagreed.
type Component struct {
	// Type is the COMPTYPE the payload was read as.
	Type int32
	// Header is the drawing-object base class, always read.
	Header DrawingObjectHeader

	// Reference is the derived class of a library-component reference,
	// COMPTYPE 19.
	Reference *ReferenceRecord
	// Button is the derived class of a live control, COMPTYPE 38, 39 and 40.
	Button *ButtonRecord
	// Table is the derived class of a table, COMPTYPE 5.
	Table *TableRecord
	// Group is the derived class of a COMPTYPE 12 component: a counted list of
	// the component identifiers it holds.
	Group *GroupRecord
	// Poly is the derived class of a shape, COMPTYPE 2.
	Poly *PolygonRecord
	// TextFrame is the derived class of a text frame, COMPTYPE 8.
	TextFrame *TextFrameRecord
	// Image is the derived class of an image, COMPTYPE 6.
	Image *ImageRecord
	// Barcode is the derived class of a barcode, COMPTYPE 13.
	Barcode *BarcodeRecord
	// Container is the derived class of a container, COMPTYPE 43.
	Container *ContainerRecord
	// Groups are the members a COMPTYPE 37 payload is made of.
	Groups []GroupMember
	// Text is the text body a COMPTYPE 15 payload consists of and a COMPTYPE 14
	// payload carries as its derived section. A type 15 payload is not a drawing
	// object at all, so Header is zero for it.
	Text *TextRecord
	// TextBox is the derived class a COMPTYPE 14 payload ends with, after the
	// text object.
	TextBox *TextBoxRecord

	// Complete reports that the base class, the derived class and the
	// terminator were all read and nothing was left over.
	Complete bool
	// Stopped names the record the reader could not cross, empty when the
	// payload was read whole.
	Stopped string
	// End is the offset the reader reached.
	End int
}

// derivedReaders maps a component type to the reader for its derived class.
//
// A type absent from this table has no derived reader, and ReadComponent
// reports it as not read.
var derivedReaders = map[int32]func(*Cursor, *Component){
	ComponentTypeReference: func(c *Cursor, out *Component) {
		r := ReadReferenceRecord(c, int32(out.Header.Version))
		out.Reference = &r
		out.End = r.End
	},
	ComponentTypeShape:  readPolygonRecordInto,
	ComponentTypeShape2: readPolygonRecordInto,
	ComponentTypeTable: func(c *Cursor, out *Component) {
		t := ReadTableRecord(c, int32(out.Header.Version))
		out.Table = &t
		out.End = t.End
		out.Stopped = t.Stopped
	},
	ComponentTypeTextFlow: func(c *Cursor, out *Component) {
		t := ReadTextRecord(c)
		out.Text = &t
		out.End = t.End
		out.Stopped = t.Stopped
		if c.Err() != nil {
			return
		}
		// The derived class after the text object. It follows the text-body
		// record layout and then stores two counted point lists and three words -
		// five words in total when both lists are empty.
		box := ReadTextBoxRecord(c, int32(out.Header.Version))
		out.TextBox = &box
		out.End = box.End
	},
	ComponentTypeContainer: func(c *Cursor, out *Component) {
		d := ReadContainerRecord(c, int32(out.Header.Version))
		out.Container = &d
		out.End = d.End
		out.Stopped = d.Stopped
	},
	ComponentTypeIdList: func(c *Cursor, out *Component) {
		g := ReadGroupRecord(c)
		out.Group = &g
		out.End = g.End
	},
	ComponentTypeBarcode: func(c *Cursor, out *Component) {
		b := ReadBarcodeRecord(c)
		out.Barcode = &b
		out.End = b.End
	},
	ComponentTypeImage: func(c *Cursor, out *Component) {
		i := ReadImageRecord(c, int32(out.Header.Version))
		out.Image = &i
		out.End = i.End
		out.Stopped = i.Stopped
	},
	ComponentTypeTextFrame: func(c *Cursor, out *Component) {
		f := ReadTextFrameRecord(c, int32(out.Header.Version))
		out.TextFrame = &f
		out.End = f.End
	},
	ComponentTypeCheckBox:    readButtonRecordInto,
	ComponentTypeButton:      readButtonRecordInto,
	ComponentTypeRadioButton: readButtonRecordInto,
}

func readPolygonRecordInto(c *Cursor, out *Component) {
	p := ReadPolygonRecord(c, int32(out.Header.Version))
	out.Poly = &p
	out.End = p.End
}

func readButtonRecordInto(c *Cursor, out *Component) {
	b := ReadButtonRecord(c)
	out.Button = &b
	out.End = b.End
}

// standaloneReaders maps a component type whose payload is a whole class of its
// own rather than a drawing-object base and a derived section.
//
// A paragraph is the only one: COMPTYPE 15 is a bare text body, which is
// why its payload leads with 113 rather than with the drawing-object version
// -184.
var standaloneReaders = map[int32]func(*Cursor, *Component){
	ComponentTypeGroup: readGroupBlob,
	ComponentTypeParagraph: func(c *Cursor, out *Component) {
		text := ReadTextRecord(c)
		out.Text = &text
		out.End = text.End
		out.Stopped = text.Stopped
	},
}

// The component types this package reads. The numbering is COMPTYPE, the same
// discriminator the repository tables carry.
const (
	ComponentTypeTable int32 = 5
	ComponentTypeShape int32 = 2
	// ComponentTypeShape2 is the same class as COMPTYPE 2, read by PolygonRecord:
	// the kind, the count and the half word beside it, two point lists, the
	// bounding box, five words and the version idiom at the end.
	ComponentTypeShape2 int32 = 20
	// ComponentTypeParagraph is a bare text body rather than a drawing object, so
	// it is registered in standaloneReaders rather than in derivedReaders.
	ComponentTypeParagraph int32 = 15
	// ComponentTypeTextFlow is a drawing object whose derived section is a text
	// body. Its derived word is 113, the same version a paragraph payload leads
	// with: the two are the same class stored in two different ways.
	ComponentTypeTextFlow int32 = 14
	// ComponentTypeTextFrame is TextFrameRecord: a type 8 derived section is a
	// framed object of 24 bytes.
	ComponentTypeTextFrame int32 = 8
	// ComponentTypeImage is an image. Its payload holds a reference to the image
	// or the embedded bitmap itself.
	ComponentTypeImage int32 = 6
	// ComponentTypeBarcode is a barcode.
	ComponentTypeBarcode int32 = 13
	// ComponentTypeIdList is GroupRecord, whose derived section is a counted list of
	// component identifiers. It is COMPTYPE 12, not the COMPTYPE 37 group.
	ComponentTypeIdList int32 = 12
	// ComponentTypeGroup is a family of its own: a type 37 payload leads with -1
	// rather than the drawing-object version -184, and GroupRecord's derived reader
	// is not what reads it. See readGroupBlob.
	ComponentTypeGroup int32 = 37
	// ComponentTypeContainer is ContainerRecord and is registered in
	// derivedReaders. Its child tuple stores a contained reference,
	// contained-object properties and an optional drawing-object reference, not the
	// referenced component's whole payload. The whole component's class is
	// selected from COMPONENT.COMPTYPE.
	ComponentTypeContainer   int32 = 43
	ComponentTypeCheckBox    int32 = 38
	ComponentTypeButton      int32 = 39
	ComponentTypeRadioButton int32 = 40
	ComponentTypeReference   int32 = 19
)

// ReadComponent reads one component payload whole.
//
// It reads the base class, then the derived class for the type, and reports
// whether the two together consumed the payload. A payload whose type has no
// reader still returns its header; Complete is false and Stopped says so.
func ReadComponent(data []byte, componentType int32) Component {
	return readComponent(New(data), data, componentType)
}

func readComponent(c *Cursor, data []byte, componentType int32) Component {
	return readComponentWithGroupRemainder(c, data, componentType, false)
}

func readComponentWithGroupRemainder(c *Cursor, data []byte, componentType int32, retainGroupRemainder bool) Component {
	out := Component{Type: componentType}
	if len(data) < 4 {
		c.FailWith(ErrShort, "component version word")
		out.Stopped = c.Stop()
		out.End = c.At()
		return out
	}

	// A payload is not always a drawing object, and the leading word says which
	// family it is. Reading a non-drawing-object payload as one would produce a
	// plausible header out of unrelated bytes, which is worse than declining.
	//
	// The test is "at or past the base" rather than equality so that a payload
	// stored at a newer version reaches the version ceiling. The two other
	// families lead with -1 and 113 and neither is caught by it, while a drawing
	// object at -185 would otherwise be turned away as a family this package does
	// not read; the version ceiling instead reports -185 as past the supported
	// -184.
	if int32(leUint32(data)) > DrawingObjectBase {
		read, ok := standaloneReaders[componentType]
		if !ok {
			out.Stopped = "payload family not implemented"
			return out
		}
		if retainGroupRemainder && componentType == ComponentTypeGroup {
			readGroupBlobForFraming(c, &out)
		} else {
			read(c, &out)
		}
		return finishComponent(c, &out, len(data))
	}

	out.Header = ReadDrawingObjectHeader(c)
	if !out.Header.BaseComplete {
		out.Stopped = c.Stop()
		if out.Stopped == "" {
			out.Stopped = out.Header.Stopped
		}
		if out.Stopped == "" {
			out.Stopped = "base class"
		}
		out.End = c.At()
		return out
	}
	out.End = out.Header.AfterBase

	read, ok := derivedReaders[componentType]
	if !ok {
		out.Stopped = "derived class not implemented"
		return out
	}
	c.Seek(out.Header.AfterBase)
	read(c, &out)
	return finishComponent(c, &out, len(data))
}

// finishComponent settles whether a reader consumed the payload exactly.
func finishComponent(c *Cursor, out *Component, size int) Component {
	switch {
	case c.Err() != nil:
		// A named stop from the cursor wins over whatever the reader was in
		// the middle of. A version ceiling is the case that matters: the class
		// and the version it carried are the whole finding, and "derived class"
		// or "table cell" would bury it.
		if stop := c.Stop(); stop != "" {
			out.Stopped = stop
		} else if out.Stopped == "" {
			out.Stopped = "derived class"
		}
		out.End = c.At()
	case out.End != size:
		out.Stopped = "the reader did not reach the end of the payload"
	default:
		out.Stopped = ""
		out.Complete = true
	}
	return *out
}

// ReadsComponentType reports whether this package has a reader for a component
// type, either as a derived class or as a class of its own.
func ReadsComponentType(componentType int32) bool {
	if _, ok := derivedReaders[componentType]; ok {
		return true
	}
	_, ok := standaloneReaders[componentType]
	return ok
}

// GroupMarker is the word a COMPTYPE 37 payload opens with, once, before the
// members.
const (
	GroupMarker       int32 = -1
	groupTrailerWords       = 1
	groupHeaderBytes        = 8
)

// A GroupMember is one component of a group, with the byte count that precedes
// it.
type GroupMember struct {
	// Length is the byte count, which is exactly what the member consumes.
	Length        int32
	trailingStart int
	trailingEnd   int
	// Header is the member's own drawing-object base class, which carries its
	// reference name, its ref-id and its rectangle.
	//
	// It is per member because a group has no base class of its own: the payload
	// leads with -1 rather than -184, and the only headers in it belong to the
	// members. Keeping them here rather than in Component.Header is what stops the
	// last member's identity being reported as the group's.
	Header DrawingObjectHeader
	// Text is the member, a text flow: the word after its base class is 113, the
	// text-body version.
	Text TextRecord
}

// readGroupBlob reads a COMPTYPE 37 payload.
//
// A group is not a drawing object and does not lead with the drawing-object
// version -184. It leads with -1 and a byte count, and what follows is a whole
// component of the same shape a COMPTYPE 14 payload has - the base class, a
// text body, and the five words a text flow ends with. The member length bounds
// that sequence and any raw remainder after it.
//
// Component.Header stays empty for a group, and that is the point. Each
// member's base class goes to the member, because a group has no identity of
// its own to put there.
func readGroupBlob(c *Cursor, out *Component) {
	readGroupBlobWithRemainder(c, out, false)
}

func readGroupBlobForFraming(c *Cursor, out *Component) {
	readGroupBlobWithRemainder(c, out, true)
}

func readGroupBlobWithRemainder(c *Cursor, out *Component, retainRemainder bool) {
	if c.I32() != GroupMarker {
		out.Stopped = "a group payload that does not lead with the marker"
		c.Fail(ErrMismatch)
		return
	}
	// Reading the next length even at EOF requires the zero-length end marker.
	// Ending exactly after a member is truncation, not a complete group.
	for c.Ok() {
		member := GroupMember{Length: c.I32()}
		if c.Err() != nil {
			return
		}
		if member.Length == 0 {
			// The list ends on a zero length, which is the last four bytes of
			// every group payload.
			break
		}
		if member.Length < 0 || int64(member.Length) > int64(c.Remaining()) {
			out.Stopped = "a group member length the payload cannot hold"
			c.Fail(ErrMismatch)
			return
		}
		start := c.At()
		end := start + int(member.Length)

		header := ReadDrawingObjectHeader(c)
		if !header.BaseComplete {
			out.Stopped = header.Stopped
			if out.Stopped == "" {
				out.Stopped = "the base class of a group member"
			}
			return
		}
		member.Header = header
		c.Seek(header.AfterBase)

		if c.PeekI32() != TextRecordVersion {
			out.Stopped = "a group member that is not a text flow"
			c.Fail(ErrMismatch)
			return
		}
		text := ReadTextRecord(c)
		if c.Err() != nil {
			out.Stopped = text.Stopped
			return
		}
		ReadTextBoxRecord(c, int32(header.Version))
		if c.Err() != nil {
			return
		}
		if c.At() > end || (c.At() < end && !retainRemainder) {
			out.Stopped = "a group member that did not fill its declared length"
			c.Fail(ErrMismatch)
			return
		}
		if c.At() < end {
			member.trailingStart = c.At()
			member.trailingEnd = end
			c.Skip(end - c.At())
		}
		member.Text = text
		out.Groups = append(out.Groups, member)
		out.Text = &out.Groups[len(out.Groups)-1].Text
	}
	if c.Err() == nil {
		out.End = c.At()
	}
}
