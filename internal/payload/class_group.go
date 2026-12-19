package payload

// GroupRecord is the derived class of a COMPTYPE 12 component.
//
// Its fields follow the stored order and the names DXF reports.

// A GroupRecord is the derived part of a COMPTYPE 12 component.
//
// It is the smallest derived class in the family: an optional version, a count,
// and that many words. The words are the identifiers of the components it
// contains.
//
// A group is COMPTYPE 12. A COMPTYPE 37 payload is a different class with no
// base record in front of it. The group's derived record is a version of -102,
// a count, that many words, and the terminator.
type GroupRecord struct {
	Version Version
	// Members are the group's component identifiers.
	Members []int32
	// End is the offset after the object's terminator.
	End int
}

// GroupRecordBase is the class base, and groupRecordVersionBelow the value the
// leading word must be under to be a version.
const (
	GroupRecordBase         int32 = -101
	groupRecordVersionBelow int32 = -100
)

// ReadGroupRecord reads the record through the declaration in
// class_group_codec_schema.go.
