package payload

// ReadImageRecord reads the image derived record that follows the drawing-object
// base. baseVersion is the drawing-object version, which gates the fields.
func ReadImageRecord(c *Cursor, baseVersion int32) ImageRecord {
	img, _, _ := decodeImageRecord(c, baseVersion, false)
	return img
}
