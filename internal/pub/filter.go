package pub

// FilterByObjectTypes returns a shallow copy of report containing only objects
// whose public object_type exactly matches one of objectTypes. The filtered
// summary describes the returned inventory; overview, warnings, and parser
// evidence remain unchanged.
func FilterByObjectTypes(report *PackageReport, objectTypes []string) *PackageReport {
	if len(objectTypes) == 0 {
		return report
	}

	selected := make(map[string]struct{}, len(objectTypes))
	for _, objectType := range objectTypes {
		selected[objectType] = struct{}{}
	}

	objects := make([]PackageObject, 0, len(report.Objects))
	counts := make(map[string]int, len(objectTypes))
	for _, object := range report.Objects {
		if _, ok := selected[object.ObjectType]; !ok {
			continue
		}
		objects = append(objects, object)
		counts[object.ObjectType]++
	}

	filtered := *report
	filtered.Objects = objects
	filtered.ObjectTypes = narrowScope(report.ObjectTypes, objectTypes)
	filtered.Summary = make(map[string]any, len(report.Summary))
	for key, value := range report.Summary {
		filtered.Summary[key] = value
	}
	filtered.Summary["object_count"] = len(objects)
	filtered.Summary["counts_by_type"] = orderedCounts(counts)
	updateVariableDefaultSummary(filtered.Summary, objects)
	return &filtered
}
