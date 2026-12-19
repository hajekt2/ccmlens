package pub

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// reportLastEdit renders the Last Edit columns the way the format's report does.
// A zero stored timestamp prints a time of 00:00:00 and no date, which is what
// every Font row has. Named Colors carries no timestamp at all.
func reportLastEdit(object PackageObject) string {
	// Named Colors and Image both print n/a in place of a date and a time. Image
	// rows carry a stored timestamp all the same, which the report does not use.
	if object.TypeCode != nil && (*object.TypeCode == namedColorsTypeCode || *object.TypeCode == imageTypeCode) {
		return "n/a n/a"
	}
	if object.LastEditISO == "" {
		return "00:00:00"
	}
	when, err := time.ParseInLocation("2006-01-02 15:04:05", object.LastEditISO, time.UTC)
	if err != nil {
		return "00:00:00"
	}
	return when.Format("1/2/2006 15:04:05")
}

// reportVersion renders the Version column with the same rule as the package
// version formatter: whole versions print as integers, others keep
// two decimals.
func reportVersion(object PackageObject) string {
	if object.Version == nil {
		return "n/a"
	}
	whole, fraction := math.Modf(*object.Version)
	hundredths := int(math.Round(fraction * 100))
	if hundredths == 0 {
		return fmt.Sprintf("%.0f", whole)
	}
	return fmt.Sprintf("%.0f.%02d", whole, hundredths)
}

// ReportRows renders the object rows the report lists. An object with no report
// label belongs to a class the report has no section for, so it stays in the
// inventory and out of the report.
func ReportRows(objects []PackageObject) []ReportRow {
	rows := make([]ReportRow, 0, len(objects))
	for _, object := range objects {
		if object.ReportLabel == "" {
			continue
		}
		rows = append(rows, ReportRow{truncateLabel(object.ReportLabel), object.ReportName,
			reportVersion(object), reportLastEdit(object), object.Owner, object.CatalogOffset})
	}
	return rows
}

func FormatTextReport(report *PackageReport) string {
	var out strings.Builder
	out.WriteString(" *******************************************************************************\n")
	out.WriteString(" *         Package File Overview                                               *\n")
	out.WriteString(" *******************************************************************************\n")
	fields := []struct{ label, key string }{
		{"Creation Date", "creation_date"}, {"Created By", "created_by"}, {"Design Manager Version", "design_manager_version"},
		{"Application", "application"}, {"Application revised", "application_revised"}, {"Application version", "application_version"},
		{"Package Object Version", "package_object_version"}, {"Package As-of Date", "package_as_of_date"},
	}
	for _, field := range fields {
		fmt.Fprintf(&out, " *   %-22s: %s\n", field.label, overviewValue(report.Overview[field.key]))
	}
	out.WriteString(" *******************************************************************************\n")
	fmt.Fprintf(&out, " %-12s  %-58s   %-10s  Last Edit\n", "Object", "Name", "Version")
	fmt.Fprintf(&out, " %-12s  %-58s   %-10s  %-18s\n", strings.Repeat("_", 12), strings.Repeat("_", 58), strings.Repeat("_", 10), strings.Repeat("_", 18))
	for _, row := range ReportRows(report.Objects) {
		fmt.Fprintf(&out, " %12s  %-58s   %-10s  %s\n", row.Category, row.Name, row.Version, row.LastEdit)
	}
	return out.String()
}

func overviewValue(value any) string {
	if value == nil {
		return "Unknown"
	}
	text := fmt.Sprint(value)
	if text == "" {
		return "Unknown"
	}
	return text
}
