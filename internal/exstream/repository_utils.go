package exstream

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/database"
)

func normalizedBoolCode(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "false", "no", "0":
		return "0"
	case "true", "yes", "1", "-1":
		return "1"
	default:
		return strings.TrimSpace(code)
	}
}

func variableEnumWarnings(row map[string]string) []string {
	columns := []string{
		"VALCALCMETHOD",
		"COMPUTETIME",
		"COMPTIME_POSTSORT",
		"ARRAYRESET",
		"ELEMDATATYPE",
		"ARRAYTYPE",
		"SHOWTOUSERS",
		"IMPORTTYPE",
		"IMPORTKEEP",
		"IMPORTUNIQUE",
		"IMPORTHASVARS",
		"LOOKUPTYPE",
		"LOOKUPACTION",
		"VALIDTYPE",
		"VALIDACTION",
		"FORMATTYPE",
		"FORMATZERO",
		"FORMATNEG",
		"BCONVYEN",
		"BLIVEINTERVIEW",
		"CURRENCY_AFTER_NEG",
		"CURRENCY_AFTER_NUM",
		"CURRENCY_IN_PAREN",
		"ELIVESELECT",
		"ISCASRESOURCE",
		"PRIV_MASK_ALL",
		"AUTOLOOKUP",
		"LANGUAGEDEPENDENT",
		"LATECOMPOSE",
		"NOBREAK",
		"CANSETSYSTEMVAR",
		"DONT_CONVERT_HTML",
		"USE_LEGACY_BEHAVIO",
		"USE_LOCALE_SYMBOL",
		"TRACELEVEL",
		"WATCHLEVEL",
	}
	var warnings []string
	for _, column := range columns {
		code := strings.TrimSpace(row[column])
		if code == "" {
			continue
		}
		if variableEnumLabel(column, code) == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped %s code %q; the label for this value is not established", column, code))
		}
	}
	return warnings
}

// valueString renders the repository view's wall-clock spelling.
// Driver-value dispatch belongs to the database helper; this projection selects
// seconds without a zone, matching stored SQLite text. It is not a stored image.
func valueString(value any) string {
	return database.LegacyColumnText(value, "2006-01-02 15:04:05")
}

// recordedInt reports the integer a scanned column states, or nil when it
// states none. It builds on valueString because the driver-type disagreement is
// the same one, with the addition that a repository copy converted from Access
// keeps some declared-INTEGER columns as text and writes an empty string where
// the source held no value. An unreadable value is therefore reported as an
// absent one rather than coerced to zero, which would invent a fact.
func recordedInt(value any) *int64 {
	text := strings.TrimSpace(valueString(value))
	if text == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func truthyDBValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case int64:
		return v == 1 || v == -1
	case int:
		return v == 1 || v == -1
	default:
		normalized := strings.ToLower(strings.TrimSpace(valueString(value)))
		return normalized == "1" || normalized == "-1" || normalized == "true" || normalized == "yes"
	}
}

func sortedIntKeys(values map[int64]bool) []int64 {
	result := make([]int64, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func sortedStringKeys(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func uniqueInt64s(values []int64) []int64 {
	seen := map[int64]bool{}
	var result []int64
	for _, value := range values {
		if value == 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	var result []string
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func hasAnyValue(values ...string) bool {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && trimmed != "0" {
			return true
		}
	}
	return false
}

func objectRefPtr(ref ObjectRef) *ObjectRef {
	return &ref
}

func pageInches(raw string) string {
	value := parseInt(raw)
	if value == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(value)/1000, 'f', 3, 64)
}

func extractFunctionCalls(formula string) []string {
	seen := map[string]bool{}
	var result []string
	for i := 0; i < len(formula); i++ {
		if formula[i] != '(' {
			continue
		}
		j := i - 1
		for j >= 0 && ((formula[j] >= 'A' && formula[j] <= 'Z') || (formula[j] >= 'a' && formula[j] <= 'z') || (formula[j] >= '0' && formula[j] <= '9') || formula[j] == '_') {
			j--
		}
		name := strings.TrimSpace(formula[j+1 : i])
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}
