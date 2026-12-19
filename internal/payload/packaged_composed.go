package payload

// ComposedTextBox and ComposedTable are the two composed classes a ComposedPart can nest.
//
// These are composition-time records rather than design objects. Both matter
// here for one reason - a ComposedTextBox owns a whole text body, so this is where a
// table's composed wording is, and a ComposedTable's cells own ComposedTextBoxes of their
// own.
//
// The nesting is ComposedTable -> cell -> ComposedTextBox -> text body, and the last step
// goes through the embedded-object wrapper, which is why it is
// ReadPackagedTextObject here rather than ReadTextRecord directly.

// A ComposedTextBox is one composed text box.
type ComposedTextBox struct {
	Version Version
	// Text is the text-body record it owns, with its own embedded objects.
	Text PackagedTextObject
	// Hyperlink is the link record the box can carry.
	Hyperlink *HyperlinkRecord
	// Stopped names the structure the reader could not cross.
	Stopped string
}

// A ComposedTable is one composed table.
type ComposedTable struct {
	Version Version
	// Rows, Columns and Cells are the three declared counts.
	Rows, Columns, Cells int
	// Boxes are the composed text boxes its cells own, in stored order.
	Boxes []*ComposedTextBox
	// Hyperlink is the link record the table can carry.
	Hyperlink *HyperlinkRecord
	// Stopped names the structure the reader could not cross.
	Stopped string
}

// composedTextBoxRecordBytes is one entry of the format-record array: two words, a
// half word, four words, six bytes and two more words.
const composedTextBoxRecordBytes = 40

// readComposedTextBox reads one composed text box. list receives the text objects it
// reaches, in stored order.
func readComposedTextBox(c *Cursor, list *ComposedRecord, rejectUnsupportedTableParts bool) ComposedTextBox {
	var box ComposedTextBox
	obj := ReadObject(c, composedTextBoxBase)
	box.Version = obj.Version
	if int32(box.Version) != composedTextBoxVersion {
		c.FailWith(ErrVersion, "a composed text box at a version other than the supported 121")
		box.Stopped = "a composed text box at a version other than the supported 121"
		list.Stopped = box.Stopped
		return box
	}
	pairs := int(c.U16())
	characters := c.I32()
	lastRecord := c.U16()
	c.Skip(8 * 4) // the rectangle words
	c.Skip(2)
	c.Skip(2)
	ReadColor(c)
	c.Skip(4)
	if c.Err() != nil || characters < 0 || pairs*8 > c.Remaining() {
		c.Fail(ErrMismatch)
		box.Stopped = "a composed text box count the payload cannot hold"
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(pairs * 8)
	c.Skip(2)
	ReadColor(c)
	if int64(characters)*int64(c.CharBytes()+4) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		box.Stopped = "a composed text box character count the payload cannot hold"
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(int(characters) * c.CharBytes())
	c.Skip(int(characters) * 4)
	records := 0
	if lastRecord != composedTextBoxNoRecords {
		records = int(lastRecord) + 1
	}
	if records*composedTextBoxRecordBytes > c.Remaining() {
		c.Fail(ErrMismatch)
		box.Stopped = "a composed text box record count the payload cannot hold"
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(records * composedTextBoxRecordBytes)
	c.Skip(1)
	ReadColor(c)
	c.Skip(2 * 4)
	if presence := c.I32(); presence != 0 {
		info := readHyperlinkRecord(c)
		box.Hyperlink = &info
	}
	if !readComposedEntries(c, &box.Stopped, "a composed text box") {
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(4)

	if rejectUnsupportedTableParts {
		box.Text = readPackagedTextObjectForTable(c)
	} else {
		box.Text = ReadPackagedTextObject(c)
	}
	list.Texts = append(list.Texts, &box.Text.Text)
	list.Texts = append(list.Texts, box.Text.Embedded...)
	if c.Err() != nil {
		box.Stopped = box.Text.Stopped
		list.Stopped = box.Stopped
		return box
	}

	// The one declared block. Its size of eight is not the physical end of the
	// payload stored after it, so it is asserted and then the fields are read in
	// stored order rather than by that size.
	if c.I32() != composedTextBoxBlockOrdinal || c.I32() != composedTextBoxBlockSize {
		c.Fail(ErrMismatch)
		box.Stopped = "a composed text box block header that is not the supported 112 of size 8"
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(4 * 4)
	if !readComposedLinks(c, &box.Stopped, "a composed text box") {
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(4)
	for range box.Text.Text.Accessibility.Slots {
		if c.I32() != 0 {
			c.Fail(ErrMismatch)
			box.Stopped = "a composed text box slot logical object, which is not implemented"
			list.Stopped = box.Stopped
			return box
		}
	}
	trailing := c.I32()
	if c.Err() != nil || trailing < 0 || int64(trailing)*8 > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		box.Stopped = "a composed text box trailing pair count the payload cannot hold"
		list.Stopped = box.Stopped
		return box
	}
	c.Skip(int(trailing) * 8)
	c.Skip(4) // the reserved zero
	obj.End()
	if c.Err() != nil && box.Stopped == "" {
		box.Stopped = "a composed text box's tail"
		list.Stopped = box.Stopped
	}
	return box
}

// The one declared block of a ComposedTextBox.
const (
	composedTextBoxBlockOrdinal int32 = 112
	composedTextBoxBlockSize    int32 = 8
)

// readComposedEntries reads the counted list of (word, word, string) entries
// both composed classes carry.
func readComposedEntries(c *Cursor, stopped *string, what string) bool {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*composedEntryMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		*stopped = what + " entry count the payload cannot hold"
		return false
	}
	for i := int32(0); i < count && c.Ok(); i++ {
		c.Skip(2 * 4)
		c.Text()
	}
	if c.Err() != nil {
		*stopped = what + " entry list"
		return false
	}
	return true
}

// readComposedLinks reads the counted list of link entries both composed
// classes carry: a string, a presence word and a second string behind it.
func readComposedLinks(c *Cursor, stopped *string, what string) bool {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*composedLinkMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		*stopped = what + " link count the payload cannot hold"
		return false
	}
	for i := int32(0); i < count && c.Ok(); i++ {
		c.Text()
		if c.I32() != 0 {
			c.Text()
		}
	}
	if c.Err() != nil {
		*stopped = what + " link list"
		return false
	}
	return true
}

// The smallest an entry and a link can be: two words and an empty string's
// length byte, and an empty string's length byte with its presence word.
const (
	composedEntryMinBytes = 9
	composedLinkMinBytes  = 5
)

// readComposedTable reads one composed table.
func readComposedTable(c *Cursor, list *ComposedRecord, rejectUnsupportedTableParts bool) ComposedTable {
	var table ComposedTable
	obj := ReadObject(c, composedTableBase)
	table.Version = obj.Version
	if int32(table.Version) != composedTableVersion {
		c.FailWith(ErrVersion, "a composed table at a version other than the supported 117")
		table.Stopped = "a composed table at a version other than the supported 117"
		list.Stopped = table.Stopped
		return table
	}
	rows, ok := readComposedCount(c, composedTableRowMinBytes, &table.Stopped, "a composed table row")
	if !ok {
		list.Stopped = table.Stopped
		return table
	}
	table.Rows = rows
	for i := 0; i < rows && c.Ok(); i++ {
		readComposedTableRow(c, &table)
	}
	if c.Err() != nil {
		list.Stopped = table.Stopped
		return table
	}
	columns, ok := readComposedCount(c, composedTableColumnMinBytes, &table.Stopped, "a composed table column")
	if !ok {
		list.Stopped = table.Stopped
		return table
	}
	table.Columns = columns
	for i := 0; i < columns && c.Ok(); i++ {
		readComposedTableColumn(c, &table)
	}
	if c.Err() != nil {
		list.Stopped = table.Stopped
		return table
	}
	cells, ok := readComposedCount(c, composedTableCellMinBytes, &table.Stopped, "a composed table cell")
	if !ok {
		list.Stopped = table.Stopped
		return table
	}
	table.Cells = cells
	for i := 0; i < cells && c.Ok(); i++ {
		readComposedTableCell(c, &table, list, rejectUnsupportedTableParts)
	}
	if c.Err() != nil {
		list.Stopped = table.Stopped
		return table
	}

	c.Skip(8 * 4)
	ReadColor(c)
	c.Skip(1)
	if presence := c.I32(); presence != 0 {
		if rejectUnsupportedTableParts {
			c.Fail(ErrMismatch)
			table.Stopped = boundaryComposedHyperlink
			list.Stopped = table.Stopped
			return table
		}
		info := readHyperlinkRecord(c)
		table.Hyperlink = &info
	}
	if !readComposedEntries(c, &table.Stopped, "a composed table") {
		list.Stopped = table.Stopped
		return table
	}
	c.Skip(4)

	// Blocks 111 through 114 and then 116; ordinal 115 is absent.
	if end, ok := readComposedBlock(c, 111, &table.Stopped); ok {
		c.Skip(1)
		ReadColor(c)
		endComposedBlock(c, end, &table.Stopped)
	}
	if end, ok := readComposedBlock(c, 112, &table.Stopped); ok {
		if !readComposedLinks(c, &table.Stopped, "a composed table") {
			list.Stopped = table.Stopped
			return table
		}
		endComposedBlock(c, end, &table.Stopped)
	}
	if end, ok := readComposedBlock(c, 113, &table.Stopped); ok {
		endComposedBlock(c, end, &table.Stopped)
	}
	if end, ok := readComposedBlock(c, 114, &table.Stopped); ok {
		if c.I32() != 0 {
			c.Fail(ErrMismatch)
			table.Stopped = "a composed table block 114 record, which is not implemented"
			list.Stopped = table.Stopped
			return table
		}
		endComposedBlock(c, end, &table.Stopped)
	}
	if end, ok := readComposedBlock(c, 116, &table.Stopped); ok {
		c.Skip(4)
		endComposedBlock(c, end, &table.Stopped)
	}
	obj.End()
	if c.Err() != nil {
		if table.Stopped == "" {
			table.Stopped = "a composed table's blocks"
		}
		list.Stopped = table.Stopped
	}
	return table
}

// The smallest a row, a column and a cell can be, used to reject a count no
// payload could hold.
const (
	composedTableRowMinBytes    = 3*4 + 3*16 + 4*4 + 5*4 + 4
	composedTableColumnMinBytes = 3*4 + 2*16 + 4*4 + 4 + 4
	composedTableCellMinBytes   = 8
)

// readComposedCount reads one declared list count and bounds it.
func readComposedCount(c *Cursor, recordBytes int, stopped *string, what string) (int, bool) {
	count := c.I32()
	if c.Err() != nil || count < 0 || int64(count)*int64(recordBytes) > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		*stopped = what + " count the payload cannot hold"
		return 0, false
	}
	return int(count), true
}

// readComposedBlock reads one block header with an explicit ordinal, because a ComposedTable's block run has a gap the framing layer's running counter cannot express.
func readComposedBlock(c *Cursor, ordinal int32, stopped *string) (int, bool) {
	if got := c.I32(); got != ordinal {
		c.Fail(ErrMismatch)
		*stopped = "a composed block ordinal that is not the one the stored record carries"
		return 0, false
	}
	size := c.I32()
	if c.Err() != nil || size < 0 || int(size) > c.Remaining() {
		c.Fail(ErrMismatch)
		*stopped = "a composed block size the payload cannot hold"
		return 0, false
	}
	return c.At() + int(size), true
}

// endComposedBlock positions the cursor at a block's declared end.
func endComposedBlock(c *Cursor, end int, stopped *string) {
	if c.Err() != nil {
		return
	}
	if c.At() > end {
		c.Fail(ErrMismatch)
		*stopped = "a composed block whose fields do not fit its declared size"
		return
	}
	c.Seek(end)
}

// readComposedTableRow reads one entry of the row list.
func readComposedTableRow(c *Cursor, table *ComposedTable) {
	c.Skip(3 * 4)
	ReadColor(c)
	ReadColor(c)
	c.Skip(4 * 4)
	ReadColor(c)
	c.Skip(5 * 4)
	if c.I32() != 0 {
		c.Fail(ErrMismatch)
		table.Stopped = "a composed table row record, which is not implemented"
	}
}

// readComposedTableColumn reads one entry of the column list.
func readComposedTableColumn(c *Cursor, table *ComposedTable) {
	c.Skip(3 * 4)
	ReadColor(c)
	ReadColor(c)
	c.Skip(4 * 4)
	if c.I32() != 0 {
		c.Fail(ErrMismatch)
		table.Stopped = "a composed table column record, which is not implemented"
		return
	}
	c.Skip(4)
}

// readComposedTableCell reads one entry of the cell list. A positive final half word
// means the cell owns a composed text box.
func readComposedTableCell(c *Cursor, table *ComposedTable, list *ComposedRecord, rejectUnsupportedTableParts bool) {
	if int32(int16(c.U16())) != composedTableCellMarker {
		c.Fail(ErrMismatch)
		table.Stopped = "a composed table cell that does not open with the stored marker"
		return
	}
	c.Skip(2)
	c.Skip(2)
	if c.U16() != 0 {
		box := readComposedTextBox(c, list, rejectUnsupportedTableParts)
		table.Boxes = append(table.Boxes, &box)
		if c.Err() != nil {
			table.Stopped = box.Stopped
			return
		}
	}
	if c.I32() != 0 {
		c.Fail(ErrMismatch)
		table.Stopped = "a composed table cell record, which is not implemented"
		return
	}
	c.Skip(2 * 4)
	ReadColor(c)
	ReadColor(c)
	c.Skip(4 * 4)
	ReadColor(c)
	ReadColor(c)
	c.Skip(2 * 4)
	if presence := c.I32(); presence != 0 {
		ReadMetadataRecord(c)
	}
	c.Skip(1)
	if c.Err() != nil && table.Stopped == "" {
		table.Stopped = "a composed table cell"
	}
}

// composedTableCellMarker is the literal signed half word a cell record opens with.
const composedTableCellMarker int32 = -108
