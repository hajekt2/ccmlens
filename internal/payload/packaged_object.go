package payload

// The packaged form of the drawing-object base record.
//
// This is a second on-disk form of the record class_object_base.go reads, not a
// second reader for the same bytes. The form is not stored in the payload: the
// reader is told which one it is reading. The design-repository form stores the
// reference id, both scale pairs, the second rectangle, the six-word transform,
// the inline usage rule, the reference name and the link list; the packaged
// form does not store them, so the two forms differ in length as well as in
// content.
// The two forms are kept apart on purpose: a single reader that is wrong in one
// form can still look right in the other.
//
// The reader consumes each packaged drawing-object record's stored bytes
// exactly, with no search and no fallback.
//
// Where the package form carries a field the design form does not, it is marked
// below: the usage-rule presence word, the rectangle deltas, and the zero word
// after the header.

// Version thresholds inside the packaged base. Each is a plain comparison
// against the object's own version.
const (
	packagedDrawingObjectSkip1From    int32 = -53  // Version threshold.
	packagedDrawingObjectSpareFrom    int32 = -50  // Version threshold.
	packagedDrawingObjectPenPadAfter  int32 = -60  // Version threshold and colour value gate.
	packagedDrawingObjectSkip2From    int32 = -124 // Version threshold.
	packagedDrawingObjectSkip3From    int32 = -1   // Version threshold.
	packagedDrawingObjectShadowFrom   int32 = -2   // Version threshold.
	packagedDrawingObjectSkip4Below   int32 = -12  // Version threshold.
	packagedDrawingObjectSkip5Below   int32 = -115 // Version threshold.
	packagedDrawingObjectSkip6Below   int32 = -15  // Version threshold.
	packagedDrawingObjectSkip7From    int32 = -97  // Version threshold.
	packagedDrawingObjectSkip8From    int32 = -89  // Version threshold.
	packagedDrawingObjectSkip9From    int32 = -91  // Version threshold.
	packagedDrawingObjectDeltasFrom   int32 = -8   // Version threshold.
	packagedDrawingObjectSkip10From   int32 = -41  // Version threshold.
	packagedDrawingObjectNameFrom     int32 = -43  // Version threshold.
	packagedDrawingObjectSkip11Below  int32 = -48  // Version threshold.
	packagedDrawingObjectSkip12From   int32 = -90  // Version threshold.
	packagedDrawingObjectSkip13Below  int32 = -63  // Version threshold.
	packagedDrawingObjectLinkFrom     int32 = -67  // Version threshold.
	packagedDrawingObjectHyperFrom    int32 = -80  // Version threshold.
	packagedDrawingObjectHyperMetaAt  int32 = -171 // Version threshold.
	packagedDrawingObjectSkip14From   int32 = -68  // Version threshold.
	packagedDrawingObjectSkip15From   int32 = -69  // Version threshold.
	packagedDrawingObjectSkip16From   int32 = -70  // Version threshold.
	packagedDrawingObjectSkip17From   int32 = -83  // Version threshold.
	packagedDrawingObjectSpare110At   int32 = -110 // Version threshold.
	packagedDrawingObjectByteFrom     int32 = -115 // Version threshold.
	packagedDrawingObjectLegacyFrom   int32 = -121 // Version threshold.
	packagedDrawingObjectSkip18From   int32 = -125 // Version threshold.
	packagedDrawingObjectPropsFrom    int32 = -124 // Version threshold.
	packagedDrawingObjectSkip19From   int32 = -122 // Version threshold.
	packagedDrawingObjectSkip20From   int32 = -120 // Version threshold.
	packagedDrawingObjectSkip21From   int32 = -119 // Version threshold.
	packagedDrawingObjectSkip22From   int32 = -113 // Version threshold.
	packagedDrawingObjectMetaFrom     int32 = -112 // Version threshold.
	packagedDrawingObjectLegacyLow    int32 = -148 // Version threshold, an unsigned window.
	packagedDrawingObjectLegacyHigh   int32 = -146 // the other end of that window
	packagedDrawingObjectMetadataFrom int32 = -149 // Version threshold.
	packagedDrawingObjectSkip23From   int32 = -150 // Version threshold.
	packagedDrawingObjectBookmarkFrom int32 = -151 // Version threshold.
	packagedDrawingObjectSkip24From   int32 = -152 // Version threshold.
	packagedDrawingObjectSkip25From   int32 = -157 // Version threshold.
	packagedDrawingObjectSkip26From   int32 = -165 // Version threshold.
	packagedDrawingObjectSkip27From   int32 = -172 // Version threshold.
	packagedDrawingObjectSkip28From   int32 = -173 // Version threshold.
	packagedDrawingObjectTabOrderFrom int32 = -178 // Version threshold.
	packagedDrawingObjectCornerWords        = 8    // Eight corner words.
	packagedLegacyMetaVersion         int32 = 0x65 // the object version this form stores
)

// A PackagedDrawingObject is one drawing object's base class as a package stores it.
//
// The member names follow class_object_base.go wherever the two forms read the
// same member, so a value means the same thing whichever source it came from.
// A member the packaged form reads without an established name keeps its
// stored word name rather than being given an invented one.
type PackagedDrawingObject struct {
	Version Version
	// Rect is the object's bounding rectangle, the one geometry field the
	// packaged form stores: the design rectangle, both scale pairs and the
	// transform are not stored in this form.
	Rect Rect
	// Corners is the four-point envelope stored after it.
	Corners [4]Point
	// Field1, Field2, Field3 and Field4 are the four scalars after the
	// envelope, and Field5 and Field6 the pair after the discarded word.
	Field1, Field2, Field3, Field4 int32
	Field5, Field6                 int32
	// The pen and brush settings, at the same members the design form reads
	// them from. PenOn and BrushOn are half words, which is what makes every
	// field after them unaligned.
	PenOn, PenStyle, PenWidth int32
	PenColor                  Color
	BrushOn, BrushFillType    int32
	BrushColor                Color
	BrushHatch                int32
	// Description is the string stored before the reference name, the same
	// field the design form reads there.
	Description string
	// Field7, Field8, Field9 and Field10 are the scalars after it.
	Field7, Field8, Field9, Field10 int32
	// ShadowColor is the nested colour object and ShadowFill the word after it.
	ShadowColor Color
	ShadowFill  int32
	// ComponentRule is the inline rule the packaged form stores ahead of the reference
	// name, present only when the presence word is set.
	ComponentRule *ComponentRule
	Field12       int32
	// WidthDelta and HeightDelta are the two words the packaged form stores:
	// right minus left and bottom minus top. The design form's link list is at
	// the same position.
	WidthDelta, HeightDelta int32
	HasDeltas               bool
	// ReferenceName is the reference name string, the name DXF reports as
	// reference-name.
	ReferenceName    string
	HasReferenceName bool
	// Hyperlink is the hyperlink destination string, and the three words after
	// it are its type, its destination variable and the following word.
	Hyperlink         string
	HyperlinkType     int32
	HyperlinkVariable int32
	Field11           int32
	HasHyperlink      bool
	// HyperlinkMetadataRecord is the hyperlink metadata and MetadataRecord the object metadata.
	// The second is behind a presence word, so a nil pointer means the object
	// carries none rather than an empty one.
	HyperlinkMetadataRecord *MetadataRecord
	MetadataRecord          *MetadataRecord
	MetadataRecordPresence  int32
	// LiveEditable is the presence word and LiveControlProperties the live control property
	// set behind it.
	LiveEditable          int32
	LiveControlProperties *LiveControlProperties
	// Metadata is the counted metadata collection stored here, and
	// LegacyMetadata the older list.
	Metadata       []ObjectMetadata
	LegacyMetadata []PackagedLegacyMetadata
	// PdfBookmark is the object's bookmark entry, nil when it has none, and
	// TabOrder its tab order list.
	PdfBookmark *PdfBookmark
	TabOrder    []TabOrderEntry
	// End is the offset the base class ended at, which is the first byte of
	// the derived class. It is zero when the reader stopped.
	End int
	// Stopped names the structure the reader could not cross, empty when the
	// whole base was read.
	Stopped string
}

// A PackagedLegacyMetadata is one record of the metadata list: an object
// version, an object identifier and a name.
type PackagedLegacyMetadata struct {
	Version Version
	OI      int32
	Name    string
}

// ReadPackagedDrawingObject reads the base class in its packaged form and
// leaves the cursor on the first byte of the derived class.
//
// A version gate that is off omits its fields rather than stepping over them,
// so only stored fields are consumed.
func ReadPackagedDrawingObject(c *Cursor) PackagedDrawingObject {
	var d PackagedDrawingObject
	d.Version = Version(c.I32())
	RequireVersion(c, DrawingObjectVersions, d.Version)
	if c.Err() != nil {
		d.Stopped = "the packaged drawing object's version word"
		return d
	}
	version := int32(d.Version)

	if version <= packagedDrawingObjectSkip1From {
		c.Skip(4) // a word present in this version range
	}
	d.Rect = ReadRect(c)
	for i := 0; i < packagedDrawingObjectCornerWords/2; i++ {
		d.Corners[i] = Point{X: c.I32(), Y: c.I32()}
	}
	d.Field1 = c.I32()
	d.Field2 = c.I32()
	d.Field3 = c.I32()
	d.Field4 = c.I32()
	c.Skip(4) // Read word, not kept.
	d.Field5 = c.I32()
	d.Field6 = c.I32()
	if version <= packagedDrawingObjectSpareFrom {
		c.Skip(4) // Read word, not kept.
	}

	// The pen and brush run. The colour objects take their value form from the
	// same version gate that decides whether a padding word precedes them.
	colorful := version <= packagedDrawingObjectPenPadAfter
	color := func() Color {
		if colorful {
			return ReadColor(c)
		}
		return Color{Value: c.U32()}
	}
	d.PenOn = int32(c.U16())
	d.PenStyle = c.I32()
	d.PenWidth = c.I32()
	if version > packagedDrawingObjectPenPadAfter {
		c.Skip(4) // Read word.
	}
	d.PenColor = color()
	d.BrushOn = int32(c.U16())
	d.BrushFillType = c.I32()
	d.BrushColor = color()
	d.BrushHatch = c.I32()
	d.Description = c.Text()
	d.Field7 = c.I32()
	d.Field8 = c.I32()
	d.Field9 = c.I32()
	c.Skip(4) // Read word, not kept.
	d.Field10 = c.I32()
	if c.Err() != nil {
		d.Stopped = "the packaged drawing object's pen and brush run"
		return d
	}

	if version <= packagedDrawingObjectSkip2From {
		if c.I32() == 3 {
			c.Skip(4)
		}
	}
	if version <= packagedDrawingObjectSkip3From {
		c.Skip(8) // the associated-object and layer words
		c.Skip(4)
	}
	c.Skip(4)
	if version <= packagedDrawingObjectShadowFrom {
		d.ShadowColor = color()
		d.ShadowFill = c.I32()
	}
	if version < packagedDrawingObjectSkip4Below {
		c.Skip(4)
	}
	if version < packagedDrawingObjectSkip5Below {
		c.Skip(4)
	}
	if version < packagedDrawingObjectSkip6Below {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip7From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip8From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip9From {
		c.Skip(4)
	}
	if c.Err() != nil {
		d.Stopped = "the packaged drawing object's version-gated scalars"
		return d
	}

	// The usage rule. The presence word is always stored: a non-zero word is
	// followed by the rule's own word and its record.
	if presence := c.I32(); presence != 0 {
		d.Field12 = c.I32()
		rule := ReadComponentRule(c)
		d.ComponentRule = &rule
		if c.Err() != nil {
			d.Stopped = rule.Stopped
			if d.Stopped == "" {
				d.Stopped = "the packaged drawing object's inline usage rule"
			}
			return d
		}
	} else if c.Err() != nil {
		d.Stopped = "the packaged drawing object's usage-rule presence word"
		return d
	}

	if version <= packagedDrawingObjectDeltasFrom {
		c.Skip(4)
		d.WidthDelta = c.I32()
		d.HeightDelta = c.I32()
		d.HasDeltas = c.Err() == nil
	}
	if version <= packagedDrawingObjectSkip10From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectNameFrom {
		d.ReferenceName = c.Text()
		d.HasReferenceName = c.Err() == nil
	}
	if version < packagedDrawingObjectSkip11Below {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip12From {
		c.Skip(4)
	}
	if version < packagedDrawingObjectSkip13Below {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectLinkFrom {
		d.Hyperlink = c.Text()
		d.HasHyperlink = c.Err() == nil
	}
	if version <= packagedDrawingObjectHyperFrom {
		d.HyperlinkType = c.I32()
		d.HyperlinkVariable = c.I32()
		d.Field11 = c.I32()
	}
	if version <= packagedDrawingObjectHyperMetaAt {
		props := ReadMetadataRecord(c)
		d.HyperlinkMetadataRecord = &props
	}
	if c.Err() != nil {
		d.Stopped = "the packaged drawing object's name and hyperlink run"
		return d
	}
	if version <= packagedDrawingObjectSkip14From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip15From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip16From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip17From {
		c.Skip(4)
	}
	// This position is always one stored word, whether or not its value is kept.
	c.Skip(4)
	if version == packagedDrawingObjectSpare110At {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectByteFrom {
		c.Skip(1) // a byte
	}
	if version <= packagedDrawingObjectLegacyFrom {
		if !readPackagedLegacyMetadata(c, &d) {
			return d
		}
	}
	if version <= packagedDrawingObjectSkip18From {
		c.Skip(8)
	}
	if version <= packagedDrawingObjectPropsFrom {
		d.LiveEditable = c.I32()
		if d.LiveEditable != 0 {
			props := ReadLiveControlProperties(c)
			d.LiveControlProperties = &props
			if c.Err() != nil {
				d.Stopped = "the packaged drawing object's live control properties"
				return d
			}
		}
		c.Skip(4)
		// A zero word follows the header, and the metadata presence flag comes
		// after it.
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip19From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip20From {
		c.Skip(8)
	}
	if version <= packagedDrawingObjectSkip21From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip22From {
		c.Skip(12)
	}
	if version <= packagedDrawingObjectMetaFrom {
		d.MetadataRecordPresence = c.I32()
		if d.MetadataRecordPresence != 0 {
			props := ReadMetadataRecord(c)
			d.MetadataRecord = &props
		}
	}
	if c.Err() != nil {
		d.Stopped = "the packaged drawing object's metadata section"
		return d
	}
	// This list is stored only for versions -148 through -146.
	if version >= packagedDrawingObjectLegacyLow && version <= packagedDrawingObjectLegacyHigh {
		if count := c.I32(); count > 0 {
			c.FailWith(ErrMismatch, "a legacy drawing-object metadata list")
			d.Stopped = "a legacy drawing-object metadata list"
			return d
		}
	}
	if version <= packagedDrawingObjectMetadataFrom {
		count := c.I32()
		if c.Err() != nil || count < 0 || int64(count)*objectMetadataMinBytes > int64(c.Remaining()) {
			c.Fail(ErrMismatch)
			d.Stopped = "the packaged drawing object's metadata count"
			return d
		}
		for i := int32(0); i < count && c.Ok(); i++ {
			d.Metadata = append(d.Metadata, ReadObjectMetadata(c))
		}
	}
	if version <= packagedDrawingObjectSkip23From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectBookmarkFrom {
		if presence := c.I32(); presence != 0 {
			readPackagedPdfBookmark(c, &d)
		}
	}
	if version <= packagedDrawingObjectSkip24From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip25From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip26From {
		c.Skip(8)
	}
	if version <= packagedDrawingObjectSkip27From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectSkip28From {
		c.Skip(4)
	}
	if version <= packagedDrawingObjectTabOrderFrom {
		if presence := c.I32(); presence != 0 {
			d.TabOrder = ReadTabOrderList(c)
		}
	}
	if c.Err() != nil {
		if d.Stopped == "" {
			d.Stopped = "the packaged drawing object's trailing sections"
		}
		return d
	}
	d.End = c.At()
	return d
}

// objectMetadataMinBytes is the smallest a reference-metadata record can be: a
// version word, an identifier and a terminator.
const objectMetadataMinBytes = 12

// readPackagedLegacyMetadata reads the counted metadata list.
//
// Each record stores either an archive version followed by an object version, or
// an object version alone, as several classes in this family do.
func readPackagedLegacyMetadata(c *Cursor, d *PackagedDrawingObject) bool {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*objectMetadataMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		d.Stopped = "the packaged drawing object's legacy metadata count"
		return false
	}
	for i := int32(0); i < count && c.Ok(); i++ {
		var record PackagedLegacyMetadata
		first := c.I32()
		record.Version = Version(first)
		if first >= packagedLegacyMetaVersion {
			record.Version = Version(c.I32())
		}
		record.OI = c.I32()
		record.Name = c.Text()
		if c.U32() != Terminator {
			c.Fail(ErrMismatch)
			d.Stopped = "a legacy drawing-object metadata record"
			return false
		}
		d.LegacyMetadata = append(d.LegacyMetadata, record)
	}
	if c.Err() != nil {
		d.Stopped = "a legacy drawing-object metadata record"
		return false
	}
	return true
}

// readPackagedPdfBookmark reads the two bookmark payload shapes.
//
// Kind 1 stores the variable the bookmark text comes from, kind 0 the text
// itself as a signed length and that many characters. No other selector stores
// anything further.
func readPackagedPdfBookmark(c *Cursor, d *PackagedDrawingObject) {
	entry := &PdfBookmark{Kind: c.I32()}
	switch entry.Kind {
	case pdfBookmarkFromVariable:
		entry.EntryVar = c.I32()
	case pdfBookmarkFromText:
		count := c.I32()
		if c.Err() != nil {
			return
		}
		if count < 0 || int64(count)*int64(c.CharBytes()) > int64(c.Remaining()) {
			c.Fail(ErrMismatch)
			d.Stopped = "a packaged PDF bookmark length the payload cannot hold"
			return
		}
		entry.Text = c.RawText(int(count))
	}
	if c.Err() == nil {
		d.PdfBookmark = entry
	}
}
