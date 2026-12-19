package payload

import "fmt"

// ReadEmbeddedBitmap reads the database image bitmap through the shared
// declaration. baseVersion is the enclosing drawing-object version; leadVersion
// is the leading version word the record must store. Bits and Original borrow
// the input blob.
func ReadEmbeddedBitmap(c *Cursor, baseVersion, leadVersion int32) EmbeddedBitmap {
	start := c.At()
	observedLead := c.I32()
	if !c.Ok() || observedLead != leadVersion {
		if c.Ok() {
			c.FailWith(ErrVersion, fmt.Sprintf("%s: leading version word %d, expected %d", boundaryEmbeddedBitmapLead, observedLead, leadVersion))
		}
		return EmbeddedBitmap{LeadVersion: observedLead, Stopped: "an embedded bitmap's leading version word"}
	}
	c.Seek(start)
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	value := decodeCodecContext(c, &embeddedBitmapCodec, 0, true, nil, "", context)
	d := projectEmbeddedBitmap(&value)
	if !c.Ok() {
		d.Stopped = "an embedded bitmap"
	}
	return d
}
