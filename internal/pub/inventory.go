package pub

import "sort"

// objectTypeNames keeps the semantic type name used in JSON output and by the
// payload extractors. It is deliberately separate from reportLabels: the report
// label is presentation, while these values are part of the public JSON contract.
var objectTypeNames = map[uint32]string{
	325: "Container Design", 328: "Cascading Style",
}

func objectTypeName(typeCode uint32) string {
	if name, ok := objectTypeNames[typeCode]; ok {
		return name
	}
	if name, ok := unreportedObjectTypes[typeCode]; ok {
		return name
	}
	return reportLabels[typeCode]
}

// buildInventory turns catalog rows into report objects, in the order the
// package report emits them: one pass per section, each pass walking
// the index in stored order.
// Rows whose type has no report section are internal plumbing and are omitted,
// which is what the stored report does. The exceptions are the identified
// object classes in unreportedObjectTypes, which are appended to the inventory
// after the report sections and carry no report label. A row that resolves to a
// real name but belongs to neither group is still surfaced as an unsupported
// type so that a genuinely unmapped object class cannot pass unnoticed.
func buildInventory(data []byte, catalog *packageCatalog) ([]PackageObject, []UnknownCatalogType) {
	objects := make([]PackageObject, 0, len(catalog.rows))
	wideStrings := catalog.wideStrings
	for _, typeCode := range reportSections {
		label, ok := reportLabels[typeCode]
		if !ok {
			continue
		}
		for _, row := range catalog.rows {
			if row.typeCode != typeCode {
				continue
			}
			// The DBCS catalog carries a second, zero-version copy of the
			// built-in encoding names under type 221. The report lists the
			// versioned type 223 rows in both package modes.
			if wideStrings && typeCode == 221 {
				continue
			}
			objects = append(objects, makeCatalogObject(data, row, label, wideStrings))
			if typeCode == namedColorsTypeCode {
				// The palette is the payload behind this row: the entries a run's
				// selector-50 ordinal names. A record that does not hold the expected
				// layout leaves the field nil, which keeps the named-colour
				// declaration on the design state instead of guessing at names.
				last := len(objects) - 1
				objects[last].NamedColors = namedColorPalette(data, int(row.pointer), catalog.recordBounds(row))
				break
			}
		}
	}
	// Image objects come after the type-matched sections and follow their own
	// sequence, so they are appended here rather than listed as a section.
	objects = append(objects, imageObjects(data, catalog)...)
	for _, row := range catalog.rows {
		if _, ok := unreportedObjectTypes[row.typeCode]; !ok {
			continue
		}
		objects = append(objects, makeCatalogObject(data, row, "", wideStrings))
	}
	return objects, unsupportedCatalogTypes(data, catalog)
}

func makeCatalogObject(data []byte, row catalogRow, label string, wideStrings bool) PackageObject {
	typeCode, localID, pointer := row.typeCode, row.localID, row.pointer

	var name string
	switch typeCode {
	case namedColorsTypeCode:
		name = namedColorsName
	case fontTypeCode:
		name = fontDisplayName(row)
	default:
		resolved, ok := objectNameAt(data, row)
		if !ok {
			resolved = "Unknown"
		}
		name = resolved
	}
	if typeCode == outputTypeCode && localID == 0 {
		name = viewerOutputName
	}

	object := PackageObject{
		ObjectType:    objectTypeName(typeCode),
		Name:          name,
		ReportLabel:   label,
		ReportName:    name,
		LastEditISO:   catalogLastEdit(row),
		Owner:         row.owner,
		Font:          fontProperties(row),
		CatalogOffset: row.offset,
		TypeCode:      &typeCode,
		LocalID:       &localID,
		Pointer:       &pointer,
	}
	unversioned := unversionedTypes[typeCode]
	if wideStrings && typeCode == 223 {
		unversioned = true
	}
	if typeCode != namedColorsTypeCode && !unversioned {
		object.Version = catalogVersionPtr(row.versionX100)
	}
	if typeCode == namedColorsTypeCode {
		object.LastEditISO = ""
	}
	return object
}

// catalogLastEdit renders the stored edit timestamp. Rows with a zero timestamp,
// which Font rows always have, report a time of 00:00:00 and no date.
func catalogLastEdit(row catalogRow) string {
	if row.lastEditOLE == 0 {
		return ""
	}
	return oleToISO(row.lastEditOLE)
}

// unsupportedCatalogTypes counts the objects a report leaves out. A row of an
// identified but unreproduced class counts whether or not its name resolves,
// because the class alone proves the omission; any other unlisted row counts
// only once it resolves to a real name, since an unnamed record is a container
// payload rather than an object.
func unsupportedCatalogTypes(data []byte, catalog *packageCatalog) []UnknownCatalogType {
	byType := map[uint32]*UnknownCatalogType{}
	count := func(typeCode uint32, name string) {
		unknown := byType[typeCode]
		if unknown == nil {
			unknown = &UnknownCatalogType{TypeCode: typeCode}
			byType[typeCode] = unknown
		}
		unknown.Count++
		if name != "" && len(unknown.Examples) < 3 {
			unknown.Examples = append(unknown.Examples, name)
		}
	}
	if unreadable := unreadableImageRows(data, catalog); unreadable > 0 {
		byType[imageTypeCode] = &UnknownCatalogType{TypeCode: imageTypeCode, Count: unreadable}
	}
	for _, row := range catalog.rows {
		if _, unreproduced := unreproducedReportTypes[row.typeCode]; unreproduced {
			count(row.typeCode, "")
			continue
		}
		if _, listed := reportLabels[row.typeCode]; listed {
			continue
		}
		if _, inventoried := unreportedObjectTypes[row.typeCode]; inventoried {
			continue
		}
		name, ok := objectNameAt(data, row)
		if !ok || name == "" {
			continue
		}
		count(row.typeCode, name)
	}
	out := make([]UnknownCatalogType, 0, len(byType))
	for _, unknown := range byType {
		out = append(out, *unknown)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TypeCode < out[j].TypeCode })
	return out
}

// ObjectTypeNames lists every object_type an inventory can carry, sorted, so a
// --type value can be checked before a package is read: a misspelt type would
// otherwise select nothing and report an empty package as a success.
func ObjectTypeNames() []string {
	codes := append([]uint32{imageTypeCode}, reportSections...)
	for typeCode := range unreportedObjectTypes {
		codes = append(codes, typeCode)
	}
	seen := make(map[string]bool, len(codes))
	names := make([]string, 0, len(codes))
	for _, typeCode := range codes {
		if name := objectTypeName(typeCode); name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}
