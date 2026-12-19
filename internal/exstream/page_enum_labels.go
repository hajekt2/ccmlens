package exstream

import (
	"fmt"
	"sort"
	"strings"
)

var pageEnumLabels = map[string]map[string]string{
	"BOOL": {
		"0":     "false",
		"1":     "true",
		"false": "false",
		"true":  "true",
	},
	"ACCESS_LANG_OPTION": {
		"0": "static",
	},
	"BINTERVIEW": {
		"0":     "false",
		"1":     "always",
		"false": "false",
		"true":  "always",
	},
	"FLOWTYPE": {
		"0": "none",
		"1": "repeat",
		"2": "specific",
		"3": "warning",
		"4": "error",
	},
	"JURISDICTIONUSE": {
		"0": "all",
		"1": "specified",
		"2": "except",
	},
	"LIVEHIDEOPTION": {
		"0": "cannot-be-hidden",
	},
	"MSGPAGETYPE": {
		"4": "page",
		"8": "paragraph",
	},
	"PAGEORIENTATION": {
		"0": "portrait",
		"1": "landscape",
	},
	"PAGEPLACEMENT": {
		"0": "any",
		"1": "front-matching-paper-type-allowed-on-back",
		"2": "front-nothing-on-back",
	},
	"TYPE_NAME": {
		"0": "do-not-read-text",
		"1": "read-alternate-text",
		"2": "read-object-text",
	},
}

func pageEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	return pageEnumLabels[column][code]
}

var layoutFrameEnumLabels = map[string]map[string]string{
	"CONTENTTYPE": {
		"0": "empty",
		"1": "text",
		"2": "formatted-text",
		"3": "image",
	},
	"FLOWAROUND": {
		"0": "none",
		"1": "fit",
		"2": "rect",
	},
	"FLOWCONTROL": {
		"0": "none",
		"1": "all",
		"2": "in-only",
		"3": "out-only",
	},
	"FOOTNOTETYPE": {
		"0": "none",
		"1": "pageonly",
		"2": "any",
	},
	"RELTOABOVE": {
		"0": "none",
		"1": "relative",
		"2": "relative-fixed",
	},
	"MULTIMESSAGETYPE": {
		"0": "single",
		"1": "specified",
		"2": "no-limit",
	},
	"ORIENTATION": {
		"0": "portrait",
		"1": "landscape",
		"2": "portrait-reversed",
		"3": "landscape-reversed",
	},
	"SPACEUSE": {
		"0": "templateonly",
		"1": "samemsgtype",
		"2": "any",
		"3": "passthrough",
	},
}

func layoutFrameEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	return layoutFrameEnumLabels[column][code]
}

func pageEnumWarnings(row map[string]string) []string {
	values := map[string]string{
		"MSGPAGETYPE":        row["MSGPAGETYPE"],
		"PAGEORIENTATION":    row["PAGEORIENTATION"],
		"PAGEDUPLEX":         row["PAGEDUPLEX"],
		"PAGEPLACEMENT":      row["PAGEPLACEMENT"],
		"USE_FOR_CBD_ONLY":   row["USE_FOR_CBD_ONLY"],
		"DEFAULTBACKGROUND":  row["DEFAULTBACKGROUND"],
		"FLOWTYPE":           row["FLOWTYPE"],
		"CANSPLITTEXT":       row["CANSPLITTEXT"],
		"BINTERVIEW":         row["BINTERVIEW"],
		"BWEBFORM":           row["BWEBFORM"],
		"LIVEHIDEOPTION":     row["LIVEHIDEOPTION"],
		"TYPE_NAME":          row["TYPE_NAME"],
		"ACCESS_LANG_OPTION": row["ACCESS_LANG_OPTION"],
		"SENDDEFAULT":        row["SENDDEFAULT"],
		"JURISDICTIONUSE":    row["JURISDICTIONUSE"],
	}
	enumColumn := map[string]string{
		"PAGEDUPLEX":        "BOOL",
		"USE_FOR_CBD_ONLY":  "BOOL",
		"DEFAULTBACKGROUND": "BOOL",
		"CANSPLITTEXT":      "BOOL",
		"BWEBFORM":          "BOOL",
		"SENDDEFAULT":       "BOOL",
	}
	var warnings []string
	for column, code := range values {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		lookupColumn := column
		if mapped := enumColumn[column]; mapped != "" {
			lookupColumn = mapped
		}
		if pageEnumLabels[lookupColumn][code] == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped MESSAGE %s code %q; the label for this value is not established", column, code))
		}
	}
	sort.Strings(warnings)
	return uniqueStrings(warnings)
}
