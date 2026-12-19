package pub

import "github.com/hajekt2/ccmlens/internal/payload"

// Object type codes, report labels, and section order.
// The report prints the label in a twelve-character field, so a label is
// truncated to twelve characters at render time. Labels are stored here in
// full rather than pre-abbreviated.

const reportLabelWidth = 12

// reportSections is the order the report lists sections in. Only these types
// appear in a report; other catalog rows are internal and are not listed.
var reportSections = []uint32{
	10, 24, 206, 205, 6, 21, 87, 30, 159, 35, 15, 214, 4, 223, 221, 260, 19, 20, 83,
	267, 31, 32, 141, 142, 148, 14, 13, 218, 22, 26, 96, 97, 175, 23, 2, 27, 17,
	3, 94, 107, 143, 231, 274, 256, 232, 229, 308, 251, 315, 325, 328, 332, 358,
}

var _, reportLabels = payload.ObjectTypeMappings()

// unreportedObjectTypes are catalog types that carry a real design object which
// the report has no section for, mapped to the object type name the inventory
// reports. They reach public output without a report label.
//
// Type 151 is the paper bin contents object. Every catalog field matches the
// BIN_CONTENTS rows in the design databases the design CLI reads.
var unreportedObjectTypes = map[uint32]string{151: "Bin Contents"}

// unreproducedReportTypes are object classes the report lists but this parser
// cannot reproduce, mapped to the stored label for each. Their rows are
// omitted and counted as unsupported rather than guessed at, so the omission
// is stated instead of being silent.
//
// Add-in is type 111 and no stored record for it is established here.
var unreproducedReportTypes = map[uint32]string{111: "Add-in"}

// CatalogTypeName names a catalog type code where this parser knows the format's
// own label for it, and returns an empty string where it does not. It exists so
// that a message about an omitted type can say what was omitted: the type code
// alone identifies the class to this parser, but not to a reader.
func CatalogTypeName(typeCode uint32) string {
	if name := objectTypeName(typeCode); name != "" {
		return name
	}
	return unreproducedReportTypes[typeCode]
}

// unversionedTypes hold a numeric version in the catalog but report no value.
// The report's versioning rule decides this; this set records the types stored
// without a version.
var unversionedTypes = map[uint32]bool{
	13: true, 14: true, 22: true, 96: true, 141: true, 142: true, 260: true,
	221: true, 325: true, 328: true, 332: true,
}

// Named Colors is special-cased in the report: it emits a literal name with no
// version or timestamp, and only for the first matching row.
const (
	namedColorsTypeCode uint32 = 142
	namedColorsName            = "MASTER LIST"
	outputTypeCode      uint32 = 27
	viewerOutputName           = "Exstream Viewer"
	variableTypeCode    uint32 = 35
	functionTypeCode    uint32 = 159
	fileTypeCode        uint32 = 15
)

func truncateLabel(label string) string {
	if len(label) <= reportLabelWidth {
		return label
	}
	return label[:reportLabelWidth]
}
