package payload

// The enumerations a paragraph-value block is stored as, and the conversion
// every stored measurement in one goes through, owned once.
//
// A paragraph's alignment, line spacing, list type, number type and count mode
// reach the two CLIs through the same decoded ParagraphFormat. The tables live here
// because they are shared knowledge about the stored format, and they are
// correct whichever source the code arrives from.
//
// A code outside a table reports nothing rather than a guess, which is what a
// repository or package from an unvalidated Exstream version would most likely
// produce. Resolve one with designstate.Label.
var (
	// ParagraphAligns is the block's text alignment.
	ParagraphAligns = []string{"left", "right", "center", "justify"}

	// ParagraphLineSpacings is the enumerator beside the line height. Below class
	// version 62 it follows from the line height through a table of these same
	// seven values.
	ParagraphLineSpacings = []string{
		"single", "one-and-half", "double", "at-least", "exact", "multiple", "exact-word",
	}

	// ParagraphListTypes is the list type: zero, one and two are none, bullet
	// and number.
	ParagraphListTypes = []string{"none", "bullet", "number"}

	// ParagraphNumberTypes is the number list's counter style, in stored code
	// order. It is read only for a number list; a bullet has no counter style.
	ParagraphNumberTypes = []string{
		"num", "bullet", "alpha-upper", "alpha-lower", "roman-upper",
		"roman-lower", "num-paren", "alpha-upper-paren", "alpha-lower-paren",
		"roman-upper-paren", "roman-lower-paren", "text-upper", "text-mixed",
		"text-lower", "num-ordinal", "num-double-paren", "alpha-upper-double-paren",
		"alpha-lower-double-paren", "roman-upper-double-paren", "roman-lower-double-paren",
	}

	// ParagraphNumberCountModes is the number count mode argument stored for a
	// paragraph's number information.
	ParagraphNumberCountModes = []string{"auto", "restart", "never-restart"}

	// ParagraphKeepModes names the stored Boolean keep-together value. The same
	// two words name the keep-with-next value, which is tested against zero rather
	// than against one, so that member is resolved by ParagraphKeepMode rather than
	// by table position.
	ParagraphKeepModes = []string{"auto", "always"}
)

// ParagraphKeepMode names a keep Boolean tested against zero. Every nonzero
// stored value is always, so unlike the tables above this one cannot refuse a
// code.
func ParagraphKeepMode(code int32) string {
	if code == 0 {
		return ParagraphKeepModes[0]
	}
	return ParagraphKeepModes[1]
}

// A LayoutScaler converts one text body's stored design measurements to the
// canonical layout units both CLIs publish.
//
// Construction is the single place the conversion can be refused. A text
// payload that declared no scale pair cannot report a measurement in layout
// units at all, and reporting the raw design value under the same name would be
// a different quantity wearing the same label; so NewLayoutScaler returns false
// and the caller leaves the whole block set unreported. Once a scaler exists its
// denominator is positive, which is why Rounded and Truncated return one value
// and not two.
type LayoutScaler struct {
	resolution int64
}

// NewLayoutScaler returns the scaler for a text payload's measurements, or
// false when the payload declared no scale pair.
//
// Both members are required even though only the resolution divides. LayoutScale
// is the source's own numerator - a repository stores 1000 and a package Message
// can store 300 or 96 - and its presence is what proves the payload states a
// scale at all. CanonicalLayoutScale replaces it as the published numerator so
// that a source-specific value cannot make the two emitted documents report the
// same paragraph in different quantities.
func NewLayoutScaler(text TextRecord) (LayoutScaler, bool) {
	if text.LayoutScale <= 0 || text.DesignResolution <= 0 {
		return LayoutScaler{}, false
	}
	return LayoutScaler{resolution: int64(text.DesignResolution)}, true
}

// Rounded converts a signed design measurement to canonical layout units,
// rounding half away from zero.
func (s LayoutScaler) Rounded(value int32) int64 {
	numerator := int64(CanonicalLayoutScale)
	if value < 0 {
		return -((-int64(value)*numerator + s.resolution/2) / s.resolution)
	}
	return (int64(value)*numerator + s.resolution/2) / s.resolution
}

// Truncated is the same conversion, truncated toward zero. It applies to the
// line height of a length-spacing mode and to the default tab. A
// multiple-spacing line height is a factor in tenths, not a length, so it is
// the one block measurement that does not reach this conversion.
func (s LayoutScaler) Truncated(value int32) int64 {
	return int64(value) * int64(CanonicalLayoutScale) / s.resolution
}
