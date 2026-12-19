package payload

// TextFrameRecord is the derived record of a text frame, COMPTYPE 8.
//
// It is a framed object of exactly 24 bytes: the version -102, the field the
// optional version word sits in front of, two more words, the space-use word,
// and the terminator.
//
// Its class base is -101, and stored payloads are at version -102.
type TextFrameRecord struct {
	Version Version
	// Field1 is the class's first field, and the one the optional version word
	// sits in front of.
	Field1 int32
	// Field2 and Field3 are the two words after it.
	Field2, Field3 int32
	// SpaceUse is the space-use word, which the DXF export reports as the
	// frame's SPACEUSE.
	SpaceUse int32
	// HasSpaceUse reports that the version carried the word at all.
	HasSpaceUse bool
	// End is the offset after the object's terminator.
	End int
}

// TextFrameRecordBase is the class base, and textFrameRecordVerBelow the value the
// leading word must be under to be a version rather than the first field.
const (
	TextFrameRecordBase     int32 = -101
	textFrameRecordVerBelow int32 = -100
)

// textFrameRecordDiscardBefore gates the space-use word, against the
// drawing-object version.
const textFrameRecordDiscardBefore int32 = -83
