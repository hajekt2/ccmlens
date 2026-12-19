package exstream

func documentEnumLabel(column, code string) string {
	return hierarchyLabels["document"].enumLabel(column, code)
}

func sectionEnumLabel(column, code string) string {
	return hierarchyLabels["section"].enumLabel(column, code)
}

func paragraphEnumLabel(column, code string) string {
	return hierarchyLabels["paragraph"].enumLabel(column, code)
}

func libraryComponentEnumLabel(column, code string) string {
	return hierarchyLabels["library_component"].enumLabel(column, code)
}

func ruleEnumLabel(column, code string) string {
	return hierarchyLabels["rule"].enumLabel(column, code)
}
