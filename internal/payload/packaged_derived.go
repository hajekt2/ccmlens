package payload

import "strconv"

// The packaged derived drawing-object classes.
//
// Each derived record stores the packaged form of its base class, so a derived
// class has a packaged form for the same reason the base does. Four of the
// seven direct package records store the same field sequence either way and
// are read through the design-side readers; three do not and are stated
// here.
//
// The frame, the barcode and the container are the first group. The frame
// stores a word, the marker 0x075bcd15, mode 3 and a presence word, and ends
// with no terminator when the presence word is zero. The barcode and container
// store the sequences class_barcode.go and class_container.go already read.
// The image and the polygon are the second group, and both differ from the
// design form in ways a design-form reader would misread. The packaged image stores a
// bitmap placeholder rather than the bitmap and then a long fixed run with none
// of the design form's version gates; the packaged polygon skips its second
// point list and bounding rectangle entirely.
//
// The table is the third case. Its cells store the packaged text-object record
// before the cell's own derived tail.

// The direct drawing-object types the packaged wrapper stores. The numbering is
// the same discriminator as COMPONENT.COMPTYPE.
const (
	PackagedTypePoly      int32 = 2
	PackagedTypeTable     int32 = 5
	PackagedTypeImage     int32 = 6
	PackagedTypeFrame     int32 = 10
	PackagedTypeBarcode   int32 = 13
	PackagedTypeTextBox   int32 = 14
	PackagedTypeContainer int32 = 43
)

// Structural constants of the packaged frame and polygon.
const (
	// packagedFrameMarker and packagedFrameMode are the two literals the packaged
	// frame stores.
	packagedFrameMarker uint32 = 0x075BCD15
	packagedFrameMode   int32  = 3
	// packagedPolyVersion is the literal the packaged polygon stores before its last field rather than after it.
	packagedPolyVersion int32 = -102
	// packagedEmbeddedBitmapVersion is the version stored with the nested bitmap in the
	// packaged image.
	packagedEmbeddedBitmapVersion int32 = -184
)

// A PackagedDerived is the derived half of one packaged drawing object.
//
// Only the members a consumer can use are kept; the rest of each class is
// crossed field by field so the record ends where the stored record ends.
type PackagedDerived struct {
	// ObjectType is the object type the enclosing child declared.
	ObjectType int32
	// Container, Barcode and TextBox are the decoded records for the three
	// types that carry one. The others are crossed without a projection.
	Container *ContainerRecord
	Barcode   *BarcodeRecord
	TextBox   *PackagedTextBox
	Table     *PackagedTableRecord
	// Image is the picture's stored name and path, which is the only part of a
	// packaged image outside its placeholder.
	ImageName, ImagePath string
	// Stopped names the structure the reader could not cross.
	Stopped string
}

// ReadPackagedDerived reads the derived half of a packaged drawing object and
// leaves the cursor on the byte after it.
//
// baseVersion is the drawing-object version, because several derived classes
// gate their own fields on it rather than on a version of their own.
func ReadPackagedDerived(c *Cursor, objectType, baseVersion int32) PackagedDerived {
	out := PackagedDerived{ObjectType: objectType}
	switch objectType {
	case PackagedTypeFrame:
		readPackagedFrame(c, &out)
	case PackagedTypeBarcode:
		barcode := ReadBarcodeRecord(c)
		out.Barcode = &barcode
		if c.Err() != nil {
			out.Stopped = "a packaged barcode"
		}
	case PackagedTypeContainer:
		container := ReadContainerRecord(c, baseVersion)
		out.Container = &container
		if c.Err() != nil {
			out.Stopped = container.Stopped
			if out.Stopped == "" {
				out.Stopped = "a packaged container"
			}
		}
	case PackagedTypeImage:
		readPackagedImage(c, &out)
	case PackagedTypePoly:
		readPackagedPoly(c, &out)
	case PackagedTypeTextBox:
		box := ReadPackagedTextBox(c)
		out.TextBox = &box
		out.Stopped = box.Stopped
	case PackagedTypeTable:
		table := ReadPackagedTableRecord(c, baseVersion)
		out.Table = &table
		out.Stopped = table.Stopped
	default:
		c.Fail(ErrMismatch)
		out.Stopped = "a drawing object of type " + strconv.Itoa(int(objectType)) +
			", whose packaged derived class is not implemented"
	}
	return out
}

// readPackagedFrame reads the packaged frame derived record.
func readPackagedFrame(c *Cursor, out *PackagedDerived) {
	c.Skip(4)
	if c.U32() != packagedFrameMarker {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged frame that does not carry the stored marker"
		return
	}
	if c.I32() != packagedFrameMode {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged frame at a mode other than the supported 3"
		return
	}
	if c.I32() != 0 {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged frame that carries a page frame, which is not implemented"
	}
}

// readPackagedPoly reads the packaged polygon derived record.
//
// The second point list and the four bounding words are stored only in the
// design form. The packaged form omits them, so the reader skips them.
func readPackagedPoly(c *Cursor, out *PackagedDerived) {
	c.Skip(4)
	points := int(c.U16())
	c.Skip(2)
	if c.Err() != nil || points*8 > c.Remaining() {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged polygon point count the payload cannot hold"
		return
	}
	c.Skip(points * 8)
	c.Skip(5 * 4) // Five stored polygon words.
	if c.I32() != packagedPolyVersion {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged polygon at a version other than the supported -102"
		return
	}
	c.Skip(4)
	if c.U32() != Terminator {
		c.Fail(ErrMismatch)
		out.Stopped = "a packaged polygon's terminator"
	}
}

// packagedImageWords is the fixed run the packaged image stores after its
// strings, and packagedImageLeadWords the three words before the element
// count.
const (
	packagedImageLeadWords = 3
	packagedImageTailWords = 20
	packagedImageMidWords  = 5
)

// readPackagedImage reads the packaged image derived record.
//
// The nested bitmap uses the packaged bitmap record. In the packaged form
// a present converted bitmap stores a zero placeholder instead of its bytes,
// which is what keeps a packaged image small; a non-zero placeholder, an
// unconverted bitmap or an image element is a body this reader does not read
// and stops the record by name.
func readPackagedImage(c *Cursor, out *PackagedDerived) {
	if c.I32() == 0 { // A zero word means the image is neither empty nor dynamic, and its bitmap follows.
		if !readPackagedEmbeddedBitmap(c, out) {
			return
		}
	}
	c.Skip(4)
	c.Text()
	c.Text()
	c.Skip(packagedImageLeadWords * 4)
	elements := c.I32()
	if c.Err() != nil {
		out.Stopped = "a packaged image's element count"
		return
	}
	if elements != 0 {
		c.Fail(ErrMismatch)
		out.Stopped = boundaryPackagedImageEntries
		return
	}
	c.Skip(4)
	out.ImageName = c.Text()
	c.Text()
	out.ImagePath = c.Text()
	c.Skip(packagedImageMidWords * 4)
	c.Skip(2) // a half word
	c.Text()
	c.Skip(packagedImageTailWords * 4)
	if c.Err() != nil && out.Stopped == "" {
		out.Stopped = "a packaged image's trailing run"
	}
}

// readPackagedEmbeddedBitmap reads the nested bitmap of a direct packaged image.
func readPackagedEmbeddedBitmap(c *Cursor, out *PackagedDerived) bool {
	if version := c.I32(); version != packagedEmbeddedBitmapVersion {
		c.FailWith(ErrVersion, "a packaged bitmap whose leading version word is not -184")
		out.Stopped = "a packaged bitmap whose leading version word is not -184"
		return false
	}
	c.Skip(4)
	converted := c.I32()
	c.Skip(4 * 4)
	for i := 0; i < 3; i++ {
		ReadColor(c)
	}
	c.Skip(5 * 4)
	if c.Err() != nil {
		out.Stopped = "a packaged bitmap's header"
		return false
	}
	if converted != 0 {
		if c.U32() != 0 {
			c.Fail(ErrMismatch)
			out.Stopped = boundaryPackagedBitmapStored
			return false
		}
	}
	if c.U32() != 0 {
		c.Fail(ErrMismatch)
		out.Stopped = boundaryPackagedBitmapOrigin
		return false
	}
	if c.U32() != 0 {
		ReadColor(c)
		ReadColor(c)
	}
	c.Skip(2 * 4)
	ReadColor(c)
	c.Skip(4)
	c.Text()
	c.Skip(4)
	c.Text()
	c.Text()
	if c.Err() != nil {
		if out.Stopped == "" {
			out.Stopped = "a packaged bitmap's trailing names"
		}
		return false
	}
	return true
}

// Version thresholds of the embedded-slot image, against the drawing-object
// version.
//
// A slot image is stored in a second form: the bitmap is stored whole rather
// than as a placeholder, and every field after it is version-gated. The two
// forms are read by separate readers.
const (
	slotImageStopAfter                int32 = -5
	slotImagePathBelow                int32 = -0x6c
	slotImageEntriesBelow             int32 = -0x83
	slotImageThumbnailBelow           int32 = -0x86
	slotImagePlaceholderBelow         int32 = -0x89
	slotImageEmptyBelow               int32 = -0x8a
	slotImageFittingBelow             int32 = -0x8c
	slotImageStopFrom                 int32 = -0x91
	slotImagePickerCaptionBelow       int32 = -0x92
	slotImagePickerSelectionsBelow    int32 = -0x93
	slotImageRecordFlagBelow          int32 = -0x99
	slotImageFittingVariableBelow     int32 = -0x9f
	slotImageLaterFittingAfter        int32 = -0xa2
	slotImageSnapBoxBelow             int32 = -0xa2
	slotImageInitialSizeBelow         int32 = -0xa6
	slotImageImportTypeBelow          int32 = -0xa7
	slotImageMaintainFixBelow         int32 = -0xa8
	slotImageDeferredPlaceholderBelow int32 = -0xaf
	slotImageUpdatePreferenceBelow    int32 = -0xb5
	slotEmbeddedBitmapColorsBelow     int32 = -0x7e
	slotEmbeddedBitmapField3Below     int32 = -0x98
)

// readPackagedSlotImage reads the embedded-slot form of the packaged image
// derived record.
func readPackagedSlotImage(c *Cursor, baseVersion int32, out *packagedSlotResult) {
	if c.I32() == 0 {
		if !readPackagedSlotEmbeddedBitmap(c, baseVersion, out) {
			return
		}
	}
	if baseVersion > slotImageStopAfter {
		return
	}
	c.Skip(4)
	c.Text()
	if baseVersion < slotImagePathBelow {
		c.Text()
	}
	if baseVersion < slotImageEntriesBelow {
		c.Skip(3 * 4)
		if count := c.I32(); count != 0 {
			c.Fail(ErrMismatch)
			out.stopped = "an embedded image that carries image elements, whose record this build does not read"
			return
		}
	}
	c.Skip(4)
	c.Text()
	c.Text()
	c.Text()
	if baseVersion < slotImageThumbnailBelow {
		c.Skip(4)
	}
	if baseVersion < slotImagePlaceholderBelow {
		c.Skip(2 * 4)
	}
	if baseVersion < slotImageEmptyBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageFittingBelow {
		c.Skip(4)
	}
	if baseVersion >= slotImageStopFrom {
		return
	}
	c.Skip(2)
	c.Text()
	c.Skip(2 * 4)
	if baseVersion < slotImagePickerCaptionBelow {
		c.Skip(4)
	}
	if baseVersion < slotImagePickerSelectionsBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageRecordFlagBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageFittingVariableBelow {
		if baseVersion > slotImageLaterFittingAfter {
			c.Skip(4)
		}
		c.Skip(3 * 4)
	}
	if baseVersion < slotImageSnapBoxBelow {
		c.Skip(2 * 4)
	}
	if baseVersion < slotImageInitialSizeBelow {
		c.Skip(6 * 4)
	}
	if baseVersion < slotImageImportTypeBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageMaintainFixBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageDeferredPlaceholderBelow {
		c.Skip(4)
	}
	if baseVersion < slotImageUpdatePreferenceBelow {
		c.Skip(4)
	}
	if c.Err() != nil && out.stopped == "" {
		out.stopped = "an embedded image's trailing run"
	}
}

// readPackagedSlotEmbeddedBitmap reads the whole-bitmap form a slot image stores.
func readPackagedSlotEmbeddedBitmap(c *Cursor, baseVersion int32, out *packagedSlotResult) bool {
	if version := c.I32(); version != baseVersion {
		c.Fail(ErrMismatch)
		out.stopped = "an embedded bitmap whose leading version word is not its object's"
		return false
	}
	c.Skip(6 * 4)
	for i := 0; i < 3; i++ {
		ReadColor(c)
	}
	c.Skip(5 * 4)
	if !skipCountedBytes(c, "an embedded bitmap's image", out) {
		return false
	}
	c.Skip(4)
	if !skipCountedBytes(c, "an embedded bitmap's original image", out) {
		return false
	}
	if baseVersion < slotEmbeddedBitmapColorsBelow {
		if c.U32() != 0 {
			ReadColor(c)
			ReadColor(c)
		}
	}
	if baseVersion < slotEmbeddedBitmapField3Below {
		c.Skip(2 * 4)
	}
	// The slot form has a colour record with version 0 that stores the version
	// word and terminator and omits the selector and value.
	readColorHeaderOnly(c)
	c.Skip(4)
	c.Text()
	c.Skip(4)
	c.Text()
	c.Text()
	if c.Err() != nil {
		if out.stopped == "" {
			out.stopped = "an embedded bitmap"
		}
		return false
	}
	return true
}

// skipCountedBytes crosses a signed byte count and that many raw bytes.
func skipCountedBytes(c *Cursor, what string, out *packagedSlotResult) bool {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		out.stopped = what + " declares more bytes than the payload holds"
		return false
	}
	c.Skip(int(count))
	return c.Err() == nil
}

// readColorHeaderOnly consumes the header-only colour form: the version word
// and the terminator, with no selector or value between them.
//
// The terminator is consumed here rather than through the framing layer: this
// colour form always ends with it, while Object.End omits it for an object
// whose version does not exceed its class base. The colours in this form carry
// version zero, so the two rules disagree by exactly the terminator's four
// bytes.
func readColorHeaderOnly(c *Cursor) {
	RequireVersion(c, ColorVersions, Version(c.I32()))
	if c.U32() != Terminator {
		c.Fail(ErrMismatch)
	}
}
