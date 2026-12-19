package payload

// ReadTextFrameRecord reads the derived part of a text frame. baseVersion is the
// drawing-object version, which gates the fields.
func ReadTextFrameRecord(c *Cursor, baseVersion int32) TextFrameRecord {
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	projection := TextFrameRecord{}
	visit := func(scope string, field *codecField, v codecProjectionValue, _ bool) {
		if scope != "" {
			return
		}
		switch field.name {
		case "Field1":
			projection.Field1 = int32(v.word)
		case "Field2":
			projection.Field2 = int32(v.word)
		case "Field3":
			projection.Field3 = int32(v.word)
		case "SpaceUse":
			projection.SpaceUse, projection.HasSpaceUse = int32(v.word), true
		}
	}
	value := decodeCodecContext(c, &textFrameRecordCodec, 0, false, visit, "", context)
	projection.Version = value.version
	if c.Ok() {
		projection.End = value.end
	}
	return projection
}
