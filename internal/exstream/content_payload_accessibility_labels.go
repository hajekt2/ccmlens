package exstream

import "strconv"

// The accessibility enums a CONTENT payload carries.
//
// These three are not repository columns and have no entry in the enum-label
// tables the relational commands use. They live only inside a metadata record
// in the payload, and their values are indexes into the stored enum
// tables.
//
// The names below are the format's, in the enum order it uses, so
// every stored code in the table is labelled.
//
// The label is advisory and the code is authoritative. Every field these label
// is emitted as a code as well, so a repository generation that extends an enum
// past what is covered here reports an unlabelled code rather than a wrong
// label.

// metaDataOptionLabels is the metadata-options enum, which decides whether a
// screen reader announces the object at all.
//
// Option 0 never has metadata; option 1 requires non-empty alternate text; any
// other value does have metadata.
var metaDataOptionLabels = map[int64]string{
	0: "do-not-read",
	1: "read-alternate-text",
	2: "read-object-text",
}

// pdfStructureTagLabels is the structure-tag enum, the structure element an
// object becomes in a tagged PDF. The values are the PDF specification's
// structure types under the stored names.
var pdfStructureTagLabels = map[int64]string{
	0: "default", 1: "document", 2: "part", 3: "division", 4: "article",
	5: "section", 6: "paragraph", 7: "heading", 8: "heading1", 9: "heading2",
	10: "heading3", 11: "heading4", 12: "heading5", 13: "heading6", 14: "list",
	15: "list-item", 16: "label", 17: "list-body", 18: "block-quote",
	19: "caption", 20: "index", 21: "toc", 22: "toc-item", 23: "table",
	24: "table-row", 25: "table-data-cell", 26: "table-header-cell",
	27: "bibliography", 28: "quote", 29: "span", 30: "code", 31: "figure",
	32: "form", 33: "formula", 34: "link", 35: "note", 36: "reference",
}

// metaLanguageLabels is the language enum, the language a tagged PDF declares
// for the object.
//
// It is an index into the stored table of language names, not a locale
// identifier, which is why it needs a table here at all. The sentinel 99999
// means the language is not one of these and the name is carried in the payload
// instead; payload.MetadataRecordCustomLanguage is that value.
var metaLanguageLabels = map[int64]string{
	0: "default", 1: "catalan", 2: "chinese", 3: "chinese-tw", 4: "chinese-hk",
	5: "czech", 6: "danish", 7: "dutch", 8: "english-us", 9: "english-au",
	10: "english-uk", 11: "finnish", 12: "french", 13: "french-ca", 14: "german",
	15: "hungarian", 16: "italian", 17: "norway-bokmal", 18: "newnorway",
	19: "polish", 20: "portug", 21: "brazil", 22: "russian", 23: "spanish",
	24: "swedish", 25: "japanese", 26: "arabic", 27: "armenian",
	28: "chinese-sg", 29: "farsi", 30: "hmong", 31: "khmer", 32: "korean",
	33: "navajo", 34: "punjabi", 35: "tagalog", 36: "vietnamese", 37: "amharic",
	38: "bengali", 39: "cebuano", 40: "french-creole", 41: "gujarati",
	42: "hawaiian", 43: "hindi", 44: "igbo", 45: "ilokano", 46: "kru", 47: "lao",
	48: "marshallese", 49: "napali", 50: "oromo", 51: "pohnpeian",
	52: "romanian", 53: "samoan", 54: "thai", 55: "tongan", 56: "turkish",
	57: "ukranian", 58: "urdu", 59: "yoruba", 60: "norway",
}

// contentPayloadEnumLabel returns the label for a value, or the empty string
// when the table does not have one. An absent label is reported as absent
// rather than guessed, because the code beside it already carries the value.
func contentPayloadEnumLabel(labels map[int64]string, value int64) string {
	return labels[value]
}

// formatEnumCode renders a code for the JSON output, which reports enum codes
// as strings to match the relational commands' `*_code` fields.
func formatEnumCode(value int64) string { return strconv.FormatInt(value, 10) }
