package exstream

import "github.com/hajekt2/ccmlens/internal/payload"

// The object-level accessibility record.
//
// The CLI already reports accessibility at page, paragraph and language-object
// level, because those are relational columns. This is the level below: what a
// tagged PDF says about one drawing object - whether a screen reader announces
// it, what alternate text it announces, which structure element it becomes, and
// what language it is in.
//
// None of it is in a column: it is the metadata record inside the CONTENT
// payload. It is attached from the sequential read because the reader gets there
// by counting from byte zero, and it only reports anything when it consumed the
// payload to its last byte.

// A DecodedContentAccessibility is the tagged-PDF metadata of one object.
type DecodedContentAccessibility struct {
	// Order is the object's position in the tagged-PDF reading sequence. Zero is
	// meaningful and therefore not omitted.
	Order int64 `json:"order"`
	// ReadOptionCode is the read-option enumeration, which decides whether the
	// object is announced at all. `do-not-read` means a screen reader skips it.
	ReadOptionCode string `json:"read_option_code"`
	ReadOption     string `json:"read_option,omitempty"`
	// AlternateText is the alternate text announced in place of the object. It is
	// carried only when ReadOption is `read-alternate-text`, and it may contain
	// variable references in angle brackets, which are resolved at production
	// time rather than here.
	AlternateText string `json:"alt_text,omitempty"`
	// StructureTagCode is the structure-tag enumeration, the structure element
	// the object becomes.
	StructureTagCode string `json:"pdf_structure_tag_code"`
	StructureTag     string `json:"pdf_structure_tag,omitempty"`
	// LanguageCode is an index into the stored language table rather than a
	// locale identifier. LanguageName is carried in the payload only for a custom
	// language, which is what the sentinel below means.
	LanguageCode   string `json:"language_code"`
	Language       string `json:"language,omitempty"`
	LanguageName   string `json:"language_name,omitempty"`
	LanguageCustom bool   `json:"language_custom,omitempty"`
	// LanguageOptionCode is the accessibility-language option enumeration and
	// LanguageVariableOI the variable the language comes from when it is not fixed.
	// The same pair is reported for pages and paragraphs from relational columns,
	// under `accessibility_language_option`.
	LanguageOptionCode string `json:"accessibility_language_option_code"`
	LanguageVariableOI int64  `json:"accessibility_language_variable_oi,omitempty"`
	// TableHeaderID is the identifier a header cell publishes and
	// TableHeaderIDRefs the identifiers a body cell answers to. Together they
	// are what lets a screen reader read a table cell with its heading rather
	// than as a loose value.
	TableHeaderID     string   `json:"table_header_id,omitempty"`
	TableHeaderIDRefs []string `json:"table_header_id_refs,omitempty"`
}

// decodedAccessibility converts one metadata record.
//
// It reports every record the object carries, including the one that is all
// defaults, and that is deliberate. The default read option is `do-not-read`,
// which means a screen reader skips the object entirely - so an audit asking
// which objects are unreachable needs the default reported, not suppressed as
// uninteresting. Emitting only non-default records would hide the finding.
//
// A nil record is a different thing and does return nil: the object's class
// cannot carry accessibility metadata at all. That is an absent question rather
// than a default answer.
func decodedAccessibility(m *payload.MetadataRecord) *DecodedContentAccessibility {
	if m == nil {
		return nil
	}
	out := &DecodedContentAccessibility{
		Order:              int64(m.Order),
		ReadOptionCode:     formatEnumCode(int64(m.Options)),
		ReadOption:         contentPayloadEnumLabel(metaDataOptionLabels, int64(m.Options)),
		AlternateText:      m.AlternateText,
		StructureTagCode:   formatEnumCode(int64(m.StructureTag)),
		StructureTag:       contentPayloadEnumLabel(pdfStructureTagLabels, int64(m.StructureTag)),
		LanguageCode:       formatEnumCode(int64(m.Language)),
		LanguageName:       m.LanguageName,
		LanguageOptionCode: formatEnumCode(int64(m.LanguageOption)),
		LanguageVariableOI: int64(m.ScopedLanguageVariable),
		TableHeaderID:      m.TableHeaderID,
		TableHeaderIDRefs:  m.TableHeaderIDRefs,
	}
	if m.Language == payload.MetadataRecordCustomLanguage {
		out.LanguageCustom = true
	} else {
		out.Language = contentPayloadEnumLabel(metaLanguageLabels, int64(m.Language))
	}
	return out
}

// decodedHyperlinkMetadataRecord keeps link.Meta presence distinct from an
// all-default record. Its labels use the same stored tables as object-level
// accessibility metadata, and the custom language name is emitted only for
// the custom-language sentinel.
func decodedHyperlinkMetadataRecord(m *payload.MetadataRecord) *DecodedContentHyperlinkMetadataRecord {
	if m == nil {
		return nil
	}
	out := &DecodedContentHyperlinkMetadataRecord{
		Order:         int64(m.Order),
		OptionsCode:   formatEnumCode(int64(m.Options)),
		Options:       contentPayloadEnumLabel(metaDataOptionLabels, int64(m.Options)),
		AlternateText: m.AlternateText,
		LanguageCode:  formatEnumCode(int64(m.Language)),
		LanguageName:  m.LanguageName,
	}
	if m.Language != payload.MetadataRecordCustomLanguage {
		out.Language = contentPayloadEnumLabel(metaLanguageLabels, int64(m.Language))
	}
	return out
}
