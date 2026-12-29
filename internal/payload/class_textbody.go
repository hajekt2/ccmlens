package payload

import "unicode/utf16"

// TextRecord is the text a document composes: the characters, the per-character
// formatting index, the formatting runs and the paragraph values that go with
// them. It is the largest class in the family and stands behind three COMPTYPEs
// at once - 15 as a payload of its own, 14 through its derived form, and 5
// because a table cell contains one.
//
// Its class base is 84 and its version is 113. The reader follows the ordered
// field declaration in class_textbody_schema.go: a version, twenty-five words
// and two colours lead the record, followed by its width, height and four
// margins.
// Two things about the class are unusual. It is the only class whose plain
// fields continue after its blocks: blocks 86 through 94 are followed by five
// more words and two counted lists, so the block walk is explicit here rather
// than left to Object.End. And between its styles list and block 86 sits an
// accessibility record with its own version and gates; its field declaration is
// textAccessibilityFields in class_textbody_schema.go.

// TextRecordBase is the class base. The first block ordinal is base + 2.
const TextRecordBase int32 = 84

// TextRecordVersion is the version every stored payload carries. It is the word
// a paragraph payload leads with and the word a drawing object's derived
// section leads with when what follows is a text flow, which is how the reader
// tells those two families apart.
const TextRecordVersion int32 = 113

// CanonicalLayoutScale is the fixed numerator used for measurements published
// as design-state layout units. Repository text payloads carry 1000 here, but
// package Message payloads can carry a source-specific value such as 300 or
// 96. Those values describe the source representation; they are not a stable
// unit for comparing the two emitted documents.
const CanonicalLayoutScale int32 = 1000

// A TextRecord is one text-body record.
type TextRecord struct {
	Version Version
	// Words are the plain scalars of the leading run, in stored order.
	Words []int32
	// FillColor and LineColor are the two nested colours in the leading run.
	FillColor, LineColor Color
	// ColumnWidth, ColumnPenWidth, ColumnPenStyle and GutterSize are the column
	// width, weight, style and gutter size words.
	ColumnWidth, ColumnPenWidth, ColumnPenStyle, GutterSize int32
	// BalanceColumns, HideEmpty, OverrideMargins, XYFontScaling and FixedHeight are
	// the five boolean words.
	BalanceColumns, HideEmpty, OverrideMargins, XYFontScaling, FixedHeight int32
	// WidowOrphan is the stored widow-orphan value. Kerning is the kerning flag
	// and KerningPointWord the kerning point word.
	WidowOrphan, Kerning, KerningPointWord int32
	// KernPointOffset and UnicodeBlockOffset are the payload offsets of those
	// fields.
	KernPointOffset, UnicodeBlockOffset int
	// Width and Height are the stored width and height the text flow's
	// dimensions come from.
	Width, Height int32
	// WidthOffset is the payload offset of the width word.
	WidthOffset int
	// BlockCount is a raw stored member distinct from the counted ParagraphFormats list
	// and from the number of body block controls.
	BlockCount int32
	// Columns is the number of text columns.
	Columns int32
	// LayoutScale and DesignResolution convert stored measurements in design units
	// to source layout units by multiplying by the first and dividing by the
	// second. The shared design-state projection replaces that source-specific
	// numerator with CanonicalLayoutScale before publishing lu.
	LayoutScale, DesignResolution int32
	// DeviceResolution is the device resolution member; it is not a
	// discriminator.
	DeviceResolution int32
	// RotationSin and RotationCos are the two doubles after the leading run.
	RotationSin, RotationCos float64
	// MarginTop, MarginLeft, MarginBottom and MarginRight are the four stored
	// margins, in stored order: the first horizontal margin is the left one.
	MarginTop, MarginLeft, MarginBottom, MarginRight int32
	// ParagraphFormats is the counted list of paragraph formatting records.
	ParagraphFormats []ParagraphFormat
	// Colors is the counted list of colours after them.
	Colors []Color
	// Body is the text itself: a character count and that many characters.
	Body string
	// bodyUnits is the same body in the UTF-16 code-unit domain used by Index.
	// It is populated while the bytes are read so BodyContent does not have to
	// decode Body back into this representation before every control walk.
	bodyUnits []uint16
	// BodyChars is the count controlling the byte-flag array.
	// It need not equal the independently stored body or code-stream count.
	BodyChars int32
	// BodyStreamChars is the later character-stream unit count.
	BodyStreamChars int32
	// Index is the body's independently counted control track. See the
	// block comment on BodyContent.
	Index []int32
	// IndexStart is the payload offset of the first word of Index, which is what
	// a caller needs to report a control's position.
	IndexStart int
	// Runs is the counted list of laid-out line runs. Its Start is a line start
	// in character units; Length, Word1 and Word3 are vertical words, not
	// character or formatting lengths. The literal runs of BodyContent carry the
	// formatting, one run per font and colour selector.
	Runs []TextRun
	// Positions and Styles are the two counted lists the class ends its plain
	// run with.
	Positions []TextPosition
	Styles    []TextStyle
	// Accessibility is the record read between the styles list and the first
	// block.
	Accessibility TextAccessibility
	// Rules is block 88, the variable sequence of usage-rule records. The records
	// are self-framed and the block has no separate count.
	Rules       []ComponentRule
	RulesOffset int
	// RuleIncludes is block 93, the rule-includes word sequence. Normal CONTENT
	// can carry this sequence even when Rules is empty because block 88 is
	// populated only in the text-body rule form.
	RuleIncludes       []int32
	RuleIncludesOffset int
	// VariableDataIndices is block 90, a list of variable data indices, one word
	// each.
	VariableDataIndices       []int32
	VariableDataIndicesOffset int
	// CPIEnabledRaw and CharacterSpacing are the two plain words stored in fixed
	// block 92. The first is published as a JSON boolean using zero/nonzero
	// semantics, and the raw value is kept beside it.
	CPIEnabledRaw          int32
	CPIEnabledOffset       int
	CharacterSpacing       int32
	CharacterSpacingOffset int
	HasCPI                 bool
	Block92Words           [2]int32
	Block92WordsOffset     int
	// RevisionBlock is the stored body of block 94. Its leading word selects the
	// layout. The reader reads the first marker word and, for the -94 envelope,
	// the second marker word. It reads a revision list when the list's bounded
	// envelope is complete, together with the mode-0 reference entries. Any other
	// list layout or mode is rejected.
	RevisionBlock           []byte
	RevisionBlockOffset     int
	RevisionMarker          int32
	HasRevisionMarker       bool
	RevisionMode            int32
	RevisionReferenceValues []int32
	RevisionList            *RevisionList
	RevisionOpaqueTail      []byte
	// RevisionMarks and Flows are the two counted lists among the plain fields
	// that follow the last block.
	RevisionMarks []TextRevisionMark
	Flows         []TextFlow
	// UnicodeScript and UnicodeDigits are the script and digits selectors from
	// block 87.
	UnicodeScript, UnicodeDigits int32
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset after the object's terminator.
	End int
}

// RevisionList is the revision list stored in block 94 when the marker is -94
// and the mode is 0. It stores a version, an entry count, either raw values or
// variable-OI-prefixed nested entries, and the terminator. The values and the
// nested entry members have no established meaning, so the reader keeps them
// raw with their offsets.
type RevisionList struct {
	Version int32
	Values  []int32
	Entries []RevisionReferenceEntry
}

// RevisionReferenceEntryBase is the archive class base of the nested entry
// record. Version 105 therefore carries blocks 102 through 105.
const RevisionReferenceEntryBase int32 = 100

// RevisionReferenceEntry is the nested entry record. It stores class version
// 0x69, three plain values, blocks 102 through 105, and the object terminator.
//
// Author and Timestamp are the user name and the time the revision is
// recorded with. The timestamp is an OLE automation date. Word1 has no
// established meaning.
type RevisionReferenceEntry struct {
	VariableOI int32
	Version    int32
	Word1      int32
	// Author is the user name the revision is attributed to. It is a word-counted
	// run of characters without the 0xfffe width tag a counted string carries.
	Author string
	// Timestamp is the moment the revision was recorded, as an OLE automation
	// date: days since 1899-12-30, so the whole part is the calendar date and
	// the fraction is the time of day.
	Timestamp float64

	Block102Word  int32
	Block103Words []int32
	Block104Texts []string
	Block105Word  int32

	Start            int
	VariableOIOffset int
	Word1Offset      int
	AuthorOffset     int
	TimestampOffset  int
	Block102Offset   int
	Block103Offset   int
	Block104Offset   int
	Block105Offset   int
	End              int
}

// A TextAccessibility is the record read next to the text body.
//
// Its gates are its own - 2, 3, 9 to 13, 16, 26, 29, 34, 37, 38, 40, 43, 75,
// 77 and 84, tested against the record's own version rather than the text
// body's - and every one of them is taken at current versions.
//
// PerCharacter's byte count is the text record's BodyChars, stored outside this
// record. That count is independent of the counted Body string and of the
// control-track count. The bytes are kept opaque.
// The record reads: a name, three words, the per-character array, three more
// words, the hyperlinks, a word and a counted list of rule identifiers, the
// revision notes, a fixed run, two more counted lists, and the live-control
// property sets.
type TextAccessibility struct {
	// Start is the payload offset the record begins at, which is what a caller
	// needs to slice the record back out for comparison.
	Start        int
	Text         string
	Word1        int32
	Word2        int32
	Word2Offset  int
	HasWord2     bool
	Word3        int32
	PerCharacter []byte
	// PerCharacterOffset is the payload offset of PerCharacter's first byte.
	// The array has no count of its own, so its bytes are contiguous from here.
	PerCharacterOffset int
	Word4Offset        int
	Word4              int32
	Word5              int32
	Word6              int32
	// Links is the counted list of the text's hyperlinks, each with its target
	// and a nested object of its own.
	Links []TextLink
	// Word7, Referenced, Middle, Word9, Field10 and Marked are the fields after
	// the links, in stored order. Referenced and Marked are counted lists of
	// single-word identifiers, and everything else is a fixed run. Word9 has no
	// established meaning.
	Word7      int32
	Referenced []int32
	// Notes is the list of revision notes between the two.
	Notes []TextNote
	// Word8 and Scheme are the value-gated pair after them: the colour scheme
	// is in the stream only when the word is not zero.
	Word8  int32
	Scheme *ColorScheme
	// Middle is the fixed run after the notes.
	MiddleOffset int
	Middle       []int32
	Word9        int32
	Field10      int32
	Marked       []int32
	// Field11 and Slots are the last counted list, whose records are fixed at
	// ninety-six bytes.
	Field11 int32
	Slots   []TextSlot
	// Field12 is the last plain field, and LiveControlProperties the live-control
	// property sets the record ends with. They are the two fields behind the gates
	// at 77 and 84.
	Field12               int32
	LiveControlProperties []LiveControlProperties
}

// textAccMiddleWords is the fixed run between the note records and the next
// counted list.
const textAccMiddleWords = 3

// liveControlPropertiesMinBytes is the smallest a live-control property set can be: a
// version word and a terminator.
const liveControlPropertiesMinBytes = 8

// textSlotBytes is a slot record's size: twelve words, a nested object, and
// eight more words. It is fixed at every supported version, so a reader that
// misses the list is always a multiple of ninety-six bytes short.
const textSlotBytes = 12*4 + 16 + 8*4

// A TextSlot is one entry of the counted list that ends the accessibility
// record.
//
// The leading words are the serialized embedded-object fields in stored order:
// child type, reference ID, lower-left coordinates, height, width, embed
// method, signed offsets, anchor, line weight, and the slot marker. The nested
// object at version 101 carries the line color, and the eight trailing words
// are the embedded-object members: three flags, the clear enum, and four
// margins.
type TextSlot struct {
	// Start is the byte offset of this slot in the containing accessibility
	// record. It is structural provenance for consumers that own the slot's
	// bounded prefix; it does not select a layout.
	Start    int
	Words    [textSlotLeadWords]int32
	Version  Version
	Fields   [2]int32
	Trailing [textSlotTrailWords]int32
}

const (
	textSlotLeadWords  = 12
	textSlotTrailWords = 8
)

// textLinkMinBytes is the smallest link record: two words around an empty
// counted string, a word, and a nested object that is a version and a
// terminator at least.
const textLinkMinBytes = 24

// A TextLink is one entry of the record's link list.
//
// Target is the link itself, normally a URL.
// The object after it is read through the framing layer alone: its blocks
// declare their own sizes, so the record can be crossed exactly without the
// class behind it being identified.
type TextLink struct {
	// Kind is the link-type enumeration. Kinds one and three carry VariableOI;
	// other kinds leave it zero.
	Kind int32
	// Target is the link itself, stored as a count and that many characters with
	// no length tag of its own.
	Target string
	// VariableOI is the link's variable OI. It is stored only for link kinds one
	// and three and is zero for every other kind.
	VariableOI int32
	// NewWindowWord is the new-window word, kept raw because its meaning for an
	// inline basic link is not established.
	NewWindowWord int32
	// Meta is the metadata record every link carries; it is stored only above
	// version 105.
	Meta *MetadataRecord
}

// A TextRun is one laid-out line run: where the line starts, how long it is,
// and the flags and identifiers that apply to it. Its Start is a line start;
// Length, Word1 and Word3 are vertical words, and only Start is in character
// units.
//
// The record mixes word, half-word and byte fields, which is why it cannot be
// stepped over by arithmetic and why each of its version gates matters: a byte
// read as a half word puts the whole rest of the list one byte out.
type TextRun struct {
	Start, Length, Word1 int32
	Word2                uint16
	Word3, Word4         int32
	Half1, Half2         uint16
	Word5                int32
	Flags                uint8
	Bytes                [5]uint8
	Word6, Word7         int32
}

// A TextPosition is one entry of the list after the runs.
type TextPosition struct{ A, B, C, D int32 }

// A TextStyle is one entry of the last list in the plain run.
//
// A is the font the entry selects, by local id. B carries the text-decoration
// flags of the runs that use this entry: bit 0 is underline and bit 1 is
// line-through. The reader also reads bit 2 as underline. Bits above bit 2 carry
// other meaning (variable-reference styles can hold bit 4) and are not read as
// decoration. C has no established meaning.
type TextStyle struct {
	A, B, C int32
	Color   Color
	Halves  [4]uint16
	Extra   [2]uint16
}

// underlineFlags are the two bits the reader reads as underline: bit 0 and
// bit 2.
const underlineFlags = int32(1 | 4)

// Underline reports the style's underline flags, the text-decoration bits 0
// and 2.
func (s TextStyle) Underline() bool { return s.B&underlineFlags != 0 }

// LineThrough reports the style's strikethrough flag, the text-decoration bit 1.
func (s TextStyle) LineThrough() bool { return s.B&2 != 0 }

// TextDecoration names the decoration the style's flags carry, in the
// vocabulary the FONT row's text_decoration already uses: "underline",
// "line-through", or both words joined by a space. Empty when neither flag is
// set, so a caller that publishes the value can fall back to its own no-value
// representation.
func (s TextStyle) TextDecoration() string {
	switch {
	case s.Underline() && s.LineThrough():
		return "underline line-through"
	case s.Underline():
		return "underline"
	case s.LineThrough():
		return "line-through"
	}
	return ""
}

// textRecordParagraphFormatListFlag is the flag value stored for the paragraph
// value list in a text body.
const textRecordParagraphFormatListFlag int32 = 1

// The smallest a record of each list can be, used to reject a corrupt count
// before anything is allocated.
const (
	paragraphFormatMinBytes = 40
	textRunMinBytes         = 24
	textPositionMinSize     = 12
	textStyleMinSize        = 16
)

// The body's control stream.
//
// Body and Index are the same length and are read one after the other, and the
// second is the first's control track: one word for every character, carrying
// either that character's horizontal position or, where the character is a
// placeholder, a control marker in the top of the unsigned range. That is why
// Index is a per-character index and why ordinary text carries increasing glyph
// positions, while the characters that carry a marker are stored as zero.
//
// Reading it as the class's own field means the count comes from the payload
// and the stream ends where the class says it does.
//
// The named markers below have a record role. The rest are crossed at the
// widths the format declares: a marker this package does not name still ends
// the literal it follows, which is the only thing a literal's boundaries depend
// on.
const (
	// TextPositionLimit is the permissive position ceiling used by the package
	// wording scanner. The complete body reader has a stricter control floor.
	TextPositionLimit uint32 = 0xfffffe00
	// textControlFloor is where a control marker starts. Below it a word is a
	// glyph position, a paragraph-value index or a variable identifier.
	textControlFloor uint32 = 0xffff0000
	// TextControlBlock opens a block. The word after it is the paragraph-value
	// index. The JSON output uses it to select an entry from the paragraph-value
	// list; it is not a sequence number for the block markers.
	TextControlBlock uint32 = 0xffffff0c
	// TextControlVariable opens a variable use. The word after it is the
	// variable's identifier, two more follow, and the characters of the stored
	// text run from there to the anchor.
	TextControlVariable uint32 = 0xfffffe80
	// TextControlAnchor closes a variable use. One word follows it.
	TextControlAnchor uint32 = 0xffffff91
	// textControlNonBreakingSpace stands for U+00A0 and is read as a space.
	textControlNonBreakingSpace uint32 = 0xffffff61
	// textControlTab stands for U+0009 and is read as a tab.
	textControlTab uint32 = 0xffffff62
	// textControlColumnBreak is a column break, which falls between two runs.
	textControlColumnBreak uint32 = 0xffffff64
	// textControlColor selects one entry of the text body's colour list. The
	// zero-based index is stored in the body character at the same position.
	textControlColor uint32 = 0xffffffc1
	// textControlFont selects one entry of the text body's font list. The zero-based
	// index is stored in the body character at the same position.
	textControlFont uint32 = 0xffffffc2
	// textControlEnd closes the body. Every body that carries at least one
	// character has exactly one, and it is that body's final control word. A
	// zero-character body stores none: each character has one control-track
	// word, so an empty body's control track is empty too. An empty
	// body carries a zero count, a zero-character counted body, and no terminal,
	// which is a complete record rather than a truncated one.
	textControlEnd uint32 = 0xffffffc0
	// textVariableLead is the number of words between a variable's marker and
	// the first character of its stored text: the marker, the identifier and two
	// more.
	textVariableLead = 4
)

// TextBodyKind names what one ordered element of a body is.
type TextBodyKind int

// The two kinds of body element. A control that is neither is not an element:
// it separates them.
const (
	TextBodyLiteral TextBodyKind = iota
	TextBodyVariable
)

// A TextBodyRun is one ordered element of the body.
//
// Text is what the payload stores. For a variable that is the design-time text,
// which is not the same thing as the variable's name: a repository can store
// placeholder names rather than the typed text, and only the identifier is
// common to both.
type TextBodyRun struct {
	Kind       TextBodyKind
	Text       string
	VariableOI int32
	// FontIndex selects the owning text body's font-list entry.
	FontIndex    int
	HasFontIndex bool
	// ColorIndex selects the owning text body's colour-list entry.
	ColorIndex    int
	HasColorIndex bool
	// Block is the position in TextBody.Blocks of the block that owns the run,
	// or -1 for a run before the first block marker. It is not the
	// paragraph-value index, which is that block's Ordinal: a body can skip or
	// repeat an index, so the two are different numbers.
	Block int
	// Start and End are the run's character range in the body.
	Start, End int
}

// A TextBodyBlock is one block of the body, with the range of runs it holds.
// Ordinal is the paragraph-value index its control names, not its position.
// FirstRun and LastRun are -1 for a block with no runs of its own, which is
// what an empty paragraph is.
type TextBodyBlock struct {
	Ordinal           int
	FirstRun, LastRun int
	Start             int
}

// A TextBodyBreak is one named body break, placed after the run it follows.
// AfterRun is -1 for a break before the first run.
type TextBodyBreak struct {
	AfterRun int
	Offset   int
}

// The control markers whose role is established. They are read as control-track
// semantics, not joined to the separately stored accessibility lists.
const (
	// textControlTaggedTextStyleStart and textControlTaggedTextStyleEnd are the
	// paired tagged-text style controls. The opening control stores a zero body
	// placeholder and 0xffffff03, then stores the tagged-text style index in the
	// following control-track entry. The closing control stores 0xffffff95. The
	// index is a tagged-text style index, not a separately stored style field.
	textControlTaggedTextStyleStart uint32 = 0xffffff03
	textControlTaggedTextStyleEnd   uint32 = 0xffffff95
	// textControlCharFlagsSet and textControlCharFlagsCopy are the two
	// character-flag controls in the control track. 0xffffffc4 sets flag 0x08 on
	// the current character, and 0xffffffc3 applies the flags last set to the
	// current character. The flags are not stored as a separate byte list.
	textControlCharFlagsCopy uint32 = 0xffffffc3
	textControlCharFlagsSet  uint32 = 0xffffffc4
	// textControlFontSize marks the converted inline font-size value. The following
	// word stores the font size in design units: the RTF
	// font-size value times the text body's design resolution, divided by 1440
	// (0x5a0). It is not a font-palette index.
	textControlFontSize                   uint32 = 0xffffff08
	textControlTextRuleIndex              uint32 = 0xffffff02
	textControlLinkStart                  uint32 = 0xffffff04
	textControlTextObjectEnd              uint32 = 0xffffff05
	textControlPageBreak                  uint32 = 0xffffff63
	textControlLiveControlPropertiesStart uint32 = 0xffffff67
	textControlLiveControlPropertiesEnd   uint32 = 0xffffff68
	textControlTextRuleStart              uint32 = 0xffffff92
	textControlLinkEnd                    uint32 = 0xffffff93
	textControlTextObjectStart            uint32 = 0xffffff96
)

// TextBodyControl is one serialized control and its immediate control-track
// fields.
//
// IndexWidth is the number of entries reserved for the control. The widths
// follow the marker range: one entry below 0xfffffe00, four entries from
// 0xfffffe00 through values below 0xffffff00, two entries from 0xffffff00
// through values below 0xffffffc0, and one entry from 0xffffffc0 onward. The
// body value is kept separately because font and colour selectors store their
// index in the UTF-16 body at the marker position rather than in the control
// track.
type TextBodyControl struct {
	Marker uint32
	// Kind is set only where the marker's operation is established. Empty means
	// structurally accounted but semantically unresolved.
	Kind       string
	Offset     int
	IndexWidth int
	BodyValue  uint16
	Arguments  []int32
}

// A TextBody is the ordered content of one text body.
//
// Stopped is empty when the whole stream was crossed. BlocksStopped is separate
// because an out-of-range paragraph-value index invalidates the block division
// without invalidating the runs: the runs come from the characters and the
// controls that bound them, and the indices only say which ParagraphFormat owns
// which.
type TextBody struct {
	Runs       []TextBodyRun
	Blocks     []TextBodyBlock
	Breaks     []TextBodyBreak
	PageBreaks []TextBodyBreak
	Controls   []TextBodyControl
	// Unnamed are the distinct control markers the walk crossed without naming,
	// which is a report rather than a failure.
	Unnamed []uint32

	Stopped       string
	BlocksStopped string
}

// BodyContent walks the body and its control stream and returns the ordered
// runs, the block division and the column breaks.
//
// It fails closed rather than partially: a stream whose variable record has no
// anchor, or whose control track is not the same length as the text, returns
// its reason in Stopped and no runs at all. A run list assembled from half a
// stream would be worse than none, because its order would still look right.
//
// An empty body is the one complete body without a terminal: zero characters
// means zero control-track words, and it stores no terminal.
func (t *TextRecord) BodyContent() TextBody {
	units := t.bodyCodeUnits()
	if stop := bodyContentStopReason(units, t.Index); stop != "" {
		return TextBody{Stopped: stop}
	}
	out := t.walkBodyContent(units)
	if out.Stopped != "" {
		return out
	}
	out.assignBlockRuns(len(t.ParagraphFormats))
	return out
}

func bodyContentStopReason(units []uint16, index []int32) string {
	if len(units) != len(index) {
		return "the body and its control track are different lengths"
	}
	if len(units) == 0 {
		// An empty body stores an empty control track and no terminal. Each
		// character has one control word, so there is nothing for a terminal to
		// close and nothing it could sit after.
		return ""
	}
	n := len(units)
	terminalAt, terminals := -1, 0
	for position, value := range index {
		if uint32(value) == textControlEnd {
			terminalAt = position
			terminals++
		}
	}
	switch {
	case terminals == 0:
		return "the body has no terminal control"
	case terminals > 1:
		return "the body has multiple terminal controls"
	case terminalAt != n-1:
		return "the body terminal control is not the final control"
	default:
		return ""
	}
}

func (t *TextRecord) walkBodyContent(units []uint16) TextBody {
	var out TextBody
	n := len(units)
	blockOf := -1
	literalFrom := -1
	fontIndex, hasFontIndex := 0, len(t.Styles) != 0
	colorIndex, hasColorIndex := 0, false

	flush := func(end int) {
		if literalFrom < 0 {
			return
		}
		out.Runs = append(out.Runs, TextBodyRun{
			Kind:          TextBodyLiteral,
			Text:          string(utf16.Decode(units[literalFrom:end])),
			FontIndex:     fontIndex,
			HasFontIndex:  hasFontIndex,
			ColorIndex:    colorIndex,
			HasColorIndex: hasColorIndex,
			Block:         blockOf,
			Start:         literalFrom,
			End:           end,
		})
		literalFrom = -1
	}

	for i := 0; i < n; {
		value := uint32(t.Index[i])
		if value < textControlFloor {
			// A glyph position. The character it belongs to is text unless a
			// placeholder is stored there, which happens for the words that carry
			// a control's arguments.
			if units[i] >= textGlyphFloor {
				if literalFrom < 0 {
					literalFrom = i
				}
			} else {
				flush(i)
			}
			i++
			continue
		}

		flush(i)
		control := textBodyControl(t.Index, units, i, value)
		if control.IndexWidth > 1 && i+control.IndexWidth > n && value != TextControlVariable {
			out.Stopped = "a control does not have all of its serialized index fields"
			return TextBody{Stopped: out.Stopped}
		}
		for _, argument := range control.Arguments {
			if uint32(argument) == textControlEnd {
				out.Stopped = "a control uses the terminal as an index field"
				return TextBody{Stopped: out.Stopped}
			}
		}
		out.Controls = append(out.Controls, control)
		switch value {
		case TextControlBlock:
			if i+1 >= n {
				out.Stopped = "a block control with no paragraph-value index"
				return TextBody{Stopped: out.Stopped}
			}
			blockOf = len(out.Blocks)
			out.Blocks = append(out.Blocks, TextBodyBlock{
				Ordinal: int(t.Index[i+1]), FirstRun: -1, LastRun: -1, Start: i,
			})
			i += 2
		case TextControlVariable:
			run, next, anchor, nested, stop := t.readBodyVariable(
				units,
				i,
				blockOf,
				fontIndex,
				hasFontIndex,
				colorIndex,
				hasColorIndex,
			)
			if stop != "" {
				out.Stopped = stop
				return TextBody{Stopped: stop}
			}
			if anchor+1 >= n || uint32(t.Index[anchor+1]) == textControlEnd {
				out.Stopped = "a variable anchor uses the terminal as its index field"
				return TextBody{Stopped: out.Stopped}
			}
			out.Runs = append(out.Runs, run)
			out.Controls = append(out.Controls, nested...)
			out.Controls = append(out.Controls, textBodyControl(t.Index, units, anchor, TextControlAnchor))
			i = next
		case textControlColumnBreak:
			out.Breaks = append(out.Breaks, TextBodyBreak{AfterRun: len(out.Runs) - 1, Offset: i})
			i += 2
		case textControlPageBreak:
			out.PageBreaks = append(out.PageBreaks, TextBodyBreak{AfterRun: len(out.Runs) - 1, Offset: i})
			i += control.IndexWidth
		case textControlColor:
			colorIndex = int(units[i])
			if colorIndex >= len(t.Colors) {
				out.Stopped = "a colour control names an entry the palette does not hold"
				return TextBody{Stopped: out.Stopped}
			}
			hasColorIndex = true
			i++
		case textControlFont:
			fontIndex = int(units[i])
			if fontIndex >= len(t.Styles) {
				out.Stopped = "a font control names an entry the palette does not hold"
				return TextBody{Stopped: out.Stopped}
			}
			hasFontIndex = true
			i++
		case textControlEnd:
			i++
		case TextControlAnchor:
			out.Stopped = "a variable anchor with no variable"
			return TextBody{Stopped: out.Stopped}
		default:
			if control.Kind != "" {
				i += control.IndexWidth
				continue
			}
			out.Unnamed = appendDistinct(out.Unnamed, value)
			i += control.IndexWidth
		}
	}
	flush(n)
	return out
}

func (t *TextRecord) bodyCodeUnits() []uint16 {
	if t.bodyUnits != nil {
		return t.bodyUnits
	}
	return utf16.Encode([]rune(t.Body))
}

func textControlIndexWidth(marker uint32) int {
	switch {
	case marker < 0xfffffe00:
		return 1
	case marker < 0xffffff00:
		return 4
	case marker < 0xffffffc0:
		return 2
	default:
		return 1
	}
}

func textBodyControl(index []int32, units []uint16, offset int, marker uint32) TextBodyControl {
	control := TextBodyControl{Marker: marker, Kind: textControlKind(marker), Offset: offset, IndexWidth: textControlIndexWidth(marker)}
	if offset >= 0 && offset < len(units) {
		control.BodyValue = units[offset]
	}
	for field := 1; field < control.IndexWidth && offset+field < len(index); field++ {
		control.Arguments = append(control.Arguments, index[offset+field])
	}
	return control
}

func textControlKind(marker uint32) string {
	switch marker {
	case textControlTaggedTextStyleStart:
		return "tagged-text-style-start"
	case textControlTaggedTextStyleEnd:
		return "tagged-text-style-end"
	case textControlCharFlagsCopy:
		return "character-flags-copy"
	case textControlCharFlagsSet:
		return "character-flags-set"
	case textControlFontSize:
		return "font-size"
	case textControlTextRuleIndex:
		return "text-rule-index"
	case textControlNonBreakingSpace:
		return "non-breaking-space"
	case textControlTab:
		return "tab"
	case textControlLinkStart:
		return "link-start"
	case textControlTextObjectEnd:
		return "text-object-marker"
	case textControlPageBreak:
		return "page-break"
	case textControlLiveControlPropertiesStart:
		return "editable-properties-start"
	case textControlLiveControlPropertiesEnd:
		return "editable-properties-end"
	case textControlTextRuleStart:
		return "text-rule-start"
	case textControlLinkEnd:
		return "link-end"
	case textControlTextObjectStart:
		return "text-object-marker"
	default:
		return ""
	}
}

// textGlyphFloor is the lowest character the reader reads as text. A character
// below it is a placeholder stored under a control word, and the reader does
// not read one under a glyph position as text.
const textGlyphFloor uint16 = 0x20

// readBodyVariable reads one variable record from the control stream, starting
// at its marker, and returns the run, the offset after the record's anchor, the
// anchor's offset, and any unnamed controls nested in the stored text.
//
// A variable's stored text can itself contain controls: a number can be stored
// with a control between the digit and the group, and a reader that took any
// control as the end of the record would lose the whole run. Only the three
// markers that could not be inside one end it early: another variable, a new
// block, and the body terminator. An unnamed control's index arguments are
// retained as control fields, but the body character at each index remains
// eligible for the stored variable text because the format keeps the body and
// index tracks parallel.
func (t *TextRecord) readBodyVariable(
	units []uint16,
	at, block int,
	fontIndex int,
	hasFontIndex bool,
	colorIndex int,
	hasColorIndex bool,
) (TextBodyRun, int, int, []TextBodyControl, string) {
	n := len(units)
	if at+textVariableLead > n {
		return TextBodyRun{}, 0, 0, nil, "a variable control the body cannot hold"
	}
	start := at + textVariableLead
	end := start
	var text []uint16
	var controls []TextBodyControl
	for ; end < n; end++ {
		switch value := uint32(t.Index[end]); {
		case value == TextControlAnchor:
			if end+1 >= n || uint32(t.Index[end+1]) == textControlEnd {
				return TextBodyRun{}, 0, 0, nil, "a variable anchor uses the terminal as its index field"
			}
			return TextBodyRun{
				Kind:          TextBodyVariable,
				Text:          string(utf16.Decode(text)),
				VariableOI:    t.Index[at+1],
				FontIndex:     fontIndex,
				HasFontIndex:  hasFontIndex,
				ColorIndex:    colorIndex,
				HasColorIndex: hasColorIndex,
				Block:         block,
				Start:         start,
				End:           end,
			}, end + 2, end, controls, ""
		case value == textControlFont || value == textControlColor:
			return TextBodyRun{}, 0, 0, nil, "a variable run contains an inline formatting change"
		case value == TextControlVariable || value == TextControlBlock || value == textControlEnd:
			return TextBodyRun{}, 0, 0, nil, "a variable control closed by another control"
		case value < textControlFloor && units[end] >= textGlyphFloor:
			text = append(text, units[end])
		case value >= textControlFloor:
			control := textBodyControl(t.Index, units, end, value)
			if end+control.IndexWidth > n {
				return TextBodyRun{}, 0, 0, nil, "a nested control does not have all of its serialized index fields"
			}
			for _, argument := range control.Arguments {
				if uint32(argument) == textControlEnd {
					return TextBodyRun{}, 0, 0, nil, "a nested control uses the terminal as an index field"
				}
			}
			controls = append(controls, control)
		}
	}
	return TextBodyRun{}, 0, 0, nil, "a variable control with no anchor"
}

// assignBlockRuns fills each block's run range and checks every serialized
// paragraph-value index against the list.
//
// A 0xffffff0c control stores the following word as an index into the
// paragraph-value list. The reader does not compare that word with the block's
// position and keeps one block per control, so repeated or skipped indices and a
// marker count that differs from the list count are valid structures. Only an
// index outside the counted list is malformed. A run belongs to the block whose
// control it follows, whatever index that control names.
func (b *TextBody) assignBlockRuns(paragraphFormatCount int) {
	for _, block := range b.Blocks {
		if block.Ordinal < 0 || block.Ordinal >= paragraphFormatCount {
			b.BlocksStopped = "a block names a paragraph value outside the list"
			b.Blocks = nil
			return
		}
	}
	for index, run := range b.Runs {
		if run.Block < 0 || run.Block >= len(b.Blocks) {
			continue
		}
		block := &b.Blocks[run.Block]
		if block.FirstRun < 0 {
			block.FirstRun = index
		}
		block.LastRun = index
	}
}

// appendDistinct adds a value to a set held as a slice. The sets here have a
// handful of members, so a map would cost more than it saves.
func appendDistinct(values []uint32, value uint32) []uint32 {
	for _, seen := range values {
		if seen == value {
			return values
		}
	}
	return append(values, value)
}

// The smallest a record of each trailing list can be.
const (
	textRevisionMarkMinBytes = 12
	textFlowMinBytes         = 12
	textFlowRecordBytes      = 24
)

// A TextRevisionMark is one entry of the list behind the mark flag.
//
// Its last four words are the mark's rectangle. At versions 105 and 106 they
// are not stored: the record stores one index instead, and Index holds it.
type TextRevisionMark struct {
	A, B                   int32
	Left, Top, Right, Down int32
	Index                  int32
}

// A TextFlow is one entry of the flow list: a pair of words and a counted run
// of six-word records.
type TextFlow struct {
	A, B    int32
	Records [][6]int32
}

// readListCount reads a list length and rejects one the payload cannot hold.
func readListCount(c *Cursor, recordBytes int) (int32, bool) {
	count := c.I32()
	if c.Err() != nil {
		return 0, false
	}
	if count < 0 || int64(count)*int64(recordBytes) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return 0, false
	}
	return count, count > 0
}

// A TextNote is one entry of the list the accessibility record keeps, with its
// count beside it.
//
// These are the text's revision notes: an author, a comment, a colour and the
// state that goes with a tracked change.
//
// The record is neither a fixed nor a word-aligned size in the stream: it
// opens with three half-words, carries two counted strings,
// and has a pair that is halves below version 89 and words at or above it. That
// is why stepping over it by arithmetic works on one payload and not the next.
type TextNote struct {
	// The first three half-words the record opens with.
	Half1, Half2, Half3 int32
	// Author is the first counted string: a count and that many characters,
	// with no length tag of its own.
	Author string
	// Word1 and Word2 are behind the archive's wide-string flag as well as
	// their version gates, so a narrow-character archive has neither.
	Word1, Word2 int32
	// Half4, Half5, Half6, Half7 and Half8 are the run after them.
	Half4, Half5, Half6, Half7, Half8 int32
	// Pair1 and Pair2 are half-words below version 89 and words from it.
	Pair1, Pair2 int32
	// Half9 and Word3 are stored only at later versions.
	Half9, Word3 int32
	// Comment is the second counted string.
	Comment string
	// Word4, Word5, Color and Word6 are the appearance group.
	Word4, Word5 int32
	Color        Color
	Word6        int32
	// HalfField10, Word7 and HalfField11 are the three scalars after it.
	HalfField10, Word7, HalfField11 int32
	// Props is the live-control property set a note can carry, behind a flag of
	// its own.
	Props *LiveControlProperties
	// Word8 is the last field older versions store, and Word9 through Field14
	// are stored only at the newest versions.
	Word8                            int32
	Word9, Field10, Field11, Field12 int32
	Field13, Field14                 int32
}

// textNoteMinBytes is the smallest a note can be: three half-words, two empty
// counted strings and the fixed run between them.
const textNoteMinBytes = 40
