package payload

// The enumerations a Variable's settings are stored as, owned once.
//
// A variable's data type, calculation method, and compute time reach the two
// CLIs by paths that share nothing. The design CLI reads them as columns of
// E_VARIABLE (ELEMDATATYPE, VALCALCMETHOD, COMPUTETIME), and the package CLI
// reads them as three consecutive words in a .pub catalog row. Both are the
// same enumeration written down twice, so the label for a given code lives here
// rather than once per CLI.
//
// It lives in payload rather than in either CLI: this is knowledge about the
// stored format, and it is correct whichever source the code arrives from.
//
// # Why these labels
//
// The format names some of these values twice, and the two names differ. The
// DXF spellings and the operator-visible names are the same enumeration under
// two spellings: what the DXF calls document and subaccount the UI calls
// Customer and All sections.
//
//	DXF / DTD          UI
//	document           Customer
//	subaccount         All sections
//	complete           Completion
//	initialize         Initialization
//	do-not-compute     Don't compute
//
// Reporting both dialects would mean two correct-looking answers that disagree,
// so one is chosen. The labels below are the operator's vocabulary where the two
// differ, with the DXF spelling kept where the UI has no distinct name of its
// own.
//
// # Position
//
// Position is the contract: each stored code is the ordinal of its value in the
// declared enumeration, and the labels below sit at those positions. Code 2 is
// all-sections; codes 1 and 8 are customer and named-section.

// The post-sort compute time is the same enumeration and both CLIs report it as
// post_sort from these labels.
//
// A code outside a table reports nothing rather than a guess, which is what a
// repository or package stored by a newer Exstream version may hold.
var (
	// VariableDataTypes is enumDataType: what the variable holds.
	VariableDataTypes = []string{
		"string", "integer", "boolean", "float", "date",
		"currency", "placeholder", "tagged-text", "unknown", "none",
	}

	// VariableCalcMethods is how a variable gets its value.
	// `formula` identifies a formula variable; a package stores a compiled body
	// for it.
	VariableCalcMethods = []string{
		"constant", "formula", "counter", "fileonly", "system", "crossref", "systemtable",
	}

	// VariableComputeTimes is when a variable is computed.
	//
	// `customer`, `all-sections`, and `completion` are the operator's names for the
	// values the DXF spells as `document`, `subaccount`, and `complete`.
	// `data-aggregration` follows the declaration rather than the exporter's
	// `data-aggregation` spelling.
	VariableComputeTimes = []string{
		"as-needed", "customer", "all-sections", "page", "row", "post-customer",
		"initialize", "completion", "named-section", "init-post-sort", "do-not-compute",
		"data-aggregration",
	}

	// VariableArrayTypes lists the two named array types. -1 and every other stored
	// code are unnamed.
	VariableArrayTypes      = []string{"static", "growing"}
	VariableArrayResets     = []string{"auto", "customer", "none", "section-name", "all-sections"}
	VariableNegativeFormats = []string{
		"minus", "minussp", "minusafter", "minusaftersp", "paren", "parensp", "brace", "bracesp", "c-rafter",
	}
	VariableValidationTypes = []string{
		"none", "value-range", "length-range", "eq", "gt", "gteq", "lt", "lteq", "ne", "function",
	}
	VariableValidationActions = []string{"continue", "setdefault", "error", "skip"}
	VariableLookupTypes       = []string{"static", "array", "arraysorted"}
	VariableLookupActions     = []string{"clear", "keep", "clearmsg", "keepmsg", "clearerr", "keeperr"}
	VariableLiveSelections    = []string{"none", "pick-0-or-1", "pick-1", "pick-n", "pick-n-to-m"}
	// VariableShowToUsers lists the four named variable-use values. A stored 4 is
	// unnamed.
	VariableShowToUsers = []string{"none", "personalize", "rule", "any"}
	VariableTraceLevels = []string{"none", "sourceline", "assigned", "all"}
	VariableWatchLevels = []string{"none", "changed", "set"}
)

// VariableImportTypes names only the codes the DXF export also names. A package
// stores a compacted code, so Empower is 32 in the repository and 21 in a
// package.
var VariableImportTypes = map[uint32]string{
	0: "none", 3: "tiff-g4", 4: "imageresource", 6: "tiffpassthrough",
	7: "jpegpassthrough", 10: "pdfpassthrough", 12: "pngpassthrough",
	21: "empower", 32: "empower",
}

// VariableFormatTypes is the variable format enumeration. Its stored values are
// sparse and therefore use a map. Codes absent from the table stay absent from
// public output.
var VariableFormatTypes = map[uint32]string{
	0: "custom", 1: "keep-blanks", 2: "trim-blanks", 3: "trim-leading-blanks", 4: "trim-trailing-blanks",
	5: "general-number", 6: "fixed-decimal", 7: "t/f", 8: "y/n", 9: "1/0", 10: "true/false",
	11: "yes/no", 12: "use-locale-specification", 13: "packed-left-to-right", 14: "packed-right-to-right",
	15: "binary-integer", 16: "binary-float", 17: "binary-double", 18: "locale-currency",
	19: "significant-decimal", 20: "fixed-or-integer", 21: "lower-keep-blanks", 22: "lower-trim-blanks",
	23: "lower-trim-leading-blanks", 24: "lower-trim-trailing-blanks", 25: "initcap-keep-blanks",
	26: "initcap-trim-blanks", 27: "initcap-trim-leading-blanks", 28: "initcap-trim-trailing-blanks",
	29: "packed-left-to-left", 30: "packed-right-to-left", 31: "zoned", 32: "alpha-upper", 33: "alpha-lower",
	34: "roman-upper", 35: "roman-lower", 36: "text-upper", 37: "text-mixed", 38: "text-lower",
	39: "hexadecimal-string", 40: "cobol-signed-trailing", 41: "binary-unsigned-short", 42: "binary-short",
	43: "percentage", 44: "percentage-x-100", 45: "fixed-decimal-with-currency", 46: "upper-keep-blanks",
	47: "upper-trim-blanks", 48: "upper-trim-leading-blanks", 49: "upper-trim-trailing-blanks",
	50: "cobol-signed-leading", 51: "cobol-separate-leading-sign", 52: "cobol-separate-sign",
	53: "cobol-phase3-signed", 54: "cobol-phase3-signed-trailing",
	56: "initcap-exceptions-keep-blanks", 57: "initcap-exceptions-trim-blanks",
	58: "initcap-exceptions-trim-leading-blanks", 59: "initcap-exceptions-trim-trailing-blanks",
	60: "binary-byte", 61: "binary-unsigned-byte", 62: "absolute-value", 63: "phone-number-parentheses-dash",
	64: "phone-number-parentheses-space", 65: "phone-number-dash", 66: "phone-number-space",
	67: "exceptions-only-keep-blanks", 68: "exceptions-only-trim-blanks",
	69: "exceptions-only-trim-leading-blanks", 70: "exceptions-only-trim-trailing-blanks",
	71: "lower-exceptions-keep-blanks", 72: "lower-exceptions-trim-blanks",
	73: "lower-exceptions-trim-leading-blanks", 74: "lower-exceptions-trim-trailing-blanks",
	75: "upper-exceptions-keep-blanks", 76: "upper-exceptions-trim-blanks",
	77: "upper-exceptions-trim-leading-blanks", 78: "upper-exceptions-trim-trailing-blanks",
	79: "sentence-keep-blanks", 80: "sentence-trim-blanks", 81: "sentence-trim-leading-blanks",
	82: "sentence-trim-trailing-blanks", 83: "sentence-exceptions-keep-blanks",
	84: "sentence-exceptions-trim-blanks", 85: "sentence-exceptions-trim-leading-blanks",
	86: "sentence-exceptions-trim-trailing-blanks", 87: "cobol-signed-trailing-ascii",
	88: "binary-64-bit-integer", 89: "reverse-keep-blanks", 90: "reverse-trim-blanks",
	91: "reverse-trim-leading-blanks", 92: "reverse-trim-trailing-blanks", 106: "date-mmddyy",
	149: "date-dd/mm/yyyy", 157: "date-yyyy-mm-dd", 160: "odbc-timestamp", 166: "date-dd.mm.yyyy",
	193: "raw-content", 194: "base64-encoded-content", 195: "ascii85-encoded-content",
	196: "fixed-or-integer-with-currency", 197: "rtf-content", 198: "plain-text-content",
	199: "composed-xml-dxf-content", 200: "placeholder-content", 201: "soap-timestamp",
}

// VariableCalcMethodFormula is the calculation method whose variables carry a
// formula body.
const VariableCalcMethodFormula = "formula"

// UndecodedVariableLeafReason is the availability reason for a stored setting
// leaf this build cannot give a value: a code outside its format table, or a
// group whose record did not validate. Both CLIs declare such a leaf with this
// text, so a cross-source comparison can match the two declarations.
const UndecodedVariableLeafReason = "the stored setting leaf has no decoded value"

// # Codes with no label
//
// Three stored codes have no published name, so they report no
// label and their leaf is declared not-decoded:
//
//   - ARRAYTYPE -1. Only 0 and 1 have names.
//   - FORMATTYPE 169. Format is typed as an integer and no name exists for the
//     format enumeration.
//   - SHOWTOUSERS 4. Only 0 through 3 have names.
//
// An absent attribute shows that no name exists for a value, not what the value
// means, so these codes get no label such as "unset".

// EnumOrdinalLabel resolves a stored ordinal against one of the tables above.
//
// The tables are positional because the stored value is the enumeration's own
// index, not a sparse code. A code the table does not cover reports nothing:
// the field region is not self-describing, so an unmapped ordinal is reported
// as unknown rather than mapped to whatever label happens to be nearby.
func EnumOrdinalLabel(labels []string, code uint32) string {
	if int(code) >= len(labels) {
		return ""
	}
	return labels[code]
}

// VariableSettingLabel resolves one of the settings shared by the repository
// and package readers. Field names follow the public JSON vocabulary rather
// than either storage schema. An unmapped code returns an empty label.
func VariableSettingLabel(field string, code uint32) string {
	switch field {
	case "boolean":
		return EnumOrdinalLabel([]string{"false", "true"}, code)
	case "dont_convert_html":
		// Both stored codes mean false, in the repository and in the package. This is a compatibility flag rather than a
		// conventional boolean despite its name.
		return EnumOrdinalLabel([]string{"false", "false"}, code)
	case "array_type":
		return EnumOrdinalLabel(VariableArrayTypes, code)
	case "array_reset":
		return EnumOrdinalLabel(VariableArrayResets, code)
	case "format_type":
		return VariableFormatTypes[code]
	case "negative_format":
		return EnumOrdinalLabel(VariableNegativeFormats, code)
	case "validation_type":
		return EnumOrdinalLabel(VariableValidationTypes, code)
	case "validation_action":
		return EnumOrdinalLabel(VariableValidationActions, code)
	case "lookup_type":
		return EnumOrdinalLabel(VariableLookupTypes, code)
	case "lookup_action":
		return EnumOrdinalLabel(VariableLookupActions, code)
	case "import_type":
		return VariableImportTypes[code]
	case "live_selection":
		return EnumOrdinalLabel(VariableLiveSelections, code)
	case "show_to_users":
		return EnumOrdinalLabel(VariableShowToUsers, code)
	case "trace_level":
		return EnumOrdinalLabel(VariableTraceLevels, code)
	case "watch_level":
		return EnumOrdinalLabel(VariableWatchLevels, code)
	default:
		return ""
	}
}
