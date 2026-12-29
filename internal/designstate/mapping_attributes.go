package designstate

import "fmt"

// PathDataFileMappingAttribute is where a data file declares a mapping whose
// attribute it cannot name.
const PathDataFileMappingAttribute = "data_file.mappings[].attribute"

// ElementTextPart is the stored part number of a mapping that reads the text of
// its element. A part number of zero or more counts the attributes the element
// lists. No meaning is established for any other number.
const ElementTextPart int64 = -2

// MappingAttributes names the XML attribute each mapping of one data file reads,
// and remembers the mappings it could not name.
type MappingAttributes struct {
	unnamed int
	first   string
}

// Name returns the attribute a mapping reads, or an empty string for one that
// reads the text of its element. path is the element's, for the declaration.
func (m *MappingAttributes) Name(path string, part int64, attributes []string) string {
	switch {
	case part == ElementTextPart:
		return ""
	case part >= 0 && part < int64(len(attributes)):
		return attributes[part]
	}
	if m.unnamed == 0 {
		m.first = fmt.Sprintf("%s part %d of %d attributes", path, part, len(attributes))
	}
	m.unnamed++
	return ""
}

// Unnamed returns why some mappings carry no attribute although they do not read
// the text of their element, or an empty string when there are none.
func (m *MappingAttributes) Unnamed() string {
	if m.unnamed == 0 {
		return ""
	}
	return fmt.Sprintf("%d mapping(s) read a part of their element that is neither its text nor an attribute it lists; the first is %s", m.unnamed, m.first)
}
