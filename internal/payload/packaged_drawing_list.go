package payload

import "strconv"

// ComposedRecord, the composed-output record a package stores beside its design
// objects.
//
// The record carries a version and an inline array of ComposedPart records - the
// count and stride are fixed - and optionally one Readability object. It holds
// no drawing object, so nothing in it recurses back into the drawing-object
// family except through a ComposedPart. A ComposedRecord can hold one instead of a
// drawing object, and a drawing object can be followed by a second one, so a
// reader of the packaged wrapper needs this class before it can bound either.
//
// The part kind is a discriminator: the reader reads thirteen kinds, and any
// other kind is reported by its number rather than guessed at, because the
// discriminator establishes the kind and not the layout behind it.

// The class versions and bases of the ComposedRecord family.
const (
	// ComposedRecordVersion is the literal the composed record stores.
	ComposedRecordVersion int32 = 107
	// ComposedRecordBase is the class base of the composed record.
	ComposedRecordBase int32 = 0x6a
	// ReadabilityVersion is the literal the readability record stores, and
	// readabilityGroups by readabilityWords the three ten-word statistic groups
	// stored after the object's own terminator.
	ReadabilityVersion int32 = 101
	readabilityGroups        = 3
	readabilityWords         = 10
	// ComposedPartVersion is the literal a composed part stores, and
	// ComposedPartCompactVersion the compact pair stored inline for one slot form
	// instead of as a full composed-part record.
	ComposedPartVersion        int32 = 160
	ComposedPartCompactVersion int32 = 115
	// composedTextBoxVersion and composedTableVersion are the literals the two composed classes a
	// ComposedPart can nest store.
	composedTextBoxVersion int32 = 121
	composedTableVersion   int32 = 117
	composedTextBoxBase    int32 = 110
	composedTableBase      int32 = 109
	// composedTextBoxNoRecords is the value the last-format index carries when the
	// record array is empty. Adding one to it would ask for 65,536 records.
	composedTextBoxNoRecords uint16 = 0xFFFF
	// hyperlinkRecordMaxVersion is the supported version of the link-info record,
	// which is stored with either sign.
	hyperlinkRecordMaxVersion int32 = 102
)

// A ComposedRecord is one composed-output record.
//
// The four leading members and the reserved word are carried raw; their
// meanings are not established.
type ComposedRecord struct {
	Version Version
	Field1  int32
	Field2  int32
	Field3  int32
	// Readability is the reading-difficulty statistics the list can carry.
	Readability *Readability
	// Parts are the inline ComposedPart slots, in stored order.
	Parts []ComposedPart
	// Field4, Field5, Field6 and Field7 are the fixed tail after them.
	Field4, Field5, Field6, Field7 int32
	// Texts are the composed text objects reached through the parts, in stored
	// order. A ComposedRecord is where a table's or a text box's composed wording lands,
	// so this is what makes a list worth reading rather than only crossing.
	Texts []*TextRecord
	// End is the offset after the object's terminator, zero when the reader
	// stopped, and Stopped names what it could not cross.
	End     int
	Stopped string
}

// A Readability is the object a ComposedRecord can own: three groups of ten
// statistics, stored after the object's own terminator rather than before it.
type Readability struct {
	Version Version
	Groups  [readabilityGroups][readabilityWords]int32
}

// A ComposedPart is one slot of a ComposedRecord's inline array.
//
// Kind is the part-type byte. The type's labels are not established, so the
// code is carried as the number it is.
type ComposedPart struct {
	Version Version
	Kind    uint8
	// Compact reports the inline five-byte slot stored by the composed record
	// itself instead of as a full composed-part record. It carries no common
	// suffix.
	Compact bool
	// TextBox and Table are the two composed classes a part can nest.
	TextBox *ComposedTextBox
	Table   *ComposedTable
	// Hyperlink is the record the common suffix can carry.
	Hyperlink *HyperlinkRecord
	Field1    int32
}

// A HyperlinkRecord is the link record a ComposedPart, a ComposedTextBox or a ComposedTable can
// carry.
type HyperlinkRecord struct {
	Version Version
	Field1  int32
	Field2  int32
	Field3  int32
	// Target is the destination, stored as a half-word length and that many
	// UTF-16 code units regardless of the archive's character width.
	Target string
	Field4 int32
	// Anchor and Window are the two length-prefixed strings newer versions
	// store.
	Anchor, Window string
}

// ReadComposedRecord reads one composed-output record and leaves the cursor after
// its terminator.
func ReadComposedRecord(c *Cursor) ComposedRecord {
	return readComposedRecord(c, false)
}

// ReadComposedRecordForTable reads the same record with the fail-closed boundary
// policy used by the packaged table cursor.
func ReadComposedRecordForTable(c *Cursor) ComposedRecord {
	return readComposedRecord(c, true)
}

func readComposedRecord(c *Cursor, rejectUnsupportedTableParts bool) ComposedRecord {
	var l ComposedRecord
	obj := ReadObject(c, ComposedRecordBase)
	l.Version = obj.Version
	if int32(l.Version) != ComposedRecordVersion {
		c.FailWith(ErrVersion, "a drawing list at a version other than the supported 107")
		l.Stopped = "a drawing list at a version other than the supported 107"
		return l
	}
	l.Field1 = c.I32()
	l.Field2 = c.I32()
	count := c.I32() // The number of ComposedPart slots.
	l.Field3 = c.I32()
	if c.Err() != nil || count < 0 || int64(count)*composedPartMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		l.Stopped = "a drawing list part count the payload cannot hold"
		return l
	}
	if presence := c.U8(); presence != 0 {
		readability := readReadability(c)
		l.Readability = &readability
		if c.Err() != nil {
			l.Stopped = "a drawing list's reading-difficulty statistics"
			return l
		}
	}
	if c.U32() != 0 {
		c.Fail(ErrMismatch)
		l.Stopped = "a drawing list reserved word that is not zero"
		return l
	}
	l.Parts = make([]ComposedPart, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		part := readComposedPart(c, &l, rejectUnsupportedTableParts)
		l.Parts = append(l.Parts, part)
		if c.Err() != nil {
			if l.Stopped == "" {
				l.Stopped = "a drawing list part"
			}
			return l
		}
	}
	l.Field4 = int32(c.U8())
	l.Field5 = c.I32()
	l.Field6 = c.I32()
	l.Field7 = int32(c.U16())
	obj.End()
	if c.Err() != nil {
		if l.Stopped == "" {
			l.Stopped = "a drawing list's fixed tail"
		}
		return l
	}
	l.End = c.At()
	return l
}

// composedPartMinBytes is the smallest a slot can be: the compact form's version
// word and type byte.
const composedPartMinBytes = 5

// readReadability reads the readability object.
//
// The object stores its terminator before its statistics rather than after
// them, so the framing layer cannot close it and the order is stated here.
func readReadability(c *Cursor) Readability {
	var r Readability
	r.Version = Version(c.I32())
	if int32(r.Version) != ReadabilityVersion {
		c.FailWith(ErrVersion, "a readability record at a version other than the supported 101")
		return r
	}
	if c.U32() != Terminator {
		c.Fail(ErrMismatch)
		return r
	}
	for group := range r.Groups {
		for word := range r.Groups[group] {
			r.Groups[group][word] = c.I32()
		}
	}
	return r
}

// readComposedPart reads one slot. list receives any composed text the part
// reaches, so a caller sees the wording in stored order without walking the
// part tree itself.
func readComposedPart(c *Cursor, list *ComposedRecord, rejectUnsupportedTableParts bool) ComposedPart {
	var p ComposedPart
	p.Version = Version(c.I32())
	p.Kind = c.U8()
	if c.Err() != nil {
		return p
	}
	if int32(p.Version) == ComposedPartCompactVersion {
		// The inline slot stored by the composed record itself. It returns after
		// those five bytes and carries none of the common suffix.
		if p.Kind != 0 {
			c.Fail(ErrMismatch)
			list.Stopped = "a compact drawing-list slot whose discriminator is not zero"
			return p
		}
		p.Compact = true
		return p
	}
	if int32(p.Version) != ComposedPartVersion {
		c.FailWith(ErrVersion, "a drawing-list part at a version other than the supported 160")
		list.Stopped = "a drawing-list part at a version other than the supported 160"
		return p
	}

	switch p.Kind {
	case 0: // Empty body case.
	case 1:
		readComposedPartText(c, list)
	case 2:
		readComposedPartPairs(c, list)
	case 3: // Part kind 3.
		c.Skip(4 * 4)
		c.Skip(4)     // four bytes
		c.Skip(5 * 4) // five widened or direct words
	case 4:
		readComposedPartRule(c, list)
	case 5:
		readComposedPartShading(c, list)
	case 6: // Type 6 part.
		readComposedPartType6(c, list)
	case 7:
		readComposedPartCharacters(c, list)
	case 11: // Text-box part.
		box := readComposedTextBox(c, list, rejectUnsupportedTableParts)
		p.TextBox = &box
	case 12: // Table part.
		table := readComposedTable(c, list, rejectUnsupportedTableParts)
		p.Table = &table
	case 23: // Part kind 23.
		c.Skip(2*4 + 1)
	case 30: // Part kind 30.
		c.Skip(4 * 4)
		c.Skip(3)
		c.Skip(2 * 4)
		c.Skip(4) // a signed byte stored as a word
	case 34: // Part kind 34.
		c.Skip(2 * 4)
	case 37: // Part kind 37.
		c.Skip(4 + 1)
	case 40: // Part kind 40.
		c.CountedText()
		c.Skip(4 * 4)
		c.Skip(2)
		c.Skip(4)
		c.Skip(3 * 2)
	case 42:
		readComposedPartResource(c, list)
	default:
		c.Fail(ErrMismatch)
		list.Stopped = boundaryComposedRecordPartKind + ": " + strconv.Itoa(int(p.Kind))
		return p
	}
	if c.Err() != nil {
		if list.Stopped == "" {
			list.Stopped = "a drawing-list part body of discriminator " + strconv.Itoa(int(p.Kind))
		}
		return p
	}

	// The common suffix every ordinary part kind shares.
	if presence := c.U32(); presence != 0 {
		if rejectUnsupportedTableParts {
			c.Fail(ErrMismatch)
			list.Stopped = boundaryComposedRecordHyperlink
			return p
		}
		info := readHyperlinkRecord(c)
		p.Hyperlink = &info
		if c.Err() != nil {
			list.Stopped = "a drawing-list part hyperlink record"
			return p
		}
	}
	p.Field1 = c.I32()
	return p
}

// readComposedPartText reads discriminator 1: two half-word counts, archive-width raw text, fixed-width entries, a fixed suffix and two flag-gated record lists.
func readComposedPartText(c *Cursor, list *ComposedRecord) {
	entries := int(c.U16())
	characters := int(c.U16())
	if c.Err() != nil {
		return
	}
	if characters < 0 || characters*c.CharBytes() > c.Remaining() {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part text length the payload cannot hold"
		return
	}
	c.Skip(characters * c.CharBytes())
	if entries*composedPartTextEntryBytes > c.Remaining() {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part text entry count the payload cannot hold"
		return
	}
	c.Skip(entries * composedPartTextEntryBytes)
	c.Skip(4)
	flags := c.U8()
	c.Skip(1)
	c.Skip(4)
	c.Skip(4)         // a signed byte stored as a word
	if flags&4 != 0 { // First optional record list flag.
		if !readComposedPartRecords(c, list, composedPartTextOptionalBytes, "the first optional list of a drawing-list part text") {
			return
		}
	}
	if flags&8 != 0 { // Second optional record list flag.
		readComposedPartRecords(c, list, composedPartTextSixWordBytes, "the second optional list of a drawing-list part text")
	}
}

// The fixed record widths inside discriminator 1.
const (
	composedPartTextEntryBytes    = 13 // u32, u32, u16, u8, u16
	composedPartTextOptionalBytes = 11 // u32, u32, u16, u8
	composedPartTextSixWordBytes  = 24 // six u32
)

// readComposedPartRecords reads a signed count and that many fixed-width records.
func readComposedPartRecords(c *Cursor, list *ComposedRecord, width int, what string) bool {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*int64(width) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		list.Stopped = what + " declares more entries than the payload holds"
		return false
	}
	c.Skip(int(count) * width)
	return c.Err() == nil
}

// readComposedPartPairs reads discriminator 2.
func readComposedPartPairs(c *Cursor, list *ComposedRecord) {
	if !readComposedPartRecords(c, list, 8, "the pair list of a drawing-list part") {
		return
	}
	c.Skip(4 * 4)
	c.Skip(4) // a signed byte stored as a word
	c.Skip(1)
}

// readComposedPartType6 reads part kind 6. Its first optional record is a
// link-info record, followed by the counted string list and the counted pair
// list.
func readComposedPartType6(c *Cursor, list *ComposedRecord) {
	c.Skip(1) // Skipped byte.
	c.Skip(2) // Skipped half word.
	c.Skip(4 * 4)
	optionalInfo := c.U32() != 0
	if optionalInfo {
		readHyperlinkRecord(c)
	}

	entries := c.U32() // Entry count.
	if uint64(entries) > uint64(c.Remaining()/5) {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part discriminator 6 entry count the payload cannot hold"
		return
	}
	for range entries {
		c.Text() // The entry's first string.
		if c.U32() != 0 {
			c.Text() // The optional second string.
		}
	}
	c.Skip(1) // The optional structure's leading byte.

	if optionalInfo {
		pairs := c.I32() // Pair count.
		if pairs < 0 || int64(pairs)*8 > int64(c.Remaining()) {
			c.Fail(ErrMismatch)
			list.Stopped = "a drawing-list part discriminator 6 pair count the payload cannot hold"
			return
		}
		c.Skip(int(pairs) * 8) // Pair entries.
		if pairs > 0 {
			return // A non-empty pair list ends the part.
		}
	}
	c.Skip(4) // Zero word for an empty or absent value.
}

// readComposedPartRule reads discriminator 4.
func readComposedPartRule(c *Cursor, list *ComposedRecord) {
	pairs := int(c.U16())
	if c.Err() != nil || pairs*8 > c.Remaining() {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part rule pair count the payload cannot hold"
		return
	}
	c.Skip(pairs * 8)
	c.Skip(3)
	c.Skip(6 * 4) // the mixed word and widened-byte run
	c.Skip(4)     // the widened word
	c.Skip(1)
	c.Skip(2)
	c.Skip(1)
	if c.U8() == 0 {
		return
	}
	// The optional detail record.
	c.Skip(1)
	details := int(c.U16())
	if c.Err() != nil || details*composedPartRuleDetailBytes > c.Remaining() {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part rule detail count the payload cannot hold"
		return
	}
	c.Skip(details * composedPartRuleDetailBytes)
	c.Skip(4)  // one word
	c.Skip(16) // two doubles
}

// composedPartRuleDetailBytes is one detail record: a widened signed byte, a word
// and a double.
const composedPartRuleDetailBytes = 16

// readComposedPartShading reads discriminator 5.
func readComposedPartShading(c *Cursor, list *ComposedRecord) {
	c.Skip(8 * 4) // the eight leading words
	for i := 0; i < 3; i++ {
		ReadColor(c)
	}
	c.Skip(4) // four bytes
	bytes := c.U32()
	selector := c.I32()
	c.Skip(2 * 4)
	if c.Err() != nil {
		return
	}
	// The raw body is stored only when its count is non-zero and the absolute selector is not 11.
	if bytes != 0 && abs32(selector) != 11 {
		if int64(bytes) > int64(c.Remaining()) {
			c.Fail(ErrMismatch)
			list.Stopped = "a drawing-list part shading body the payload cannot hold"
			return
		}
		c.Skip(int(bytes))
	}
	c.Skip(4)
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*composedPartShadingEntryBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part shading entry count the payload cannot hold"
		return
	}
	for i := int32(0); i < count && c.Ok(); i++ {
		c.Text()
		c.Skip(4)
		if c.U32() != 0 {
			c.Text()
		}
	}
	c.Skip(4)
	ReadColor(c)
	c.Skip(1)
	if c.U32() != 0 {
		ReadColor(c)
		c.Skip(2 * 4)
	}
}

// composedPartShadingEntryBytes is the smallest entry: an empty string's length
// byte, a word and a presence word.
const composedPartShadingEntryBytes = 9

// readComposedPartCharacters reads discriminator 7. Its character count is the sum of two words and two half-words in the record.
func readComposedPartCharacters(c *Cursor, list *ComposedRecord) {
	kind := c.I32()
	c.Skip(4)
	first := c.I32()
	second := c.I32()
	third := int32(c.U16())
	fourth := int32(c.U16())
	if kind == 3 || kind == 4 {
		c.Skip(4)
	}
	if c.Err() != nil {
		return
	}
	total := int64(first) + int64(second) + int64(third) + int64(fourth)
	if total < 0 || total*int64(c.CharBytes()) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		list.Stopped = "a drawing-list part character count the payload cannot hold"
		return
	}
	c.Skip(int(total) * c.CharBytes())
}

// readComposedPartResource reads discriminator 42: a byte, a widened signed byte, a half word, three archive-selected counted strings, a word and an optional nested structure.
func readComposedPartResource(c *Cursor, list *ComposedRecord) {
	c.Skip(1)
	c.Skip(4)
	c.Skip(2)
	c.CountedText() // the resource name
	c.CountedText() // the display name
	c.Skip(4)
	c.CountedText() // the resource path
	c.Skip(4)
	if c.Err() != nil {
		return
	}
	if c.U32() != 0 {
		c.Fail(ErrMismatch)
		list.Stopped = boundaryComposedRecordResource
	}
}

// readHyperlinkRecord reads one link record.
//
// The record stores its terminator directly after its fields rather than
// opening a block run, so its version word is read here and the terminator
// checked here rather than through the framing layer.
func readHyperlinkRecord(c *Cursor) HyperlinkRecord {
	var h HyperlinkRecord
	h.Version = Version(c.I32())
	if abs32(int32(h.Version)) > hyperlinkRecordMaxVersion {
		c.FailWith(ErrVersion, "a hyperlink record past the version this build reads, 102")
		return h
	}
	h.Field1 = c.I32()
	h.Field2 = c.I32()
	h.Field3 = int32(c.U16())
	length := int(c.U16())
	h.Field4 = c.I32()
	if c.Err() != nil {
		return h
	}
	if length*2 > c.Remaining() {
		c.Fail(ErrMismatch)
		return h
	}
	body := c.Bytes(length * 2)
	if body != nil {
		if value, ok := DecodeUTF16(body); ok {
			h.Target = value
		} else {
			c.Fail(ErrEncoding)
			return h
		}
	}
	if int32(h.Version) > hyperlinkRecordAnchorAfter {
		h.Anchor = c.Text()
		h.Window = c.Text()
	}
	if c.U32() != Terminator {
		c.Fail(ErrMismatch)
	}
	return h
}

// hyperlinkRecordAnchorAfter is the version above which the record carries its
// two length-prefixed strings.
const hyperlinkRecordAnchorAfter int32 = 101
