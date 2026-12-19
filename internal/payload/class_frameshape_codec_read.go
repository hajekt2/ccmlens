package payload

// ReadFrameShape reads one segmented frame shape.
func ReadFrameShape(c *Cursor) FrameShape {
	projection := frameShapeProjection{}
	value := decodeCodecMode(c, &frameShapeCodec, 0, false, projection.observe, "")
	return projection.result(value, c.Err())
}
