package payload

import "fmt"

// SectionArchive is the repository SECTION.CONTENT form, distinct from the
// packaged Section record. Its one stored member is a raw editable-property
// reference, not a default predicate.
type SectionArchive struct {
	EditablePropertyOI int32
}

// DecodeSectionArchive accepts only version 103 with a version-101 property
// reference and no trailing bytes; any other input is rejected.
func DecodeSectionArchive(data []byte) (SectionArchive, error) {
	c := New(data)
	value := decodeCodecMode(c, &sectionBlobCodec, 0, true, nil, "")
	if c.Err() != nil {
		return SectionArchive{}, fmt.Errorf("SECTION archive: %w", c.Err())
	}
	if value.version != 103 || c.At() != len(data) {
		return SectionArchive{}, fmt.Errorf("SECTION current archive version or tail: %w", ErrMismatch)
	}
	block := value.field("PropertyReference")
	if block == nil {
		return SectionArchive{}, fmt.Errorf("SECTION property-reference block: %w", ErrMismatch)
	}
	property := block.field("value")
	if property == nil || property.version != 101 {
		return SectionArchive{}, fmt.Errorf("SECTION current property-reference version: %w", ErrMismatch)
	}
	return SectionArchive{EditablePropertyOI: property.u32("EditablePropertyOI")}, nil
}
