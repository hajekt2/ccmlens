package exstream

import (
	"fmt"
	"strings"
)

var outputQueueEnumLabels = map[string]map[string]string{
	"BOOL": {
		"0":     "false",
		"1":     "true",
		"false": "false",
		"true":  "true",
	},
	"DATASOURCETYPE": {
		"0": "file",
	},
	"JOGTYPE": {
		"0": "none",
	},
	"MUPUSE": {
		"0": "none",
	},
	"PAGESORTING": {
		"0": "none-normal",
	},
	"PLACEAFTER": {
		"0":     "do-not-split-after-event",
		"1":     "split-after-event",
		"false": "do-not-split-after-event",
		"true":  "split-after-event",
	},
	"QUEUETYPE": {
		"0": "normal-full-production",
	},
	"REPFILEBREAK": {
		"0": "none",
		"1": "when-queue-breaks",
	},
	"WHOLECUSTFILES": {
		"0": "normal",
		"1": "each-customer-printable",
	},
}

func outputQueueEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	return outputQueueEnumLabels[column][code]
}

func outputQueueEnumWarnings(row map[string]string) []string {
	values := map[string]string{
		"QUEUETYPE":          row["QUEUETYPE"],
		"DISABLEPRINT":       row["DISABLEPRINT"],
		"JOGTYPE":            row["JOGTYPE"],
		"PLACEAFTER":         row["PLACEAFTER"],
		"CANSPLITDOC":        row["CANSPLITDOC"],
		"WHOLECUSTFILES":     row["WHOLECUSTFILES"],
		"REPFILEBREAK":       row["REPFILEBREAK"],
		"HEADEREVERYPAGE":    row["HEADEREVERYPAGE"],
		"TEST_ESIG_DS_TYPE":  row["TEST_ESIG_DS_TYPE"],
		"PROD_ESIG_DS_TYPE":  row["PROD_ESIG_DS_TYPE"],
		"PAGESORTING":        row["PAGESORTING"],
		"SORTOUTPUT":         row["SORTOUTPUT"],
		"BREAKSPRESORT":      row["BREAKSPRESORT"],
		"MUPUSE":             row["MUPUSE"],
		"SEQ_NS_MUP":         row["SEQ_NS_MUP"],
		"BRK_CST_IS_MUP_GRP": row["BRK_CST_IS_MUP_GRP"],
	}
	enumColumn := map[string]string{
		"DISABLEPRINT":       "BOOL",
		"CANSPLITDOC":        "BOOL",
		"HEADEREVERYPAGE":    "BOOL",
		"TEST_ESIG_DS_TYPE":  "DATASOURCETYPE",
		"PROD_ESIG_DS_TYPE":  "DATASOURCETYPE",
		"SORTOUTPUT":         "BOOL",
		"BREAKSPRESORT":      "BOOL",
		"SEQ_NS_MUP":         "BOOL",
		"BRK_CST_IS_MUP_GRP": "BOOL",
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
		if outputQueueEnumLabels[lookupColumn][code] == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped OUTPUT_QUEUE %s code %q; the label for this value is not established", column, code))
		}
	}
	return uniqueStrings(warnings)
}
