package payload

// ParagraphFormatBase is the class base of a paragraph's formatting record: its
// indents, spacing, alignment, numbering, tab stops, font, colour and rule
// references. A text body carries a counted list of them; STYLE_USE wraps one
// in a small wrapper object. The ordered stored fields and version/value gates are
// declared in class_paravalue_schema.go.
const ParagraphFormatBase int32 = 100

// A missing rule uses the format's sentinel, rather than zero, which is a valid
// index in the owning text body's rule list.
const paragraphFormatNoRule int32 = -1

// ParagraphFormat is the semantic view of one decoded formatting record. Offsets
// locate fields in the enclosing payload. The declaration reads additional
// offset-qualified stored words with no established public meaning; Words
// preserves the stored plain-scalar order.
type ParagraphFormat struct {
	Version Version
	Words   []int32

	TextIndent, StartIndent, EndIndent    int32
	SpaceBefore, SpaceAfter, SpaceBetween int32
	LineHeight, LineSpacing, DefaultTab   int32
	Align, ListType                       int32
	NumberType, NumberValue               int32
	NumberIndent, NumberColor             int32
	BulletFontIndex                       int32
	NumberCounter, NumberLevel            int32
	NumberCountMode                       int32
	KeepWithNext, KeepTogether            int32
	StyleOI, FlowMethod                   int32
	StyleOIPresent, FlowMethodPresent     bool
	StyleOIOffset, FlowMethodOffset       int
	RuleIndex, Word9                      int32
	RefFlag, RefVariable, RefWord         int32
	Word1, Word2, Word3                   int32
	Word4, Word5, Word6                   int32
	Word7, Word8                          int32
	// ScalarTailOffsets are, in order: KeepWithNext, Word1 through Word8,
	// and SpaceBetween. Names and byte positions follow the stored fields.
	ScalarTailOffsets                      [10]int
	TOCEntrySelector                       int32
	TOCEntryOffset                         int
	TOCEntry                               *ParaTOCEntry
	IndexEntryCount                        int32
	IndexEntryOffset                       int
	IndexEntries                           []ParaIndexEntry
	Color                                  Color
	Tabs                                   []Point
	NumberString                           string
	HasNumberString                        bool
	NumberStringOffset                     int
	ListTypeOffset                         int
	NumberCounterOffset, NumberLevelOffset int
	Runs                                   []ParaRun
	Stopped                                string
	End                                    int
}

// ParaTOCEntry is the optional TOC entry record following the number string.
// The selector, mode, value and counted-text fields are stored in that order;
// the semantics of these members remain unknown.
type ParaTOCEntry struct {
	Selector, Mode, Value int32
	Text                  string
}

// ParaIndexEntry is a parent type/reference/string followed by child entries.
// Mode 0 stores text, mode 1 stores a reference, other modes store neither.
type ParaIndexEntry struct {
	ChildCount  int32
	Mode, Value int32
	Text        string
	Children    []ParaIndexChild
}

type ParaIndexChild struct {
	Mode, Value int32
	Text        string
}

// ParaRun is one variable-sized member of the paragraph's counted run list.
// Kind selects counted text (zero) or Word1; Field1 and Field3 each gate a
// further field, and the final words have version gates in the declaration.
type ParaRun struct {
	Kind                           int32
	Text                           string
	Word1                          int32
	Field1, Field2, Field3         int32
	Text2                          string
	Field4, Field5, Field6, Field7 int32
}
