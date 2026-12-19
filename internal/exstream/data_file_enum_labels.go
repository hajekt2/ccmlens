package exstream

import (
	"fmt"
	"sort"
	"strings"
)

var dataFileEnumLabels = map[string]map[string]string{
	"BOOL": {
		"0":     "false",
		"1":     "true",
		"false": "false",
		"true":  "true",
	},
	"BYTEORDER": {
		"0": "native",
	},
	"CHARSET": {
		"0": "native",
		"1": "utf-8",
		"2": "ebcdic",
	},
	"DATAMAPPINGTYPE": {
		"0": "sample-file-manual",
		"3": "schema",
	},
	"DATASOURCETYPE": {
		"0": "file",
	},
	"FILEFORMAT": {
		"0":  "columnar-data-file",
		"1":  "delimited-data-file",
		"3":  "xml-data-file",
		"8":  "interactive",
		"10": "xml",
		"14": "json",
	},
	"FILETYPE": {
		"0": "customer-driver-file",
		"1": "initialization-file",
		"2": "reference-file",
		"3": "report-file",
		"4": "sort-index-file",
		"5": "post-sort-initialization-file",
		"8": "post-sort-report-file",
	},
	"IOTIME": {
		"0":  "once-at-startup-or-default",
		"5":  "completion-of-all-customers",
		"13": "when-trigger-called-from-rule-or-formula",
	},
	"LOOKUPTYPE": {
		"0": "single-variable",
	},
	"LDUSE": {
		"0": "content",
	},
	"RECORDTYPE": {
		"0": "cr-lf-or-lf",
		"1": "fixed-length",
		"5": "blocked-prefixed-with-4-byte-big-endian-inclusive",
	},
	"RULERUNTIME": {
		"0": "once-at-startup",
		"1": "before-every-operation",
	},
	"SECTIONUSE": {
		"0": "always",
		"1": "variable-count",
		"2": "variable-value",
		"3": "variable-count-not",
		"4": "variable-value-not",
		"5": "named",
		"6": "named-first",
		"7": "level",
		"8": "level-first",
		"9": "end-of-customer",
	},
	"USAGE": {
		"0": "input",
		"1": "output",
		"2": "update",
	},
}

func dataFileEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	return dataFileEnumLabels[column][code]
}

var dataFileIOTIMEOptions = []string{
	"after-initialization-files-read",
	"after-initial-customer-data",
	"after-each-data-section",
	"after-named-data-section",
	"start-of-queue-and-queue-break",
	"queue-break-and-end-of-queue",
	"when-each-page-is-selected",
	"at-end-of-customer-before-campaigns",
	"completion-of-all-customers",
	"as-determined-by-record-properties",
	"when-trigger-called-from-rule-or-formula",
	"based-on-standard-customer-section-breaks",
}

func dataFileEnumWarnings(row map[string]string, items []DataFileLayoutItem) []string {
	values := map[string]string{
		"FILETYPE":        row["FILETYPE"],
		"FILEFORMAT":      row["FILEFORMAT"],
		"DATAMAPPINGTYPE": row["DATAMAPPINGTYPE"],
		"LOOKUPTYPE":      row["LOOKUPTYPE"],
		"CHARSET":         row["CHARSET"],
		"BYTEORDER":       row["BYTEORDER"],
		"IOTIME":          row["IOTIME"],
		"LDUSE":           row["LDUSE"],
		"RECORDTYPE":      row["RECORDTYPE"],
		"RULERUNTIME":     row["RULERUNTIME"],
	}
	var warnings []string
	for column, code := range values {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if dataFileEnumLabels[column][code] == "" {
			if column == "IOTIME" {
				warnings = append(warnings, fmt.Sprintf("unmapped EX_DATAFILE %s code %q; known options include %s; the numeric label for this value is not established", column, code, strings.Join(dataFileIOTIMEOptions, ", ")))
				continue
			}
			warnings = append(warnings, fmt.Sprintf("unmapped EX_DATAFILE %s code %q; the label for this value is not established", column, code))
		}
	}
	for _, item := range items {
		if strings.TrimSpace(item.UsageCode) != "" && item.Usage == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped data-file layout USAGE code %q", item.UsageCode))
		}
		if strings.TrimSpace(item.FormatTypeCode) != "" && item.FormatType == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped data-file layout FORMATTYPE code %q", item.FormatTypeCode))
		}
	}
	sort.Strings(warnings)
	return uniqueStrings(warnings)
}
