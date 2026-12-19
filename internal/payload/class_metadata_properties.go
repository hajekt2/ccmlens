package payload

// MetadataRecord carries the accessibility and tagging metadata attached to a
// drawing object: the alternate text, the PDF tag, the language and the table
// header identifier. A drawing object stores it twice, once for the hyperlink
// and once for the object itself.
//
// Its class base is 100, so the first block ordinal is 102. All four blocks are
// read field by field rather than stepped over by their declared sizes.

// MetadataRecordBase is the class base. The first block ordinal is base + 2.
const MetadataRecordBase int32 = 100

// The class's block ordinals. A field below is present exactly when the
// payload's version carries its block, which callers test with
// Version.Has - the fields themselves cannot tell absent from empty.
const (
	MetadataRecordLanguageBlock       int32 = 102 // the language index word
	MetadataRecordPDFTagBlock         int32 = 103 // the language name and PDF tag words
	MetadataRecordAccessibilityBlock  int32 = 104 // the two accessibility-language words
	MetadataRecordTableHeaderIDBlock  int32 = 105 // the table header id and its references
	metadataRecordAccessibilityLength int32 = 8   // the one fixed-size block
)

// MetadataRecordCustomLanguage is the value the language field carries when the
// language is not one of the named entries.
//
// The stored language is an index into the language-name table. An older
// payload stores this sentinel for a language that is not in the table. The
// language name string in block 103 is stored only for a custom language, and
// a reader that expects it unconditionally loses the PDF tag behind it.
const MetadataRecordCustomLanguage int32 = 99999

// A MetadataRecord is one metadata record.
type MetadataRecord struct {
	Version Version
	// OrderOffset and OptionsOffset are the byte positions of the two plain
	// fields in the payload.
	OrderOffset, OptionsOffset int
	// Order and Options are the two metadata-properties order and option words.
	// Their meanings are not established beyond the names the JSON output uses.
	Order, Options int32
	// AlternateText is the alternate text a tagged PDF reports for the object.
	AlternateText string
	// Language is the metadata language index, an index into the format's table
	// of language names rather than a locale identifier. Block 102.
	Language int32
	// LanguageName is the language name string, and is in the payload only when
	// Language is MetadataRecordCustomLanguage. For every other language the name is
	// not stored at all: only the index is. Block 103.
	LanguageName string
	// StructureTag is the structure tag the object is given in a tagged PDF. Block 103.
	StructureTag int32
	// LanguageOption is the language option word and
	// ScopedLanguageVariable is the variable the language is taken from when
	// it is not fixed. Block 104.
	LanguageOption, ScopedLanguageVariable int32
	// TableHeaderID is the identifier a table header cell publishes, and
	// TableHeaderIDRefs lists the identifiers a body cell answers to. Together
	// they are the header association a tagged PDF needs to read a table aloud
	// in the right order. Block 105.
	TableHeaderID     string
	TableHeaderIDRefs []string
	// Blocks records the four bounded metadata-properties records in stored order.
	// Offsets are relative to the nested object's version word.
	Blocks []MetadataRecordBlock
}

// MetadataRecordBlock is one archive block in a metadata-properties object.
type MetadataRecordBlock struct {
	Marker        int32
	RecordOffset  int
	PayloadOffset int
	PayloadBytes  int
}

// ReadMetadataRecord reads one metadata record and leaves the cursor after its
// terminator.
func ReadMetadataRecord(c *Cursor) MetadataRecord {
	obj := ReadObject(c, MetadataRecordBase)
	var m MetadataRecord
	m.Version = obj.Version
	RequireVersion(c, MetadataRecordVersions, obj.Version)
	m.OrderOffset = c.At()
	m.Order = c.I32()
	m.OptionsOffset = c.At()
	m.Options = c.I32()
	m.AlternateText = c.Text()

	if end, present, record := readMetadataRecordBlock(c, obj, SizeVariable); present {
		m.Blocks = append(m.Blocks, record)
		m.Language = c.I32()
		obj.EndBlock(end)
	}
	if end, present, record := readMetadataRecordBlock(c, obj, SizeVariable); present {
		m.Blocks = append(m.Blocks, record)
		if m.Language == MetadataRecordCustomLanguage {
			m.LanguageName = c.Text()
		}
		m.StructureTag = c.I32()
		obj.EndBlock(end)
	}
	if end, present, record := readMetadataRecordBlock(c, obj, metadataRecordAccessibilityLength); present {
		m.Blocks = append(m.Blocks, record)
		m.LanguageOption = c.I32()
		m.ScopedLanguageVariable = c.I32()
		obj.EndBlock(end)
	}
	if end, present, record := readMetadataRecordBlock(c, obj, SizeVariable); present {
		m.Blocks = append(m.Blocks, record)
		m.TableHeaderID = c.Text()
		m.TableHeaderIDRefs = readTextList(c)
		obj.EndBlock(end)
	}
	obj.End()
	return m
}

func readMetadataRecordBlock(c *Cursor, obj *Object, wantSize int32) (int, bool, MetadataRecordBlock) {
	record := MetadataRecordBlock{RecordOffset: c.At()}
	end, present := obj.BlockBody(wantSize)
	if present {
		record.Marker = obj.ordinal
		record.PayloadOffset = c.At()
		record.PayloadBytes = end - c.At()
	}
	return end, present, record
}

// readTextList reads a word count followed by that many length-prefixed
// strings, the stored shape of a string vector.
//
// The count is checked against what is left before the strings are read: each
// one costs at least a length byte, so a count larger than the remaining bytes
// cannot be one, and refusing it here keeps a misread word from being turned
// into an allocation.
func readTextList(c *Cursor) []string {
	count := c.I32()
	if c.Err() != nil {
		return nil
	}
	if count < 0 || int64(count) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return nil
	}
	if count == 0 {
		return nil
	}
	list := make([]string, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		list = append(list, c.Text())
	}
	return list
}
