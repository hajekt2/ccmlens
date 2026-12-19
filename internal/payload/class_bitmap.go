package payload

// EmbeddedBitmap is an embedded bitmap: what an image component carries when it stores
// its picture rather than a reference to one.
//
// The record has no object framing of its own; it ends on its last field and
// the image component's own fields continue after it.
//
// Its layout depends on a form that the payload does not state; this reader
// reads the form stored records take. The image's own fields
// follow the bitmap, so a wrong read shows up as a payload that does not end
// where it should.
type EmbeddedBitmap struct {
	// LeadVersion is the first wire word: a version word (normally -184), not
	// this record's framing version. The six words after it follow in
	// Head.
	LeadVersion int32
	// Head holds the six words after LeadVersion; their meanings are not
	// established.
	Head [embeddedBitmapHeadWords]int32
	// Palette are the three colours after them.
	Palette [3]Color
	// Mid are the five words after those.
	Mid [embeddedBitmapMidWords]int32
	// Bits is the bitmap itself: a byte count and that many bytes. Bits and
	// Original borrow the input blob, which must remain immutable. BitsAt is
	// the offset the bytes start at, which is what lets a consumer report where
	// in the payload a stored picture lives without searching for it.
	Bits   []byte
	BitsAt int
	// Field1 is the word between the two blocks, and Original is the second: the
	// picture as it arrived, beside the converted one.
	Field1   int32
	Original []byte
	// Field2, Fore, Back, Field3, Field4, Tint and Field5 are the fields after
	// the blocks.
	Field2     int32
	Fore, Back Color
	Field3     int32
	Field4     int32
	Tint       Color
	Field5     int32
	// Name, Path and Original2 are the three strings the record ends with: the
	// picture's name, its path, and the original's.
	Name, Path, Original2 string
	Field6                int32
	// Stopped names the record the reader could not cross.
	Stopped string
}

const (
	embeddedBitmapHeadWords                 = 6
	embeddedBitmapMidWords                  = 5
	embeddedBitmapDatabaseLeadVersion int32 = -184
)

// Version thresholds for the fields after the two bitmap blocks, against the
// drawing-object base version.
const (
	embeddedBitmapColorsBefore int32 = -0x7e
	embeddedBitmapField3Before int32 = -0x98
)
