package payload

import "strconv"

// The logical-content record is unframed, stored at version -131 with no object
// terminator.
//
// The same reader reads it in packaged drawing components and in text-body slot
// content.
const (
	logicalObjectVersion  int32 = -131
	logicalGraphicVersion int32 = 110

	logicalTypeTable     int32 = 1  // Table type discriminator.
	logicalTypeRow       int32 = 2  // Row type discriminator.
	logicalTypeCell      int32 = 3  // Cell type discriminator.
	logicalTypeTextBox   int32 = 4  // Text-box type discriminator.
	logicalTypeParagraph int32 = 5  // Paragraph type discriminator.
	logicalTypeText      int32 = 9  // Text type discriminator.
	logicalTypeImage     int32 = 11 // Image type discriminator.
	logicalTypeObject    int32 = 14 // The base object's own discriminator.
	logicalTypeGraphic   int32 = 15 // Graphic type discriminator, base reader only.
	logicalTypeMax       int32 = 31
	logicalGraphicWords        = 22

	// logicalTypePage is not a stored discriminator. The root's class is never
	// stored - only a child's is - so this value is internal and deliberately
	// outside the discriminator range the child loop accepts.
	logicalTypePage int32 = -1
	// logicalPageWords is the count of plain words a page stores after the base
	// record.
	logicalPageWords = 5
)

// PackagedLogicalObject reports the only output-bearing part of this reader:
// a named stop when a nested record is not read. The logical classes carry
// formatting state, not package report entities, so their fields are not
// reported.
//
// Texts collects the stored character member of every text node, in body
// order, so a contents-family record's composition text is projected without a
// second reader.
type PackagedLogicalObject struct {
	Stopped string
	Texts   []string
}

// ReadPackagedLogicalObject reads the packaged logical root, which is always a
// logical page.
//
// The class selected from the drawing-object type is stored as a child of that
// page under its own discriminator. The outer type therefore selects a child
// class, never the root's.
//
// The presence word that admits this record is stored outside it.
func ReadPackagedLogicalObject(c *Cursor) PackagedLogicalObject {
	var out PackagedLogicalObject
	readLogicalObject(c, logicalTypePage, "a logical page", &out.Texts)
	if c.Err() != nil {
		out.Stopped = c.Stop()
		if out.Stopped == "" {
			out.Stopped = "a logical page"
		}
	}
	return out
}

// ReadPackagedLogicalChild reads one typed logical-content child - the record
// a parent stores as [childType][base record] - and keeps its text character
// members in Texts.
//
// It is the entry point for readers that meet these trees outside a root's
// child loop, where the type word arrives from the stream rather than from the
// enclosing walk: a type the child loop would reject fails the cursor rather
// than being guessed at.
func ReadPackagedLogicalChild(c *Cursor, typ int32) PackagedLogicalObject {
	var out PackagedLogicalObject
	if typ < 0 || typ > logicalTypeMax || !logicalChildTypeSupported(typ) {
		c.FailWith(ErrMismatch, "a logical content child of unsupported type")
		out.Stopped = boundaryLogicalDiscriminator
		return out
	}
	readLogicalObject(c, typ, "a logical content child", &out.Texts)
	if c.Err() != nil {
		out.Stopped = c.Stop()
		if out.Stopped == "" {
			out.Stopped = "a logical content child"
		}
	}
	return out
}

// LogicalObjectStoreVersion exposes the logical record's store version so a
// caller outside this package can locate tree starts by their own framing
// without duplicating the literal.
const LogicalObjectStoreVersion = logicalObjectVersion

func readLogicalObject(c *Cursor, typ int32, what string, texts *[]string) {
	childCount := readLogicalObjectBase(c, what, typ, texts)
	if c.Err() != nil {
		return
	}
	for index := int32(0); index < childCount && c.Ok(); index++ {
		childType := c.I32()
		if c.Err() != nil {
			return
		}
		if childType < 0 || childType > logicalTypeMax {
			c.FailWith(ErrMismatch, what+" child type "+strconv.FormatInt(int64(childType), 10)+
				": "+boundaryLogicalDiscriminatorRange)
			return
		}
		if !logicalChildTypeSupported(childType) {
			c.FailWith(ErrMismatch, what+" child type "+strconv.FormatInt(int64(childType), 10)+
				": "+boundaryLogicalDiscriminator)
			return
		}
		readLogicalObject(c, childType, what+" child["+strconv.FormatInt(int64(index), 10)+"]", texts)
	}
	if c.Err() != nil {
		return
	}

	readLogicalObjectTail(c, what)
	if c.Err() != nil || typ == logicalTypeObject || typ == logicalTypeGraphic {
		return
	}
	readLogicalDerived(c, typ, what, texts)
}

// readLogicalObjectBase reads the logical base record.
// It returns the first child-count word because the stream stores that count
// twice.
func readLogicalObjectBase(c *Cursor, what string, typ int32, texts *[]string) int32 {
	version := c.I32()
	if c.Err() != nil {
		return 0
	}
	if version != logicalObjectVersion {
		c.FailWith(ErrVersion, what+" version "+strconv.FormatInt(int64(version), 10)+
			": "+boundaryLogicalStoreVersion)
		return 0
	}

	childCount := c.I32()
	childCountCopy := c.I32()
	if c.Err() != nil {
		return 0
	}
	if childCount < 0 || childCountCopy < 0 || childCount != childCountCopy {
		c.FailWith(ErrMismatch, what+": "+boundaryLogicalChildCount)
		return 0
	}
	if int64(childCount) > int64(c.Remaining())/4 {
		c.FailWith(ErrMismatch, what+" child count exceeds the remaining logical-object bytes")
		return 0
	}

	characters := c.I32()
	marker := c.I32()
	if c.Err() != nil {
		return 0
	}
	if characters < 0 || int64(characters)*int64(c.CharBytes()) > int64(c.Remaining()) {
		c.FailWith(ErrMismatch, what+" raw character count exceeds the remaining logical-object bytes")
		return 0
	}
	if marker != 0 && marker != -99999 {
		c.FailWith(ErrMismatch, what+" language marker is neither zero nor -99999")
		return 0
	}

	c.Text() // Stored string field.
	c.U32()  // Stored word.
	c.U32()  // Stored word.
	c.U32()  // Stored word.
	if characters > 0 && typ == logicalTypeText {
		// The text node's own character member, the wording the node stores.
		if text := c.RawText(int(characters)); text != "" {
			*texts = append(*texts, text)
		}
	} else {
		c.Skip(int(characters) * c.CharBytes()) // Skipped character bytes.
	}
	c.U32() // Stored word.

	graphicPresent := c.I32() // Graphic presence flag.
	if c.Err() != nil {
		return 0
	}
	if graphicPresent != 0 && graphicPresent != 1 {
		c.FailWith(ErrMismatch, what+" LogicalGraphic presence is not boolean")
		return 0
	}
	if graphicPresent != 0 {
		readLogicalGraphic(c, what+" LogicalGraphic")
	}
	return childCount
}

func readLogicalGraphic(c *Cursor, what string) {
	version := c.I32()
	if c.Err() != nil {
		return
	}
	if version != logicalGraphicVersion {
		c.FailWith(ErrVersion, what+" version "+strconv.FormatInt(int64(version), 10)+
			": "+boundaryLogicalNestedVersion)
		return
	}
	for index := 0; index < logicalGraphicWords && c.Ok(); index++ {
		c.U32() // The 22 fixed graphic members.
	}
}

func readLogicalObjectTail(c *Cursor, what string) {
	for range [...]string{"field 1", "field 2", "field 3", "field 4", "field 5", "field 6", "field 7"} {
		c.U32() // Stored words.
	}
	c.U8() // Stored byte.
	for range [...]string{"field 8", "field 9", "field 10", "field 11"} {
		c.U32() // Stored words.
	}

	metaPresent := c.I32() // Metadata presence flag.
	if c.Err() != nil {
		return
	}
	if metaPresent != 0 && metaPresent != 1 {
		c.FailWith(ErrMismatch, what+": "+boundaryMetadataRecordPresence)
		return
	}
	if metaPresent != 0 {
		ReadMetadataRecord(c)
	}

	containedPresent := c.I32() // Contained-properties presence flag.
	if c.Err() != nil {
		return
	}
	if containedPresent != 0 && containedPresent != 1 {
		c.FailWith(ErrMismatch, what+": "+boundaryContainedPropsPresence)
		return
	}
	if containedPresent != 0 {
		readContainedObjPropsFast(c)
	}
}

func readLogicalDerived(c *Cursor, typ int32, what string, texts *[]string) {
	switch typ {
	case logicalTypePage:
		// A page stores the base record, then five plain words and a presence
		// word. All six are present when the base version is at most -107; the
		// stored version -131 satisfies that.
		for range logicalPageWords {
			c.U32() // Five plain words.
		}
		readLogicalPresence(c, what+" content object") // Page content presence.
	case logicalTypeTable:
		present := readLogicalPresence(c, what+" table content") // Table content presence flag.
		if present {
			return
		}
		c.U32() // Table content word.
	case logicalTypeRow:
		c.U32()                                          // Row content word.
		if readLogicalPresence(c, what+" row content") { // Row content presence flag.
			return
		}
		c.U8() // Row content byte.
	case logicalTypeCell:
		c.U32()                                              // Cell content word.
		if readLogicalPresence(c, what+" cell properties") { // Cell properties presence.
			return
		}
		if readLogicalPresence(c, what+" cell text box") { // Cell text-box presence.
			return
		}
	case logicalTypeTextBox:
		readLogicalPresence(c, what+" text-box content") // Text-box content presence flag.
	case logicalTypeParagraph:
		if readLogicalPresence(c, what+" paragraph properties") { // Paragraph properties presence.
			return
		}
		c.U32() // Paragraph properties word.
		c.U32() // Paragraph properties word.
	case logicalTypeText:
		c.U32()                                         // Text content word.
		c.Text()                                        // Text content string.
		readLogicalPresence(c, what+" text properties") // Text properties presence.
	case logicalTypeImage:
		readLogicalPresence(c, what+" image content") // Image content presence flag.
	default:
		c.FailWith(ErrMismatch, what+" type "+strconv.FormatInt(int64(typ), 10)+
			" has no stored form this build reads")
	}
}

func readLogicalPresence(c *Cursor, what string) bool {
	present := c.I32()
	if c.Err() != nil {
		return false
	}
	if present != 0 && present != 1 {
		c.FailWith(ErrMismatch, what+" presence is not boolean")
		return false
	}
	if present != 0 {
		c.FailWith(ErrMismatch, what+": "+boundaryLogicalMember)
	}
	return present != 0
}

func logicalChildTypeSupported(typ int32) bool {
	switch typ {
	case logicalTypeTable, logicalTypeRow, logicalTypeCell, logicalTypeTextBox,
		logicalTypeParagraph, logicalTypeText, logicalTypeImage, logicalTypeGraphic:
		return true
	default:
		return false
	}
}
