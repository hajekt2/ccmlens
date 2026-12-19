package designstate

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The object-type vocabulary.
//
// object_type is not decoration. It groups the inventory, it orders it, and it
// is half of the name-and-path fallback a consumer uses when two documents come
// from unrelated repository lineages and their OI spaces cannot be trusted. Two
// producers that write different words for the same design object class would
// leave OI equality as the only thing that ever pairs, which is exactly the
// case the fallback exists for.
//
// So the vocabulary is one word list, written here rather than in either
// producer. The form is lower case with underscores, singular, and named after
// the design object rather than after either reader's internal label: the
// repository calls a paragraph a paragraph and so does a package catalog, and
// where the two use different words the difference is usually a real difference
// in what the object is.
//
// A source that carries an object class this list does not name is not wrong
// and must not be dropped. It writes the class through ObjectTypeFromLabel,
// which produces the same word for the same label on both sides, and the
// constant is added here when a second source proves it is the same object.
const (
	ObjectTypeApplication      = "application"
	ObjectTypeDocument         = "document"
	ObjectTypePage             = "page"
	ObjectTypePageTemplate     = "page_template"
	ObjectTypeSection          = "section"
	ObjectTypeParagraph        = "paragraph"
	ObjectTypeMessage          = "message"
	ObjectTypeView             = "view"
	ObjectTypeLibraryComponent = "library_component"
	ObjectTypeVariable         = "variable"
	ObjectTypeRule             = "rule"
	ObjectTypeFunction         = "function"
	ObjectTypeDataFile         = "data_file"
	ObjectTypeOutputDevice     = "output_device"
	ObjectTypeField            = "field"
	ObjectTypeBarcode          = "barcode"
	ObjectTypeSearchKey        = "search_key"
	ObjectTypeFont             = "font"
	ObjectTypeNamedColor       = "named_color"
	ObjectTypeLanguage         = "language"

	// ObjectTypeFlowTarget is a named flow: a repository keeps it in NAMED_FLOW
	// and a package labels the class "Flow Target", so the contract takes the
	// package's word.
	ObjectTypeFlowTarget = "flow_target"

	// ObjectTypeLocale is a regional settings row: the number and date
	// formatting a design composes with. A package names it "Locale" and a
	// repository keeps it in REGIONAL_SETTINGS, so the contract takes the
	// package's word and the repository's table is where the word comes from.
	ObjectTypeLocale = "locale"

	// ObjectTypePackage is the subject of a package document: the package
	// itself, which is the one object a repository never has.
	ObjectTypePackage = "package"
)

// objectTypeAliases are the classes the two sources name differently for the
// same design object, mapped from the mechanically normalized form onto the
// contract's word.
//
// Mechanical normalization cannot close these: the format's package report
// calls a data file a "File" and an output device an "Output", and no
// case-and-underscore rule turns either into the repository's word. Left
// unmapped, one class arrives as two words and every one of its objects reads
// as added on one side and removed on the other.
//
// Each entry maps the package's class word to the repository's word for the
// same class, so objects of one class pair by OI and name across the two
// sources.
//
// Named colours are deliberately NOT aliased. A repository holds one object per
// colour and a package holds one palette, so they share no identity and are
// genuinely different objects.
//
// Components is aliased from the stored type table: a package catalog
// reports catalog type 87 under the label "Components", and the shared type
// table gives that same type 87 the repository table LIBRARYCOMPONENT. One class
// under two names is exactly what this map exists to close: left as
// "components", a package's component would never pair with a repository's
// library_component, and a document declaring that class absent could not be
// contradicted by its own objects.
var objectTypeAliases = map[string]string{
	"components": ObjectTypeLibraryComponent,
	"file":       ObjectTypeDataFile,
	"output":     ObjectTypeOutputDevice,
}

// ObjectTypeForMessagePageType names the design object class of one Message
// row from the page type it stores.
//
// # Why a row needs classifying at all
//
// A repository keeps every page, every paragraph and every message in
// one table, MESSAGE, and tells them apart by MSGPAGETYPE. Neither producer can
// therefore name such a row from where it found it: the repository reader
// reaches the same row as a page through a document, as a paragraph through a
// section, and as a bare reference through an inventory, and a package labels
// the row from the stored catalog type. Naming it by the route would give one
// design object two words - the same OI and the same name arriving as paragraph
// on one side and message on the other, so that it never paired and its wording
// was never compared.
//
// # The page type decides
//
// The stored page type alone decides the object class:
//
//	MSGPAGETYPE 8  paragraph
//	MSGPAGETYPE 0  message
//	otherwise      page
//
// The words are read out of payload.MessagePageTypes rather than compared as
// literals here, so the value set stays the single source.
//
// A code the enumeration does not cover reports nothing, which is the same
// fail-closed rule Label applies to every other stored code: the caller keeps
// whatever it already knew rather than being handed a guess.
func ObjectTypeForMessagePageType(code int64) (string, bool) {
	pageType, ok := Label(payload.MessagePageTypes, code)
	if !ok {
		return "", false
	}
	switch pageType {
	case "paragraph":
		return ObjectTypeParagraph, true
	case "text":
		return ObjectTypeMessage, true
	default:
		// Every remaining value is a page arrangement rather than a separate
		// class - graphic, insert, both, page, msg-analysis, multipleup, form -
		// and the design CLI's own object families draw the line in the same
		// place, selecting paragraphs with MSGPAGETYPE = 8 and pages
		// with MSGPAGETYPE <> 8.
		return ObjectTypePage, true
	}
}

// ObjectTypeFromLabel converts a format object label to the contract's form.
//
// A package catalog names its object classes the way the stored report
// does - "Page Template", "Search Key", "Cascading Style Sheet" - while a
// repository reader names the same classes as table-derived words. Running both
// through one conversion is what stops the two from arriving at "page_template"
// and "pagetemplate" for one class.
//
// Every run of characters that is neither a letter nor a digit becomes one
// underscore, and the result is lower case with no leading or trailing
// underscore. It is not a lookup table: a label this build has never seen still
// converts, and converts the same way on both sides.
func ObjectTypeFromLabel(label string) string {
	var out strings.Builder
	out.Grow(len(label))
	pendingSeparator := false
	for _, symbol := range label {
		switch {
		case symbol >= 'a' && symbol <= 'z', symbol >= '0' && symbol <= '9':
			if pendingSeparator && out.Len() > 0 {
				out.WriteByte('_')
			}
			pendingSeparator = false
			out.WriteRune(symbol)
		case symbol >= 'A' && symbol <= 'Z':
			if pendingSeparator && out.Len() > 0 {
				out.WriteByte('_')
			}
			pendingSeparator = false
			out.WriteRune(symbol + ('a' - 'A'))
		default:
			pendingSeparator = true
		}
	}
	normalized := out.String()
	if aliased, ok := objectTypeAliases[normalized]; ok {
		return aliased
	}
	return normalized
}
