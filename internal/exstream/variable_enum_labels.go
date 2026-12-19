package exstream

import (
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// variableSharedEnumFields maps repository columns onto the public variable
// vocabulary shared with the package reader. The label tables themselves live
// in payload because both storage paths carry the same format enumerations.
var variableSharedEnumFields = map[string]string{
	"AUTOLOOKUP":         "boolean",
	"BLIVEINTERVIEW":     "boolean",
	"ARRAYRESET":         "array_reset",
	"ARRAYTYPE":          "array_type",
	"CANSETSYSTEMVAR":    "boolean",
	"BCONVYEN":           "boolean",
	"DONT_CONVERT_HTML":  "dont_convert_html",
	"EXCLDATASHEET":      "boolean",
	"FORMATNEG":          "negative_format",
	"FORMATTYPE":         "format_type",
	"FORMATZERO":         "boolean",
	"CURRENCY_AFTER_NEG": "boolean",
	"CURRENCY_AFTER_NUM": "boolean",
	"CURRENCY_IN_PAREN":  "boolean",
	"IMPORTHASVARS":      "boolean",
	"IMPORTTYPE":         "import_type",
	"IMPORTUNIQUE":       "boolean",
	"LANGUAGEDEPENDENT":  "boolean",
	"LATECOMPOSE":        "boolean",
	"ELIVESELECT":        "live_selection",
	"LOOKUPACTION":       "lookup_action",
	"LOOKUPTYPE":         "lookup_type",
	"MULTIVALUED":        "boolean",
	"NOBREAK":            "boolean",
	"SHOWTOUSERS":        "show_to_users",
	"TRACELEVEL":         "trace_level",
	"VALIDACTION":        "validation_action",
	"VALIDTYPE":          "validation_type",
	"PRIV_MASK_ALL":      "boolean",
	"ISCASRESOURCE":      "boolean",
	"USE_LEGACY_BEHAVIO": "boolean",
	"USE_LOCALE_SYMBOL":  "boolean",
	"WATCHLEVEL":         "watch_level",
}

// variableEnumLabels contains the non-enumerated repository values that the
// design description still renders as labels. Import keep is an integer in the
// DTD, so it is deliberately not part of payload's format enum tables.
var variableEnumLabels = map[string]map[string]string{
	"IMPORTKEEP": {
		"1": "1",
		"5": "5",
	},
}

// variableOrdinalEnums are the columns whose stored value is an ordinal of a
// format enumeration the package CLI reads too. COMPTIME_POSTSORT is the same
// enumeration as COMPUTETIME; the DTD gives both attributes enumComputeTime.
var variableOrdinalEnums = map[string][]string{
	"ELEMDATATYPE":      payload.VariableDataTypes,
	"VALCALCMETHOD":     payload.VariableCalcMethods,
	"COMPUTETIME":       payload.VariableComputeTimes,
	"COMPTIME_POSTSORT": payload.VariableComputeTimes,
}

// unlabelledEnumColumns names the enumerated columns that store a code the format
// table cannot label. An empty column is not one of them: it resolves to the
// zero label or is unstated, and the callers already decide which.
func unlabelledEnumColumns(scalar designmodel.VariableScalars) []string {
	columns := make([]string, 0, len(variableSharedEnumFields)+len(variableOrdinalEnums))
	for column := range variableSharedEnumFields {
		columns = append(columns, column)
	}
	for column := range variableOrdinalEnums {
		if _, shared := variableSharedEnumFields[column]; !shared {
			columns = append(columns, column)
		}
	}
	sort.Strings(columns)
	var unlabelled []string
	for _, column := range columns {
		if strings.TrimSpace(scalar.Text(column)) != "" && variableScalarLabel(scalar, column) == "" {
			unlabelled = append(unlabelled, column)
		}
	}
	return unlabelled
}

func variableEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if labels, ok := variableOrdinalEnums[column]; ok {
		ordinal, err := strconv.ParseUint(code, 10, 32)
		if err != nil {
			return ""
		}
		if column == "COMPUTETIME" || column == "COMPTIME_POSTSORT" {
			// Decode the fetched value; *_code and raw columns still
			// report the stored code. Descriptions and states share this rule.
			ordinal = uint64(uint32(designmodel.VariableReadComputeTime(int32(ordinal))))
		}
		return payload.EnumOrdinalLabel(labels, uint32(ordinal))
	}
	if field, ok := variableSharedEnumFields[column]; ok {
		// Access stores a true boolean as -1, so a boolean column is normalized
		// before it is read as an ordinal. An ordinal enumeration is not
		// normalized: -1 there is a value outside the format's table, and
		// coercing it to 1 would report the second label of that table as
		// though the repository had stored it. ARRAYTYPE can hold rows storing -1
		// and would otherwise be reported as `growing`.
		candidates := []string{code}
		if field == "boolean" {
			candidates = append(candidates, normalizedBoolCode(code))
		}
		for _, candidate := range candidates {
			ordinal, err := strconv.ParseUint(candidate, 10, 32)
			if err == nil {
				if label := payload.VariableSettingLabel(field, uint32(ordinal)); label != "" {
					return label
				}
			}
		}
		return ""
	}
	if label := variableEnumLabels[column][code]; label != "" {
		return label
	}
	normalized := normalizedBoolCode(code)
	if normalized != code {
		return variableEnumLabels[column][normalized]
	}
	return ""
}

func functionEnumLabel(column, code string) string {
	switch column {
	case "EDATATYPE":
		return variableEnumLabel("ELEMDATATYPE", code)
	case "ETRACELEVEL":
		return variableEnumLabel("TRACELEVEL", code)
	case "BSTATIC":
		return variableEnumLabel("IMPORTUNIQUE", code)
	default:
		return ""
	}
}

func fieldEnumLabel(column, code string) string {
	switch column {
	case "BFILL", "BAUTOSIZE":
		return variableEnumLabel("IMPORTUNIQUE", code)
	default:
		return ""
	}
}
