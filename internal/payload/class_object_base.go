package payload

// The drawing-object base covers every drawing component: shapes, tables,
// images, text, frames, barcodes, containers, live controls, group members and
// library references all begin with its fields.
//
// The base record is stored at version -184 and has no version blocks: each
// later field is present or absent by a comparison against the version word.
// The terminator belongs to the derived record, whose fields follow the base
// fields directly.

// DrawingObjectBase is the class base word for the drawing-object family.
const DrawingObjectBase int32 = -184

// A Rect is four signed logical-unit coordinates in the archive's order.
type Rect struct{ Left, Top, Right, Bottom int32 }

// A Point is one coordinate pair.
type Point struct{ X, Y int32 }

// ReadRect reads a stored rectangle: left, top, right and bottom words.
func ReadRect(c *Cursor) Rect {
	return Rect{Left: c.I32(), Top: c.I32(), Right: c.I32(), Bottom: c.I32()}
}

// DrawingObjectHeader is the leading, fully read section of the base class.
//
// It stops at the first field whose position depends on a record this package
// does not read. Everything up to that point is stated field by field, so a
// payload either produces the whole header or fails at a named field.
type DrawingObjectHeader struct {
	Version Version
	// RefID is the component's DXF ref-id.
	RefID int32
	// Rect is the component's bounding rectangle in logical units. The
	// following Corners reproduce it for objects whose geometry is its own
	// bounding box.
	Rect Rect
	// DesignRect is a second stored rectangle. It can differ from the first, so
	// it is read as its own field.
	DesignRect Rect
	// Corners is the four-point envelope stored after the rectangles.
	Corners [4]Point
	// Angle is the object's rotation in degrees. DXF reports it as
	// current-angle.
	Angle int32
	// Resolution is the effective logical units per inch the object's
	// coordinates use. Payloads stored at version -12 or newer imply 1000;
	// StoredUnitsPerInch retains the stored units-per-inch word separately.
	Resolution         int32
	StoredUnitsPerInch int32

	// Scale is the pair of single-precision factors following the first
	// rectangle, and DesignScale the pair following the second.
	Scale, DesignScale [2]float32
	// FlipH, FlipV, HAutoSize and VAutoSize are the four flags between the
	// corner list and the resolution. SizableByUser is the raw enum word between
	// those flags and the resolution. No enum label table is established for it,
	// so the reader reports the code without guessing a label.
	FlipH, FlipV, HAutoSize, VAutoSize int32
	SizableByUser                      int32
	// Field1 is the word after the ref-id. Its meaning is not established.
	// Field1At is its offset in the payload.
	Field1   int32
	Field1At int
	// Engine is the engine OI word, present when version < -52, in the
	// database form.
	Engine    int32
	HasEngine bool
	// RelativePositionMode is the position-relative enum word, and RelativeYRequired is the
	// relative-position-required word, present from version -49.
	RelativePositionMode int32
	RelativeYRequired    int32
	HasRelativeYRequired bool

	// Transform is the six-word affine matrix stored after the version-gated
	// scalars in the database form.
	Transform [6]float32
	// PenOn, PenStyle, PenWidth and PenColor are the pen settings, and
	// BrushOn, BrushFillType, BrushColor and BrushHatch the brush ones. PenOn
	// and BrushOn are half words, which is what makes everything after them
	// unaligned.
	PenOn, PenStyle, PenWidth int32
	PenColor                  Color
	BrushOn, BrushFillType    int32
	BrushColor                Color
	BrushHatch                int32
	// Description is the first string in the object; the reference name is a
	// later string. The JSON output does not emit it, so the name is positional.
	Description string
	// Duplex is the duplex flag, followed by the two object-reference words the
	// JSON output names reference1 and reference2. One more word follows those
	// references. Its meaning is not established, so it is reported raw rather
	// than as a layer OI.
	Duplex, ReferenceOI1, ReferenceOI2           int32
	RawWordAfterReference2                       int32
	DuplexOffset, ReferenceOI1Offset             int
	ReferenceOI2Offset, RawWordAfterReference2At int

	// ReferenceName is the component's name, the one DXF reports as
	// reference-name. It is reached after the version-gated fields and any
	// usage rule or link records that precede it.
	ReferenceName string
	// HasReferenceName is false when the reader stopped before reaching it.
	HasReferenceName bool
	// NameAt is the payload offset the reference name was found at. Nothing fixes
	// it: it moves with the usage rule, the link list and the version gates, so
	// recording it asserts that the run before it is read correctly.
	NameAt int
	// Stopped names the record the reader could not cross, empty when the
	// whole header was read. It is a structural position, not a status label.
	Stopped string

	// ShadowColor is the third and last nested colour object.
	ShadowColor Color
	// ShadowFill and Locked are raw enum words. No complete label table is
	// established for them.
	ShadowFill, Locked             int32
	HasShadowFill, HasLocked       bool
	ShadowFillOffset, LockedOffset int
	// Shadow, ProportionalResize, FlowAround, FlowBreak, Dynamic, DelayComp and
	// EmbedInfo are the run of version-gated scalars around the reference name
	// that the JSON contract reports. DXF names them shadow, lock-proportions,
	// flow-around, flow-break, dynamic, delay-comp and embed-info.
	//
	// Their positions follow the stored field order; see drawingObjectNameGates.
	Shadow, ProportionalResize int32
	FlowAround, FlowBreak      int32
	Dynamic, DelayComp         int32
	EmbedInfo                  int32
	HasDelayComp, HasEmbedInfo bool
	// SplitAllowed is the can-split flag, the second word after reference2.
	// CanSplitOffset is its offset in the payload.
	SplitAllowed    int32
	CanSplitOffset  int
	HasSplitAllowed bool
	// FlowTargetType is the flow-target enum word. NamedFlowOI follows only for
	// the named enum value. SizeMinimum and SizeMaximum are the stored flow
	// limits following the two reserved words.
	FlowTargetType, NamedFlowOI   int32
	SizeMinimum, SizeMaximum      int32
	HasFlowTarget, HasNamedFlowOI bool
	HasFlowLimits                 bool
	// Anchor is the enum word describing which corner remains fixed while the
	// object grows.
	Anchor       int32
	AnchorOffset int
	HasAnchor    bool
	// RelativePositionIgnored is the ignore-relative enum word, the first word after the
	// reference name. HasRelativePositionIgnored reports that the version carried it.
	RelativePositionIgnored    int32
	HasRelativePositionIgnored bool
	// FlowBreakMargin is the flow-break margin word and EnableChecksum is the
	// checksum flag. Both are version-gated fields of the base record.
	FlowBreakMargin, EnableChecksum             int32
	HasFlowBreakMargin, HasEnableChecksum       bool
	FlowBreakMarginOffset, EnableChecksumOffset int
	// PageOrderWord is the word right after EnableChecksum: the object's
	// draw-order index on its page. The packaged form does not store it.
	PageOrderWord       int32
	HasPageOrderWord    bool
	PageOrderWordOffset int
	// Hyperlink is the string stored after the reference name.
	Hyperlink string
	// HasHyperlink is false when the version ends the object before it.
	HasHyperlink bool
	// HyperlinkType, HyperlinkVariable and HyperlinkOpensWindow are the three
	// words stored after the hyperlink string for versions before -79.
	// HyperlinkVariable is the destination variable except for type 3, where
	// HyperlinkAnchorVariable is the internal destination.
	HyperlinkType, HyperlinkVariable, HyperlinkOpensWindow int32
	HasHyperlinkSettings                                   bool
	HyperlinkTypeOffset, HyperlinkVariableOffset           int
	HyperlinkOpensWindowOffset                             int
	// OwnedBy and MinFlowSize are the owner OI and minimum flow-size words.
	OwnedBy, MinFlowSize       int32
	HasOwnedBy, HasMinFlowSize bool
	// RelatedObjectOI is the associated-object OI and Layer is the layer OI.
	RelatedObjectOI, Layer       int32
	HasRelatedObjectOI, HasLayer bool
	// OverlapFlagBits is a single stored byte.
	OverlapFlagBits    uint8
	HasOverlapFlagBits bool
	// Subscribe is the subscribe list, read in stored order. Each entry carries
	// a string, so it is the first thing after the reference name that can move
	// the fields below it.
	Subscribe []SubscribeEntry

	// HyperlinkMetadataRecord is the hyperlink metadata and MetadataRecord the object metadata.
	// The second is stored only when the object's class can carry metadata, so a
	// nil pointer means absent rather than empty.
	HyperlinkMetadataRecord    MetadataRecord
	HasHyperlinkMetadataRecord bool
	MetadataRecord             *MetadataRecord
	// Hidden is the hidden flag and VisibleVariable the variable that decides
	// visibility at compose time.
	Hidden, VisibleVariable int32
	HasHidden               bool
	// LiveEditable is the live-editable flag, and LiveControlProperties the live-control
	// property set that follows when it is set.
	LiveEditable          int32
	HasLiveEditable       bool
	LiveControlProperties *LiveControlProperties
	// HoverHighlight, NextEditingAreaID, TabOrderObjectID and CurrentVariableIndex are
	// the live-control words following it.
	HoverHighlight, NextEditingAreaID, TabOrderObjectID, CurrentVariableIndex int32
	HasHoverHighlight, HasNextEditArea, HasCurrentVariableIndex               bool
	// NoFillAbove, NoFillBelow and NoFillBetween are the fill suppression
	// flags.
	NoFillAbove, NoFillBelow, NoFillBetween int32
	HasNoFillFlags                          bool
	// CommentRevision is the comment-revision OI word.
	CommentRevision    int32
	HasCommentRevision bool
	// PdfBookmark is the object's bookmark entry, nil when it has none.
	PdfBookmark *PdfBookmark
	// DesignVariableIndex, DynamicFlowForced, ImportedFromDXF, ComposeLate,
	// AvailableObjectsListed and HyperlinkAnchorVariable are the words the class ends
	// with.
	DesignVariableIndex, DynamicFlowForced          int32
	ImportedFromDXF, ComposeLate                    int32
	AvailableObjectsListed, HyperlinkAnchorVariable int32
	HasDesignVariableIndex, HasDynamicFlowForced    bool
	HasImportedFromDXF, HasComposeLate              bool
	HasAvailableObjectsListed                       bool
	HasHyperlinkAnchor                              bool
	HyperlinkAnchorOffset                           int
	// TabOrder is the object's tab order list, empty when it has none.
	TabOrder []TabOrderEntry
	// Metadata is the metadata list, one record per metadata value the object
	// carries.
	Metadata []ObjectMetadata
	// BaseComplete reports that the whole base class was read. The derived
	// class's own fields start at AfterBase.
	BaseComplete bool
	// AfterBase is the offset the reader reached, which is the start of the
	// derived record that follows the base. Zero when the reader stopped earlier.
	AfterBase int
	// Links are the component's link records, read in stored order.
	Links []ComponentLink
	// ComponentRule is the inline rule stored before the reference name, present
	// only when one is attached. Its length moves the name.
	ComponentRule *ComponentRule
}

// A ComponentLink is one link record: three words, with no object framing of
// its own. Drawing objects store the form whose first word is the link's
// first member.
type ComponentLink struct{ A, B, C int32 }

// ReadComponentLink reads one link record.
func ReadComponentLink(c *Cursor) ComponentLink {
	return ComponentLink{A: c.I32(), B: c.I32(), C: c.I32()}
}

// Version thresholds for the fields that follow. Each is a plain comparison
// against the version word.
const (
	drawingObjectEngineBefore      int32 = -52 // version < -52 carries the engine OI
	drawingObjectImpliedResoBefore int32 = -12 // version > -12 implies resolution 1000
	drawingObjectRelPosBefore      int32 = -49 // version < -49 carries RelativeYRequired
	drawingObjectPenPadBefore      int32 = -60 // version > -60 pads before the pen colour
)

// ReadDrawingObjectHeader reads the base class's leading fields.
//
// It reads the database form, which is what a repository payload stores; the
// packaged form has another layout.
func ReadDrawingObjectHeader(c *Cursor) DrawingObjectHeader {
	var h DrawingObjectHeader
	h.Version = Version(c.I32())
	RequireVersion(c, DrawingObjectVersions, h.Version)
	h.RefID = c.I32()
	h.Field1At = c.At()
	h.Field1 = c.I32()
	if int32(h.Version) < drawingObjectEngineBefore {
		h.Engine = c.I32()
		h.HasEngine = true
	}
	h.Rect = ReadRect(c)
	h.Scale[0] = c.F32()
	h.Scale[1] = c.F32()
	h.DesignRect = ReadRect(c)
	h.DesignScale[0] = c.F32()
	h.DesignScale[1] = c.F32()
	for i := range h.Corners {
		h.Corners[i] = Point{X: c.I32(), Y: c.I32()}
	}
	h.Angle = c.I32()
	// Two single-precision values; the reader steps past them.
	c.Skip(8)
	h.FlipH = c.I32()
	h.FlipV = c.I32()
	h.HAutoSize = c.I32()
	h.VAutoSize = c.I32()
	h.SizableByUser = c.I32()
	h.StoredUnitsPerInch = c.I32()
	h.Resolution = h.StoredUnitsPerInch
	if int32(h.Version) > drawingObjectImpliedResoBefore {
		h.Resolution = 1000
	}
	h.RelativePositionMode = c.I32()
	if int32(h.Version) < drawingObjectRelPosBefore {
		h.RelativeYRequired = c.I32()
		h.HasRelativeYRequired = true
	}
	for i := range h.Transform {
		h.Transform[i] = c.F32()
	}
	// The pen block: the on flag as a half word, two words, then the colour
	// object. The half word makes everything after this point unaligned, so
	// text after it can start at an odd offset.
	h.PenOn = int32(c.U16())
	h.PenStyle = c.I32()
	h.PenWidth = c.I32()
	if int32(h.Version) > drawingObjectPenPadBefore {
		c.Skip(4)
	}
	h.PenColor = ReadColor(c)
	h.BrushOn = int32(c.U16())
	h.BrushFillType = c.I32()
	h.BrushColor = ReadColor(c)
	h.BrushHatch = c.I32()
	h.Description = c.Text()
	readDrawingObjectName(c, &h)
	return h
}

// readDrawingObjectName continues from the description to the reference name.
//
// The run between them is a long sequence of version-gated scalars, one more
// nested colour, an optional inline usage rule and a counted list of link
// records. Every one of those is variable in the sense that matters: whether
// it is in the stream depends on the version or on a flag, so the name's
// position is not a constant. The cursor reaches it after those records, with
// no fixed offset or payload search involved.
func readDrawingObjectName(c *Cursor, h *DrawingObjectHeader) {
	version := int32(h.Version)
	h.DuplexOffset = c.At()
	h.Duplex = c.I32()
	h.ReferenceOI1Offset = c.At()
	h.ReferenceOI1 = c.I32()
	h.ReferenceOI2Offset = c.At()
	h.ReferenceOI2 = c.I32()
	h.RawWordAfterReference2At = c.At()
	h.RawWordAfterReference2 = c.I32() // consumed word after reference2
	h.CanSplitOffset = c.At()
	h.SplitAllowed = c.I32()
	h.HasSplitAllowed = c.Err() == nil
	if version < drawingObjectNamedFlowBefore {
		h.FlowTargetType = c.I32()
		h.HasFlowTarget = c.Err() == nil
		if h.FlowTargetType == drawingObjectNamedFlowKind {
			h.NamedFlowOI = c.I32()
			h.HasNamedFlowOI = c.Err() == nil
		}
	}
	if uint32(version) < 0x80000000 {
		// A non-negative version ends the object here.
		h.Stopped = "non-negative version"
		return
	}
	c.Skip(8) // two reserved words stored as zero
	h.SizeMinimum = c.I32()
	h.SizeMaximum = c.I32()
	h.HasFlowLimits = c.Err() == nil
	if version > drawingObjectShadowColorBefore {
		h.Stopped = "version predates the shadow colour"
		return
	}
	h.ShadowColor = ReadColor(c)
	h.Shadow = c.I32()
	for _, gate := range drawingObjectNameGates {
		if version >= gate.before {
			continue
		}
		if gate.field == nil {
			if gate.before == drawingObjectShadowFillBefore {
				h.ShadowFillOffset = c.At()
				h.ShadowFill = c.I32()
				h.HasShadowFill = c.Err() == nil
				continue
			}
			if gate.before == drawingObjectLockedBefore {
				h.LockedOffset = c.At()
				h.Locked = c.I32()
				h.HasLocked = c.Err() == nil
				continue
			}
			c.Skip(4)
			continue
		}
		if gate.before == drawingObjectAnchorBefore {
			h.AnchorOffset = c.At()
		}
		*gate.field(h) = c.I32()
		if gate.before == drawingObjectAnchorBefore {
			h.HasAnchor = c.Err() == nil
		}
	}
	if version < drawingObjectComponentRuleBefore {
		if c.I32() != 0 {
			// The rule's own object follows, preceded by one word.
			c.Skip(4)
			rule := ReadComponentRule(c)
			if c.Err() != nil {
				h.Stopped = rule.Stopped
				if h.Stopped == "" {
					h.Stopped = "inline usage rule"
				}
				return
			}
			h.ComponentRule = &rule
		}
	}
	if version > drawingObjectLinksBefore {
		h.Stopped = "version predates the link list"
		return
	}
	h.Dynamic = c.I32()
	count := c.I32()
	if c.Err() != nil {
		return
	}
	if count < 0 || int(count)*componentLinkBytes > c.Remaining() {
		c.Fail(ErrMismatch)
		return
	}
	h.Links = make([]ComponentLink, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		h.Links = append(h.Links, ReadComponentLink(c))
	}
	if version < drawingObjectDelayCompBefore {
		h.DelayComp = c.I32()
		h.HasDelayComp = c.Err() == nil
	}
	if version < drawingObjectNameBefore {
		h.NameAt = c.At()
		h.ReferenceName = c.Text()
		h.HasReferenceName = c.Err() == nil
	}
	if !h.HasReferenceName {
		return
	}
	if version < drawingObjectRelativePositionIgnoredBefore {
		h.RelativePositionIgnored = c.I32()
		h.HasRelativePositionIgnored = c.Err() == nil
		if version < drawingObjectFlowBreakMarginBefore {
			h.FlowBreakMarginOffset = c.At()
			h.FlowBreakMargin = c.I32()
			h.HasFlowBreakMargin = c.Err() == nil
		}
	}
	if version < drawingObjectEnableChecksumBefore {
		h.EnableChecksumOffset = c.At()
		h.EnableChecksum = c.I32()
		h.HasEnableChecksum = c.Err() == nil
	}
	if version < drawingObjectPageOrderBefore {
		h.PageOrderWordOffset = c.At()
		h.PageOrderWord = c.I32()
		h.HasPageOrderWord = c.Err() == nil
	}
	if version > drawingObjectHyperlinkBefore {
		// The object ends here at this version.
		return
	}
	h.Hyperlink = c.Text()
	h.HasHyperlink = c.Err() == nil
	if version < drawingObjectHyperlinkTypeBefore {
		// The hyperlink type, variable OI and new-window flag, stored apart from
		// the hyperlink record.
		h.HyperlinkTypeOffset = c.At()
		h.HyperlinkType = c.I32()
		h.HyperlinkVariableOffset = c.At()
		h.HyperlinkVariable = c.I32()
		h.HyperlinkOpensWindowOffset = c.At()
		h.HyperlinkOpensWindow = c.I32()
		h.HasHyperlinkSettings = c.Err() == nil
	}

	// The metadata attached to the object's hyperlink. Its blocks are stepped
	// over by their declared sizes; see ReadMetadataRecord.
	//
	// The same block pattern appears in MESSAGE.CONTENT, whose nested object
	// has a 116-byte terminal envelope; it is this object.
	if version < drawingObjectHyperlinkMetadataRecordBefore {
		h.HyperlinkMetadataRecord = ReadMetadataRecord(c)
		if c.Err() != nil {
			h.Stopped = "hyperlink metadata"
			return
		}
		h.HasHyperlinkMetadataRecord = true
	}
	// OwnedBy, MinFlowSize and EmbedInfo, each ending the object at a version
	// this family predates.
	for _, member := range []struct {
		before  int32
		field   *int32
		present *bool
	}{
		{before: -68, field: &h.OwnedBy, present: &h.HasOwnedBy},
		{before: -69, field: &h.MinFlowSize, present: &h.HasMinFlowSize},
		{before: -70, field: &h.EmbedInfo, present: &h.HasEmbedInfo},
	} {
		if version > member.before {
			h.AfterBase = c.At()
			return
		}
		*member.field = c.I32()
		*member.present = c.Err() == nil
	}
	if version > drawingObjectAssociatedBefore {
		h.AfterBase = c.At()
		return
	}
	h.RelatedObjectOI = c.I32()
	h.HasRelatedObjectOI = c.Err() == nil
	if c.Err() != nil {
		return
	}
	if version > drawingObjectLayerBefore {
		h.AfterBase = c.At()
		return
	}
	// The layer OI. Both forms consume the same word; the database form stores
	// it.
	h.Layer = c.I32()
	h.HasLayer = c.Err() == nil
	if c.Err() != nil {
		return
	}
	if version == drawingObjectSkipAtExactly {
		c.Skip(4)
	}
	if version < drawingObjectOverlapFlagsBefore {
		// The one-byte overlap flags field is the second place this class breaks word
		// alignment. A reader that took it as a word would swallow three bytes of
		// the subscribe count and read a count of 2 as a large value.
		h.OverlapFlagBits = c.U8()
		h.HasOverlapFlagBits = c.Err() == nil
	}
	if version < drawingObjectSubscribeBefore {
		count := c.I32()
		if c.Err() != nil {
			return
		}
		if count < 0 || count > int32(c.Remaining()) {
			c.Fail(ErrMismatch)
			return
		}
		h.Subscribe = make([]SubscribeEntry, 0, count)
		for i := int32(0); i < count && c.Ok(); i++ {
			h.Subscribe = append(h.Subscribe, ReadSubscribeEntry(c))
		}
		if c.Err() != nil {
			h.Stopped = "subscribe list"
			return
		}
	}
	readDrawingObjectTail(c, h)
}

// readDrawingObjectTail continues from the subscribe list to the end of the base
// class.
//
// From here on a version that does not carry a group of fields omits that group
// and the next group follows, so the reader runs to the end of the record
// whatever the version is. The PDF bookmark entry is the one exception: the
// reader steps over it.
// Four records in this run are nested classes this package does not read. Each
// is guarded by a flag or a count in the payload; where one is present, the
// reader names it in Stopped and stops rather than guessing at its length.
func readDrawingObjectTail(c *Cursor, h *DrawingObjectHeader) {
	version := int32(h.Version)

	if version < drawingObjectHiddenBefore {
		h.Hidden = c.I32()
		h.VisibleVariable = c.I32()
		h.HasHidden = c.Err() == nil
		if c.Err() != nil {
			return
		}
	}
	if version < drawingObjectLiveControlPropertiesBefore {
		h.LiveEditable = c.I32()
		h.HasLiveEditable = c.Err() == nil
		if c.Err() != nil {
			return
		}
		if h.LiveEditable != 0 {
			props := ReadLiveControlProperties(c)
			h.LiveControlProperties = &props
			if c.Err() != nil {
				h.AfterBase = c.At()
				h.Stopped = "live-editable property set"
				return
			}
		}
		h.HoverHighlight = c.I32()
		h.HasHoverHighlight = c.Err() == nil
		if c.Err() != nil {
			return
		}
		c.Skip(4) // a word stored as zero
		if version < drawingObjectReservedLiveWord2Before {
			c.Skip(4)
		}
		if version < drawingObjectNextEditAreaBefore {
			h.NextEditingAreaID = c.I32()
			h.TabOrderObjectID = c.I32()
			h.HasNextEditArea = c.Err() == nil
			if c.Err() != nil {
				return
			}
		}
		if version < drawingObjectCurrentVarBefore {
			h.CurrentVariableIndex = c.I32()
			h.HasCurrentVariableIndex = c.Err() == nil
			if c.Err() != nil {
				return
			}
		}
	}
	if version < drawingObjectNoFillBefore {
		h.NoFillAbove = c.I32()
		h.NoFillBelow = c.I32()
		h.NoFillBetween = c.I32()
		h.HasNoFillFlags = c.Err() == nil
		if c.Err() != nil {
			return
		}
	}
	if version < drawingObjectMetadataRecordBefore {
		// The object carries MetadataRecord only when its class says it can carry
		// accessibility metadata.
		if canHaveMetaData := c.I32(); canHaveMetaData != 0 {
			props := ReadMetadataRecord(c)
			h.MetadataRecord = &props
			if c.Err() != nil {
				h.Stopped = "object metadata"
				return
			}
		}
	}
	if uint32(version+148) < 3 {
		// A three-version window stores the application-metadata list inline.
		// The gate is read so a record in that window is refused rather than read
		// wrongly.
		h.AfterBase = c.At()
		h.Stopped = "inline application metadata"
		return
	}
	if version < drawingObjectMetaDataBefore {
		// A counted list of reference-metadata objects, one per metadata value the
		// object carries.
		count := c.I32()
		if c.Err() != nil {
			return
		}
		if count < 0 || int64(count)*metadataRecordMinBytes > int64(c.Remaining()) {
			c.Fail(ErrMismatch)
			return
		}
		h.Metadata = make([]ObjectMetadata, 0, count)
		for i := int32(0); i < count && c.Ok(); i++ {
			h.Metadata = append(h.Metadata, ReadObjectMetadata(c))
		}
		if c.Err() != nil {
			h.Stopped = "object metadata list"
			return
		}
	}
	if version < drawingObjectCommentRevisionBefore {
		h.CommentRevision = c.I32()
		h.HasCommentRevision = c.Err() == nil
		if c.Err() != nil {
			return
		}
	}
	if version < drawingObjectPdfBookmarkBefore {
		if present := c.I32(); present != 0 && c.Ok() {
			readPdfBookmarkEntry(c, h)
			if c.Err() != nil {
				h.Stopped = "PDF bookmark entry"
				return
			}
		}
	}
	if version < drawingObjectDesignVarBefore {
		h.DesignVariableIndex = c.I32()
		h.HasDesignVariableIndex = c.Err() == nil
	}
	if version < drawingObjectForceDynamicBefore {
		h.DynamicFlowForced = c.I32()
		h.HasDynamicFlowForced = c.Err() == nil
		if c.Err() != nil {
			return
		}
	}
	if version < drawingObjectLateComposeBefore {
		h.ImportedFromDXF = c.I32()
		h.ComposeLate = c.I32()
		h.HasImportedFromDXF = c.Err() == nil
		h.HasComposeLate = h.HasImportedFromDXF
		if c.Err() != nil {
			return
		}
	}
	if version < drawingObjectAvailableObjectsBefore {
		h.AvailableObjectsListed = c.I32()
		h.HasAvailableObjectsListed = c.Err() == nil
	}
	if version < drawingObjectHyperlinkAnchorBefore {
		h.HyperlinkAnchorOffset = c.At()
		h.HyperlinkAnchorVariable = c.I32()
		h.HasHyperlinkAnchor = c.Err() == nil
	}
	if version < drawingObjectTabOrderBefore {
		if present := c.I32(); present != 0 && c.Ok() {
			h.TabOrder = ReadTabOrderList(c)
			if c.Err() != nil {
				h.Stopped = "tab order list"
				return
			}
		}
	}
	if c.Err() != nil {
		return
	}
	h.AfterBase = c.At()
	h.BaseComplete = true
}

// readPdfBookmarkEntry reads the object's PDF bookmark, which is present only
// when the word before it is non-zero.
//
// The entry's text is not a length-prefixed counted string: the length is its
// own field and the characters follow raw. The text does not store its own
// character width, so the reader uses the width the payload's earlier strings
// declared.
func readPdfBookmarkEntry(c *Cursor, h *DrawingObjectHeader) {
	entry := &PdfBookmark{}
	entry.Kind = c.I32()
	switch entry.Kind {
	case pdfBookmarkFromVariable:
		entry.EntryVar = c.I32()
	case pdfBookmarkFromText:
		count := c.I32()
		if c.Err() != nil {
			return
		}
		if count < 0 || count*2 > int32(c.Remaining()) {
			c.Fail(ErrMismatch)
			return
		}
		entry.Text = c.RawText(int(count))
	default:
		// Any other selector stores nothing further.
	}
	if c.Err() == nil {
		h.PdfBookmark = entry
	}
}

// componentLinkBytes is the size of one link record.
const componentLinkBytes = 12

// Gates on the run of scalars between the inline colour and the usage-rule
// flag, in stored order.
//
// The fields are, in order, shadow fill, proportional resize, flow around, flow
// break, anchor and locked. The header keeps each at its position, and enum
// codes without a label table stay numeric.
var drawingObjectNameGates = []struct {
	before int32
	field  func(*DrawingObjectHeader) *int32
}{
	{before: drawingObjectShadowFillBefore}, // ShadowFill
	{before: -141, field: func(h *DrawingObjectHeader) *int32 { return &h.ProportionalResize }},
	{before: -15, field: func(h *DrawingObjectHeader) *int32 { return &h.FlowAround }},
	{before: -96, field: func(h *DrawingObjectHeader) *int32 { return &h.FlowBreak }},
	{before: drawingObjectAnchorBefore, field: func(h *DrawingObjectHeader) *int32 { return &h.Anchor }},
	{before: drawingObjectLockedBefore}, // Locked
}

const (
	drawingObjectAnchorBefore                  int32 = -88  // version < -88 carries Anchor
	drawingObjectNamedFlowBefore               int32 = -123 // version < -123 carries the named-flow words
	drawingObjectNamedFlowKind                 int32 = 3    // that word selects whether a second follows
	drawingObjectShadowColorBefore             int32 = -2   // version > -2 ends before the shadow colour
	drawingObjectComponentRuleBefore           int32 = -131 // version < -131 carries the usage-rule flag
	drawingObjectLinksBefore                   int32 = -8   // version > -8 ends before the link list
	drawingObjectDelayCompBefore               int32 = -40  // version < -40 carries one more word
	drawingObjectNameBefore                    int32 = -42  // version < -42 carries the reference name
	drawingObjectRelativePositionIgnoredBefore int32 = -48  // version < -48 carries one word, and
	drawingObjectFlowBreakMarginBefore         int32 = -89  //   version < -89 a second inside it
	drawingObjectEnableChecksumBefore          int32 = -63  // version < -63 carries one word
	drawingObjectShadowFillBefore              int32 = -12  // version < -12 carries ShadowFill
	drawingObjectLockedBefore                  int32 = -90  // version < -90 carries Locked
	drawingObjectPageOrderBefore               int32 = -64  // version < -64 carries one word
	drawingObjectHyperlinkBefore               int32 = -67  // version > -67 ends the object here
	drawingObjectHyperlinkTypeBefore           int32 = -79  // version < -79 carries two words

	// drawingObjectHyperlinkMetadataRecordBefore gates HyperlinkMetadataRecord.
	drawingObjectHyperlinkMetadataRecordBefore int32 = -170

	drawingObjectAssociatedBefore   int32 = -83  // version > -83 ends the object
	drawingObjectLayerBefore        int32 = -99  // version > -99 ends the object
	drawingObjectSkipAtExactly      int32 = -110 // exactly -110 carries one extra word
	drawingObjectOverlapFlagsBefore int32 = -114 // version < -114 carries the overlap byte
	drawingObjectSubscribeBefore    int32 = -120 // version < -120 carries the subscribe list
)

// Gates in the tail of the base record, in stored order. Each gates a group of
// fields rather than ending the object.
const (
	drawingObjectHiddenBefore                int32 = -124 // Hidden and VisibleVariable
	drawingObjectLiveControlPropertiesBefore int32 = -131 // LiveEditable and the group below it
	drawingObjectReservedLiveWord2Before     int32 = -133 // one unnamed word
	drawingObjectNextEditAreaBefore          int32 = -135 // NextEditingAreaID and TabOrderObjectID
	drawingObjectCurrentVarBefore            int32 = -136 // CurrentVariableIndex
	drawingObjectNoFillBefore                int32 = -142 // the three fill suppression flags
	drawingObjectMetadataRecordBefore        int32 = -143 // the metadata flag and MetadataRecord
	drawingObjectMetaDataBefore              int32 = -148 // the application metadata list
	drawingObjectCommentRevisionBefore       int32 = -149 // CommentRevision
	drawingObjectPdfBookmarkBefore           int32 = -151 // PdfBookmark
	drawingObjectDesignVarBefore             int32 = -151 // DesignVariableIndex
	drawingObjectForceDynamicBefore          int32 = -156 // DynamicFlowForced
	drawingObjectLateComposeBefore           int32 = -164 // ImportedFromDXF and ComposeLate
	drawingObjectAvailableObjectsBefore      int32 = -171 // AvailableObjectsListed
	drawingObjectHyperlinkAnchorBefore       int32 = -172 // HyperlinkAnchorVariable
	drawingObjectTabOrderBefore              int32 = -177 // the tab order list
)

// A TabOrderEntry is one entry of the tab order list: the object it names and
// the position that object holds in the tab sequence.
//
// The list has no object framing of its own: a count and then that many pairs
// of words, with no version and no terminator.
type TabOrderEntry struct{ ID, Order int32 }

// ReadTabOrderList reads the counted list of tab order entries.
func ReadTabOrderList(c *Cursor) []TabOrderEntry {
	count := c.I32()
	if c.Err() != nil {
		return nil
	}
	if count < 0 || int64(count)*tabOrderEntryBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return nil
	}
	list := make([]TabOrderEntry, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		list = append(list, TabOrderEntry{ID: c.I32(), Order: c.I32()})
	}
	return list
}

// tabOrderEntryBytes is the size of one tab order entry.
const tabOrderEntryBytes = 8

// An ObjectMetadata is one reference-metadata record: one metadata value the
// object carries.
//
// It is the payload form of an OBJECT_X_METADATA row, and the columns line up
// one for one: MetadataOI is REF_OI, ValueText is VALUE_TEXT and ValueVarOI is
// VALUE_VARIABLE_OI. A repository that has both can check one against the
// other.
//
// The leading word is not an application identifier: it is the metadata OI.
type ObjectMetadata struct {
	Version Version
	// MetadataOI identifies the METADATA definition this value belongs to.
	MetadataOI int32
	// LanguageOI is the language the value is written in, referencing
	// E_LANGUAGE. It is zero on a value that is not language-specific.
	LanguageOI int32
	// ValueText is the value held literally, and ValueVarOI the variable it is
	// taken from instead. A record carries one or the other.
	ValueText  string
	ValueVarOI int32
}

// ReadObjectMetadata reads one record and leaves the cursor after its
// terminator.
func ReadObjectMetadata(c *Cursor) ObjectMetadata {
	obj := ReadObject(c, metadataRecordBase)
	m := ObjectMetadata{Version: obj.Version, MetadataOI: c.I32()}
	RequireVersion(c, ObjectMetadataVersions, obj.Version)
	if _, present := obj.Block(metadataRecordLanguageBytes); present {
		m.LanguageOI = c.I32()
	}
	if _, present := obj.Block(SizeVariable); present {
		m.ValueText = c.Text()
		m.ValueVarOI = c.I32()
	}
	obj.End()
	return m
}

// metadataRecordBase is the class base of an object metadata record, and
// metadataRecordMinBytes the smallest one: a version, an identifier and a
// terminator.
const (
	metadataRecordBase          int32 = 100
	metadataRecordMinBytes            = 12
	metadataRecordLanguageBytes int32 = 4 // block 102, the one fixed-size block
)

// A PdfBookmark is the object's bookmark entry.
//
// Kind selects where the bookmark text comes from: one takes it from a
// variable and stores that variable's identifier, zero stores the text
// inline. Any other value stores nothing further.
type PdfBookmark struct {
	Kind     int32
	EntryVar int32
	Text     string
}

const (
	pdfBookmarkFromText     int32 = 0
	pdfBookmarkFromVariable int32 = 1
)

// CornersMatchRect reports whether the corner envelope reproduces the
// bounding rectangle. It holds for objects whose geometry is its own bounding
// box, which is how a rectangle shape is stored, and fails for a free path.
func (h DrawingObjectHeader) CornersMatchRect() bool {
	minX, minY := h.Corners[0].X, h.Corners[0].Y
	maxX, maxY := minX, minY
	for _, p := range h.Corners[1:] {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	return minX == h.Rect.Left && maxX == h.Rect.Right &&
		minY == min(h.Rect.Top, h.Rect.Bottom) && maxY == max(h.Rect.Top, h.Rect.Bottom)
}
