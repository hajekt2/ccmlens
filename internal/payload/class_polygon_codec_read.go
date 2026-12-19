package payload

// ReadPolygonRecord reads the derived part of a shape. baseVersion is the
// drawing-object version, which gates the fields.
func ReadPolygonRecord(c *Cursor, baseVersion int32) PolygonRecord {
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	projection := polygonRecordProjection{}
	value := decodeCodecContext(c, &polygonRecordCodec, 0, false, projection.observe, "", context)
	projection.poly.Version = value.version
	if c.Ok() {
		projection.poly.End = value.end
	}
	return projection.poly
}
