package payload

// The BASE_ENCODING family.
//
// BASE_ENCODING.ENCODING_SOURCE is a small framed record of its own, separate
// from the drawing objects and the blob families. It maps a design's characters
// onto an output device's code points, so the mapping list records which
// characters a device can produce.
//
// Other BLOB columns in the schema are other formats: TIFF images, standard
// image bytes, a flat metrics array, and a length-prefixed zlib stream.

// EncodingSourceBase is the class base the encoding-source record declares, and
// EncodingSourceVersionMax the highest version this reader accepts. The reader
// accepts versions 100 and 101 and stops before reading a field otherwise.
const (
	EncodingSourceBase       int32 = 100
	EncodingSourceVersionMax int32 = 101
)

// An EncodingMapping is one entry of the source list: a code point, the byte
// sequence the device uses for it, and the value it resolves to.
type EncodingMapping struct {
	Code  uint16
	Bytes []byte
	Value int32
}

// An EncodingSource is one whole BASE_ENCODING.ENCODING_SOURCE value.
type EncodingSource struct {
	Version Version
	// MinBytes is the first plain field after the version.
	MinBytes int32
	// MaxBytes is the second plain field after the version.
	MaxBytes int32
	// EncodingType is the third plain field after the version. The reader keeps
	// the raw value rather than substituting a guessed label.
	EncodingType int32
	// Substitute is the byte sequence that stands for a code point the encoding
	// cannot represent, such as '?' or SUB.
	Substitute []byte
	// Flag is the single stored byte, kept separate because a byte-wide field
	// breaks alignment if it is read as a word.
	Flag uint8
	// Mappings is the counted list of code-point entries.
	Mappings []EncodingMapping
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset after the object's terminator.
	End int
}

// encodingMappingMinBytes is the smallest entry: a code point, a zero-length
// byte sequence and a value.
const encodingMappingMinBytes = 2 + 1 + 4

// readCountedBytes reads the archive's byte-counted blob: one length byte and
// that many raw bytes.
//
// This is not either of the two string forms Cursor already has. Text decodes
// the tagged, length-escaped counted and counted-text forms as a word count
// followed by wide characters; this one is a single byte of length followed by
// narrow bytes, which is what an encoding table needs because its values are
// device byte sequences rather than characters.
func readCountedBytes(c *Cursor) []byte {
	n := c.U8()
	if n == 0 {
		return nil
	}
	return c.Bytes(int(n))
}

// ReadEncodingSource reads one BASE_ENCODING.ENCODING_SOURCE value.
func ReadEncodingSource(data []byte) EncodingSource {
	c := New(data)
	obj := ReadObject(c, EncodingSourceBase)
	RequireVersion(c, EncodingSourceVersions, obj.Version)
	out := EncodingSource{Version: obj.Version}
	if int32(obj.Version) < EncodingSourceBase || int32(obj.Version) > EncodingSourceVersionMax {
		out.Stopped = "version out of range"
		return out
	}
	out.MinBytes = c.I32()
	out.MaxBytes = c.I32()
	out.EncodingType = c.I32()
	out.Substitute = readCountedBytes(c)
	out.Flag = c.U8()
	count := c.I32()
	if c.Err() != nil {
		out.Stopped = "header"
		return out
	}
	if count < 0 || int64(count)*encodingMappingMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		out.Stopped = "mapping count"
		return out
	}
	out.Mappings = make([]EncodingMapping, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		entry := EncodingMapping{Code: c.U16()}
		entry.Bytes = readCountedBytes(c)
		entry.Value = c.I32()
		out.Mappings = append(out.Mappings, entry)
	}
	if c.Err() != nil {
		out.Stopped = "mapping list"
		return out
	}
	obj.End()
	if c.Err() != nil {
		out.Stopped = "object end"
		return out
	}
	out.End = c.At()
	return out
}
