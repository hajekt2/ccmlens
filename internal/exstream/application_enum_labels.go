package exstream

import (
	"fmt"
	"sort"
	"strings"
)

var applicationEnumLabels = map[string]map[string]string{
	"ALLOWMUSTGO": {
		"0": "false",
		"1": "true",
	},
	"BANNERCOUNTING": {
		"0": "false",
		"1": "true",
	},
	"BSIGHISTORY": {
		"0": "false",
		"1": "true",
	},
	"BSIGONMENU": {
		"0": "false",
		"1": "true",
	},
	"BREAKTYPE": {
		"2": "none",
	},
	"DOCSOURCE": {
		"0": "design-database",
	},
	"DOCFOOTNOTES": {
		"0": "false",
		"1": "true",
	},
	"LDPACKAGING": {
		"0": "none",
		"2": "2",
	},
	"PAGECOUNTMETHOD": {
		"0": "normal-fronts-and-backs",
	},
	"DUPFOOTNOTES": {
		"0": "false",
		"1": "true",
	},
	"EINSERTVARS": {
		"0": "false",
		"1": "true",
	},
	"END_TAGS_REVERT": {
		"0": "false",
		"1": "true",
	},
	"PACKAGE_ALL_CHARS": {
		"0": "false",
		"1": "true",
	},
	"QUICKFIX_STATUS": {
		"0": "false",
		"1": "true",
	},
	"TARGETFLOW": {
		"0": "false",
		"1": "true",
	},
	"USEFIRSTQUEUE": {
		"0": "false",
		"1": "true",
	},
	"WEIGHTUNITS": {
		"0": "ounces",
	},
}

func applicationEnumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if label := applicationEnumLabels[column][code]; label != "" {
		return label
	}
	normalized := normalizedBoolCode(code)
	if normalized != code {
		if label := applicationEnumLabels[column][normalized]; label != "" {
			return label
		}
	}
	return ""
}

func applicationEnumWarnings(app ApplicationProperties) []string {
	values := map[string]string{
		"DOCSOURCE":         app.DocumentSource,
		"BREAKTYPE":         app.BreakType,
		"WEIGHTUNITS":       app.WeightUnits,
		"PAGECOUNTMETHOD":   app.PageCountMethod,
		"ALLOWMUSTGO":       app.AllowMustGo,
		"DOCFOOTNOTES":      app.DocumentFootnotes,
		"TARGETFLOW":        app.TargetFlow,
		"DUPFOOTNOTES":      app.DuplicateFootnotes,
		"USEFIRSTQUEUE":     app.UseFirstQueue,
		"QUICKFIX_STATUS":   app.QuickfixStatus,
		"BANNERCOUNTING":    app.BannerCounting,
		"LDPACKAGING":       app.LDPackaging,
		"EINSERTVARS":       app.EInsertVars,
		"BSIGONMENU":        app.BSignOnMenu,
		"BSIGHISTORY":       app.BSignHistory,
		"PACKAGE_ALL_CHARS": app.PackageAllChars,
		"END_TAGS_REVERT":   app.EndTagsRevert,
	}
	var warnings []string
	for column, code := range values {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if applicationEnumLabel(column, code) == "" {
			warnings = append(warnings, fmt.Sprintf("unmapped APPLICATION %s code %q; the label for this value is not established", column, code))
		}
	}
	sort.Strings(warnings)
	return warnings
}
