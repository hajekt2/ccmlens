package exstream

import (
	"strconv"
	"strings"
)

func supportObjectPropertyValue(kind, column, value string) string {
	if label := supportObjectEnumLabel(kind, column, value); label != "" {
		return label + " (" + value + ")"
	}
	return value
}

func searchKeyEnumLabel(column, code string) string {
	return supportObjectLabels["search_key"].enumLabel(column, code)
}

func fontPropertyName(column string) string {
	return fontLabels.propertyName(column)
}

func fontEnumLabel(column, code string) string {
	return fontLabels.enumLabel(column, code)
}

func boolCodeLabel(code string) string {
	switch normalizedBoolCode(code) {
	case "0":
		return "false"
	case "1":
		return "true"
	default:
		return ""
	}
}

func labelFromCodeOrText(code string, labels []string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return ""
	}
	if n, err := strconv.Atoi(trimmed); err == nil && n >= 0 && n < len(labels) {
		return labels[n]
	}
	normalized := strings.ToLower(trimmed)
	for _, label := range labels {
		if normalized == label {
			return label
		}
	}
	return ""
}
