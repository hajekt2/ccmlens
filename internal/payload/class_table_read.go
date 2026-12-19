package payload

// ReadTableRecord reads the declared derived part of a table component, starting
// at the offset the base class finished on. baseVersion is the drawing-object
// version word.
func ReadTableRecord(c *Cursor, baseVersion int32) TableRecord {
	table, _ := readDeclaredTableRecord(c, baseVersion, nil)
	return table
}
