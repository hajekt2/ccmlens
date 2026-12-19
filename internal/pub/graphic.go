package pub

import (
	"bytes"
	"encoding/binary"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The packaged graphic wrapper and its drawing-component children.
//
// A Page or Page Template Contents record does not carry a drawing object
// directly the way a Message does. It carries a wrapper with counted lists of
// drawing-component children. Each child stores its own object type and then a
// nested drawing-object record, and that nested record is a class
// internal/payload already reads: the object-type numbering is the same
// discriminator as COMPONENT.COMPTYPE, so a child of type 5 is the table the
// shared reader decodes for the design CLI. Reading a page's formatting is
// therefore routing, not new decoding.
//
// The wrapper classes describe the package container alone, so their field order
// belongs here rather than in the shared layer; the classes they nest belong to
// the shared layer and are called, not repeated. See docs/architecture.md.
//
// Three properties of this format decide the shape of the reader.
//
// The wrapper has no version gates of its own, so the stored field order below
// is the whole format.
//
// In two places the stored layout does not follow from the object type: object
// type 0x2b is stored with a draw object rather than a drawing list, and a
// draw object follows a placeholder image. So what follows a child's plain
// region is decided by the version word present there, never by the object
// type alone.
//
// The nested record has a second stored form for the whole drawing-object
// family: the package form read here, and the design repository form. Both
// forms exist in internal/payload, in separate readers, and this file calls the
// packaged one.
//
// Everything the reader cannot cross still fails the whole wrapper closed with
// a named reason. A partly walked wrapper is a desynchronised one: the position
// of every later child depends on the length of every earlier one, so a child
// this build cannot bound makes the rest of the payload unaddressable rather
// than merely unreported.
//
// Table cells compose the shared packaged text-object reader, so table wording
// joins the same child text stream as direct text boxes.

const (
	// graphicChildBase is the record type base for a drawing-component child, so
	// the record's first block ordinal is base + 2 and the block run closes on the
	// object terminator. childTail walks that run once the nested record has been
	// read, which is the check that the record ended where the format ended it.
	graphicChildBase int32 = 0x3F3
	// graphicChildVersion is the version literal the format emits. A
	// record above it is refused.
	graphicChildVersion int32 = 0x3FD
	// graphicChildMinVersion is the value below which a child's leading word is
	// treated as the object type of a pre-versioned record and the version
	// defaults to this.
	graphicChildMinVersion int32 = 0x3E8

	// The plain-field version gates, named for the field they admit.
	graphicChildEmbeddedFrom int32 = 0x3ED
	graphicChildComposeFrom  int32 = 0x3EF
	graphicChildScalar1From  int32 = 0x3EA
	graphicChildScalar2From  int32 = 0x3E9
	graphicChildScalar3From  int32 = 0x3EB
	graphicChildScalar4From  int32 = 0x3F0
	graphicChildLateFrom     int32 = 0x3F1
	graphicChildFlagFrom     int32 = 0x3F7
	graphicChildTailFrom     int32 = 0x3EC

	// composedRecordVersion is the version literal a nested drawing list writes. It is
	// the word that tells a nested drawing list from a nested drawing object, both
	// where the child's record begins and where a secondary list can follow one.
	composedRecordVersion int32 = 0x6B

	// flowControlBase and flowControlVersion are the block base and version
	// literal of a flow-control record. Its single block is written with block
	// level 0x69.
	flowControlBase    int32 = 0x67
	flowControlVersion int32 = 0x69
	flowControlBlock   int32 = 4

	// graphicListLimit bounds a declared list count. A count above it is a
	// desynchronised walk rather than a list, and reading it would spend the
	// rest of the payload before failing.
	graphicListLimit = 0xFFFF
)

// graphicChildTailBytes is the distance from the end of a child's nested record
// to the start of its declared block run: the flag word stored on every path,
// and the four scalars version 0x3ec added after it.
//
// The block run has to begin exactly this far past where the nested record ended.
func graphicChildTailBytes(version int32) int {
	if version >= graphicChildTailFrom {
		return 20
	}
	return 4
}

// A graphicChild is one drawing-component record the walk reached: what the
// record declares about itself, and where its nested drawing-object record
// starts.
//
// These are parser positions and never reach public output. They are reported
// because the word at NestedAt corroborates the plain-field layout: if a single
// field were missing, extra or mis-gated, that word would be an arbitrary payload
// word rather than a class version.
type graphicChild struct {
	ObjectType int32
	Version    int32
	NestedAt   int
	// NestedVersion is the version word the nested record opens with. A
	// negative value within the drawing-object range is the drawing-object family;
	// composedRecordVersion is a drawing list.
	NestedVersion  int32
	LogicalContent bool
	// TailWords are the four post-logical-content scalars, in wire order. Words
	// 1..3 hold approval, expiry and sequence; word 0 remains uninterpreted. These
	// are internal structural fields; public reports and design states
	// intentionally retain their current shape.
	TailWords *[4]int32
	TailAt    int
	// Texts are the text objects the child's nested record reaches, in stored
	// order. This is the wording a page places, and it is the one part of a
	// child that leaves the parser.
	Texts []*payload.TextRecord
}

// readGraphicWrapper walks one packaged graphic wrapper payload.
//
// region is the wrapper payload exactly: from the Contents prefix to the
// Block(0x6a) header that ends the record.
// The wrapper stops at the first child it cannot bound, and the second result
// names that structure. The first result contains the children reached before
// the stop. A table child can contribute its cell text, but an unsupported
// structure outside that table makes the wrapper fail closed.
func readGraphicWrapper(region []byte, wide bool) ([]graphicChild, string) {
	width := payload.NarrowChars
	if wide {
		width = payload.WideChars
	}
	w := &graphicWrapper{region: region, c: payload.NewWithWidth(region, width)}
	w.walk()
	return w.children, w.stopped
}

// graphicWrapper is one wrapper walk in progress. The cursor and the region are
// the same bytes: the cursor reads fields, and the region is indexed directly by
// the one bounded search the walk still contains.
type graphicWrapper struct {
	region                  []byte
	c                       *payload.Cursor
	children                []graphicChild
	stopped                 string
	lastChildLogicalContent bool
	lastChildTailWords      *[4]int32
	lastChildTailAt         int
}

// stop records the first reason the walk could not continue.
func (w *graphicWrapper) stop(reason string) bool {
	if w.stopped == "" {
		w.stopped = reason
	}
	return false
}

// truncated names a read that ran off the end of the wrapper payload.
func (w *graphicWrapper) truncated(what string) bool {
	return w.stop("the wrapper payload ends inside " + what)
}

// count reads one declared list count and bounds it. what names the list in the
// stop, so it reads as a sentence about the record rather than as a code.
func (w *graphicWrapper) count(what string) (int, bool) {
	value := w.c.I32()
	if w.c.Err() != nil {
		return 0, w.truncated("the count of " + what)
	}
	if value < 0 || value > graphicListLimit {
		return 0, w.stop(what + " declares " + strconv.FormatInt(int64(value), 10) +
			" entries, which no wrapper holds, so the walk is no longer aligned with the record")
	}
	return int(value), true
}

// words steps over n words whose meaning is not established.
func (w *graphicWrapper) words(n int) {
	w.c.Skip(4 * n)
}

// walk consumes the wrapper's field order.
//
// The four lists A, C, G and H hold drawing-component objects; B and D hold bare
// index words. A zero count on A or C is an absent section rather than an empty
// list: the stored layout skips the following count and the four scalars after
// it, so reading them anyway desynchronises the walk by five words.
func (w *graphicWrapper) walk() {
	c := w.c
	hasSecondaryLists := c.U32()
	// Eight scalar words follow; their meanings are not established.
	w.words(8)
	hasColorPart := c.U32()
	if c.Err() != nil {
		w.truncated("the wrapper's leading scalars")
		return
	}
	if hasColorPart != 0 {
		// The colour and draw-part section is present. Its records are not read by
		// this build.
		w.stop(graphicStopColorPart)
		return
	}

	countA, ok := w.count("list A")
	if !ok {
		return
	}
	if countA != 0 {
		if !w.childList(countA, "A") {
			return
		}
		countB, ok := w.count("list B")
		if !ok {
			return
		}
		w.words(countB)
		w.words(4)
	}

	if hasSecondaryLists != 0 {
		countC, ok := w.count("list C")
		if !ok {
			return
		}
		if countC != 0 {
			if !w.childList(countC, "C") {
				return
			}
			countD, ok := w.count("list D")
			if !ok {
				return
			}
			w.words(countD)
			w.words(4)
		}
	}

	w.words(1)
	hasFlowControl := c.U32()
	if c.Err() != nil {
		w.truncated("the wrapper scalars before the flow-control section")
		return
	}
	if hasFlowControl != 0 {
		w.words(1)
		for _, list := range [...]string{"E", "F"} {
			count, ok := w.count("flow-control list " + list)
			if !ok {
				return
			}
			for index := 0; index < count; index++ {
				if !w.flowControl(list) {
					return
				}
			}
		}
	}

	countG, ok := w.count("list G")
	if !ok {
		return
	}
	if !w.childList(countG, "G") {
		return
	}

	if hasSecondaryLists != 0 {
		countH, ok := w.count("list H")
		if !ok {
			return
		}
		if !w.childList(countH, "H") {
			return
		}
	}

	if c.Err() != nil {
		w.truncated("the wrapper's trailing lists")
		return
	}
	if c.At() != len(w.region) {
		w.stop("the wrapper walk ended " + strconv.Itoa(len(w.region)-c.At()) +
			" bytes short of the Contents block tail")
	}
}

func (w *graphicWrapper) childList(count int, list string) bool {
	for index := 0; index < count; index++ {
		if !w.child(list, index) {
			return false
		}
	}
	return true
}

// child consumes one drawing-component record.
//
// The plain-field order follows the version gates listed above. What follows
// the plain region is decided by the version word present there, for the reason
// the file comment gives.
func (w *graphicWrapper) child(list string, index int) bool {
	c := w.c
	where := "child " + strconv.Itoa(index) + " of list " + list
	objectType, version, ok := w.childPlain(where)
	if !ok {
		return false
	}

	nested := c.PeekI32()
	if c.Err() != nil || c.Remaining() < 4 {
		return w.truncated(where + "'s nested drawing-object record")
	}
	record := graphicChild{
		ObjectType: objectType, Version: version,
		NestedAt: c.At(), NestedVersion: nested,
	}
	result := readPackagedChild(c, objectType)
	record.Texts = result.Texts
	w.children = append(w.children, record)
	if result.Stopped != "" {
		return w.stop(where + ": " + result.Stopped)
	}
	readWhole := w.childTail(where, version)
	record.LogicalContent = w.lastChildLogicalContent
	record.TailWords = w.lastChildTailWords
	record.TailAt = w.lastChildTailAt
	w.children[len(w.children)-1] = record
	return readWhole
}

// childPlain consumes one drawing-component record's plain region and returns
// what the record declares about itself, leaving the cursor on the first byte
// of its nested drawing-object record.
func (w *graphicWrapper) childPlain(where string) (objectType, version int32, ok bool) {
	c := w.c
	first := c.I32()
	if c.Err() != nil {
		return 0, 0, w.truncated(where)
	}
	version, objectType = first, 0
	if first < graphicChildMinVersion {
		version, objectType = graphicChildMinVersion, first
	} else {
		objectType = c.I32()
	}
	if c.Err() != nil {
		return 0, 0, w.truncated(where)
	}
	if version > graphicChildVersion {
		return 0, 0, w.stop(where + ": " + graphicStopChildVersion + " " +
			strconv.FormatInt(int64(version), 10))
	}

	w.words(3)
	if version >= graphicChildEmbeddedFrom {
		w.words(1)
		embedded := c.I32()
		if c.Err() != nil {
			return 0, 0, w.truncated(where)
		}
		if embedded != 0 {
			// Embedded components are not read by this build; an embedded count is
			// refused with a named stop.
			return 0, 0, w.stop(where + ": " + graphicStopEmbedded + " " +
				strconv.FormatInt(int64(embedded), 10))
		}
	}
	w.words(3)
	if version >= graphicChildComposeFrom {
		w.words(2)
	}
	w.words(2)
	if version >= graphicChildScalar1From {
		w.words(1)
	}
	if version >= graphicChildScalar2From {
		w.words(1)
		if version >= graphicChildScalar3From {
			w.words(1)
			if version >= graphicChildScalar4From {
				w.words(1)
			}
			w.words(2)
		}
	}
	w.words(1)

	indexes, indexed := w.count("the index vector of " + where)
	if !indexed {
		return 0, 0, false
	}
	w.words(indexes)
	links, linked := w.count("the link list of " + where)
	if !linked {
		return 0, 0, false
	}
	// Three bare words with no object framing of their own follow.
	w.words(3 * links)

	if version >= graphicChildLateFrom {
		if version >= graphicChildFlagFrom {
			w.words(1)
		}
	}
	if c.Err() != nil {
		return 0, 0, w.truncated(where)
	}
	return objectType, version, true
}

// childTail consumes what a drawing-component record writes after the nested
// record: the logical-content flag, the four scalars version 0x3ec added after
// it, and the record's own block run.
//
// The record the flag admits is a logical page. It is a recursive, unframed
// record whose reader lives in internal/payload. The fixed four scalar words
// below always follow it.
func (w *graphicWrapper) childTail(where string, version int32) bool {
	c := w.c
	w.lastChildLogicalContent = false
	w.lastChildTailWords = nil
	w.lastChildTailAt = 0
	if c.I32() != 0 {
		w.lastChildLogicalContent = true
		if c.Err() != nil {
			return w.truncated(where + "'s logical-content flag")
		}
		logical := payload.ReadPackagedLogicalObject(c)
		if c.Err() != nil {
			stop := logical.Stopped
			if stop == "" {
				stop = graphicStopLogicalObject
			}
			return w.stop(where + ": " + stop)
		}
	}
	if graphicChildTailBytes(version) > 4 {
		w.lastChildTailAt = c.At()
		words := [4]int32{c.I32(), c.I32(), c.I32(), c.I32()}
		if c.Err() != nil {
			return w.truncated(where + "'s four tail scalars")
		}
		w.lastChildTailWords = &words
	}
	for ordinal := graphicChildBase + 2; ordinal <= version; ordinal++ {
		if c.I32() != ordinal {
			if c.Err() != nil {
				return w.truncated(where + "'s block run")
			}
			return w.stop(where + ": " + graphicStopBlockRun + " " +
				strconv.FormatInt(int64(ordinal), 10))
		}
		size := c.I32()
		if c.Err() != nil {
			return w.truncated(where + "'s block run")
		}
		if size < 0 || size > int32(c.Remaining()) {
			return w.stop(where + ": " + graphicStopBlockSize)
		}
		c.Skip(int(size))
	}
	if c.U32() != objectTerminator {
		if c.Err() != nil {
			return w.truncated(where + "'s terminator")
		}
		return w.stop(where + ": " + graphicStopChildTerminator)
	}
	return true
}

// A packagedChildResult is what one child's nested record produced. The flags
// record whether the record was a drawing list, whether the base part and the
// derived part were read, and what wording came out.
type packagedChildResult struct {
	ComposedRecord bool
	BaseRead       bool
	BaseVersion    int32
	DerivedRead    bool
	Table          *payload.PackagedTableRecord
	// Secondary reports the drawing list a drawing component can store after
	// the primary object.
	Secondary bool
	Texts     []*payload.TextRecord
	Stopped   string
}

// readPackagedChild reads one child's nested record and leaves the cursor on
// the byte after it.
//
// The form is chosen by the version word present rather than by object type,
// for the reason the file comment gives: the stored bytes decide it. The same
// rule decides whether a secondary drawing list follows the primary object.
func readPackagedChild(c *payload.Cursor, objectType int32) packagedChildResult {
	var out packagedChildResult
	if c.PeekI32() == composedRecordVersion {
		out.ComposedRecord = true
		list := payload.ReadComposedRecord(c)
		out.Texts = append(out.Texts, list.Texts...)
		if c.Err() != nil {
			out.Stopped = list.Stopped
			if out.Stopped == "" {
				out.Stopped = graphicStopComposedRecord
			}
		}
		return out
	}

	base := payload.ReadPackagedDrawingObject(c)
	if c.Err() != nil {
		out.Stopped = base.Stopped
		if out.Stopped == "" {
			out.Stopped = graphicStopPackagedBase
		}
		return out
	}
	out.BaseRead = true
	out.BaseVersion = int32(base.Version)
	derived := payload.ReadPackagedDerived(c, objectType, out.BaseVersion)
	if derived.TextBox != nil {
		out.Texts = append(out.Texts, &derived.TextBox.Text)
		out.Texts = append(out.Texts, derived.TextBox.Embedded...)
	}
	if derived.Table != nil {
		out.Table = derived.Table
		out.Texts = append(out.Texts, derived.Table.Texts...)
	}
	if c.Err() != nil {
		out.Stopped = derived.Stopped
		if out.Stopped == "" {
			out.Stopped = graphicStopPackagedDerived
		}
		return out
	}
	out.DerivedRead = true

	if c.PeekI32() == composedRecordVersion {
		out.Secondary = true
		var list payload.ComposedRecord
		if objectType == payload.PackagedTypeTable {
			list = payload.ReadComposedRecordForTable(c)
		} else {
			list = payload.ReadComposedRecord(c)
		}
		out.Texts = append(out.Texts, list.Texts...)
		if c.Err() != nil {
			out.Stopped = list.Stopped
			if out.Stopped == "" {
				out.Stopped = graphicStopSecondaryList
			}
		}
	}
	return out
}

// flowControl steps over one flow-control record.
//
// This is the one place the walk still searches. A flow-control record writes
// its version, plain fields whose order is not decoded, then a single four-byte
// block at level 0x69 and the terminator. The plain region varies in length, so
// it cannot be stepped over by a constant. The record is located by its own
// declared framing instead - the same technique findContentsTail uses for the
// enclosing Contents record - and the version word, the block ordinal, the
// block's declared size and the terminator all have to agree before a position
// is accepted.
func (w *graphicWrapper) flowControl(list string) bool {
	c := w.c
	where := "a flow-control record of list " + list
	if c.I32() != flowControlVersion || c.Err() != nil {
		return w.stop(where + ": " + graphicStopFlowVersion)
	}
	var header [8]byte
	binary.LittleEndian.PutUint32(header[0:], uint32(flowControlBase+2))
	binary.LittleEndian.PutUint32(header[4:], uint32(flowControlBlock))
	for at := c.At(); at < len(w.region); {
		relative := bytes.Index(w.region[at:], header[:])
		if relative < 0 {
			break
		}
		at += relative
		end := at + 8 + int(flowControlBlock)
		if end+4 <= len(w.region) && u32(w.region, end) == objectTerminator {
			c.Seek(end + 4)
			return c.Err() == nil || w.truncated(where)
		}
		at++
	}
	return w.stop(where + ": " + graphicStopFlowRun)
}

// The named reasons a wrapper walk fails closed. Each is a structure this build
// does not read, and each has a named stored-format contract.
const (
	graphicStopColorPart = "the wrapper's colour and draw-part section is present, and its two colour " +
		"records and its drawing-list part record are not read by this build"
	graphicStopChildVersion = "the child record's version is past the newest version this build reads:"
	graphicStopEmbedded     = "the child declares embedded components, whose record is not read by this " +
		"build; the declared count is"
	graphicStopComposedRecord  = "the child's nested drawing list did not read whole"
	graphicStopPackagedBase    = "the child's packaged drawing-object base class did not read whole"
	graphicStopPackagedDerived = "the child's packaged derived drawing-object class did not read whole"
	graphicStopSecondaryList   = "the drawing list the child writes after its drawing object did not read whole"
	graphicStopLogicalObject   = "the child carries a logical-content object after its nested record, and " +
		"this build cannot bound that record"
	graphicStopBlockRun        = "the child's nested record does not end where its block run begins; the walk expected the packaged component record's block run, block"
	graphicStopBlockSize       = "a block of the child declares more bytes than the wrapper payload holds"
	graphicStopChildTerminator = "the child's block run is not followed by the object terminator"
	graphicStopFlowVersion     = "the record does not open with the version the flow-control record is written with"
	graphicStopFlowRun         = "no position in the remaining payload carries the block and terminator " +
		"a flow-control record ends with"
)
