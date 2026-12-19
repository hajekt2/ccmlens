package payload

// pvGate builds a field condition. ParagraphFormat fields are gated on the
// enclosing text version, which is signed; the paragraph's own version governs
// its framing and the placement of one stored member. The two are independent
// record versions.
func pvGate(field string, min, max int64) codecCondition {
	return codecCondition{field: field, min: min, max: max}
}
func pvExcept(field string, value int64) codecCondition {
	return codecCondition{field: field, min: value, max: value, exclude: true}
}
func pvWord(name string, when ...codecCondition) codecField {
	return codecField{name: name, kind: codecU32, conditions: when, inWords: true}
}
func pvScalar(name string, when ...codecCondition) codecField {
	return codecField{name: name, kind: codecU32, conditions: when}
}
func pvText(name string, when ...codecCondition) codecField {
	return codecField{name: name, kind: codecString, conditions: when}
}
func pvCountedText(name string, when ...codecCondition) codecField {
	return codecField{name: name, kind: codecCountedText, conditions: when}
}
func pvFailure(field codecField, stop string) codecField {
	field.failureStop = stop
	return field
}
func pvBlock(name string, ordinal, size int32, fields ...codecField) codecField {
	return codecField{name: name, kind: codecBlock, ordinal: ordinal, fixedSize: size, fields: fields}
}
func pvFrom(v int64) codecCondition { return pvGate("$textVersion", v, 1<<31-1) }

var paraColorCodec = codecClass{base: ColorBase, versions: ColorVersions, fields: []codecField{
	pvScalar("selector"), pvScalar("value"),
}}
var paraMetadataRecordCodec = codecClass{base: MetadataRecordBase, versions: MetadataRecordVersions, fields: []codecField{
	pvScalar("order"), pvScalar("options"), pvText("altText"),
	pvBlock("language", 102, SizeVariable, pvScalar("languageWord")),
	pvBlock("pdfTag", 103, SizeVariable,
		pvText("languageName", pvGate("languageWord", int64(MetadataRecordCustomLanguage), int64(MetadataRecordCustomLanguage))),
		pvScalar("pdfTagWord")),
	pvBlock("accessibility", 104, 8, pvScalar("languageOption"), pvScalar("languageVar")),
	pvBlock("tableHeaders", 105, SizeVariable,
		pvText("headerID"), pvScalar("headerCount"),
		codecField{name: "headerRefs", kind: codecList, count: "headerCount", minBytes: 1, fields: []codecField{pvText("reference")}}),
}}

// Index entries are child lists, not the foot-entry records.
// Unknown types consume neither the reference nor the string form.
var paraIndexBranch = []codecField{
	pvScalar("mode"),
	pvScalar("value", pvGate("mode", 1, 1)),
	pvCountedText("text", pvGate("mode", 0, 0)),
}
var paraIndexFields = func() []codecField {
	fields := append([]codecField{pvScalar("childCount")}, paraIndexBranch...)
	return append(fields, codecField{
		name: "indexChildren", kind: codecList, count: "childCount", minBytes: 4,
		maxCount: 65536, maxCountCategory: ResourcePolicy, maxCountGroup: "paragraph index children", fields: paraIndexBranch,
	})
}()

var paragraphFormatCodec = codecClass{base: ParagraphFormatBase, versions: ParagraphFormatVersions, fields: []codecField{
	pvWord("Unnamed1"),
	pvWord("textIndent"), pvWord("startIndent"), pvWord("endIndent"),
	pvWord("spaceBefore"), pvWord("spaceAfter"),
	pvWord("lineHeight"), pvWord("lineSpacing"), pvWord("defaultTab"),
	pvWord("tabCount"),
	{name: "tabs", kind: codecList, count: "tabCount", minBytes: 8, maxCount: 20, fields: []codecField{pvScalar("x"), pvScalar("y")}},
	pvWord("Unnamed2"), pvWord("align"), pvWord("listType"),
	pvWord("numberType"), pvWord("numberValue"), pvWord("numberCountMode"),
	pvWord("numberIndent"), pvWord("numberCounter"), pvWord("numberLevel"),
	pvWord("numberColor"), pvWord("bulletFontIndex"),
	pvCountedText("numberString", pvExcept("listType", 0)),
	pvWord("tocSelector", pvFrom(17)),
	pvFailure(pvScalar("tocLegacyMode", pvGate("$textVersion", -1<<31, 63), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvFailure(pvScalar("tocLegacyValue", pvGate("$textVersion", 63, 63), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvFailure(pvCountedText("tocLegacyText", pvGate("$textVersion", -1<<31, 63), pvGate("tocLegacyMode", 0, 0), pvGate("tocLegacyValue", -1<<31, 0), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvFailure(pvScalar("tocMode", pvFrom(64), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvFailure(pvCountedText("tocText", pvGate("tocMode", 0, 0), pvFrom(64), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvFailure(pvScalar("tocValue", pvGate("tocMode", 1, 1), pvFrom(64), pvExcept("tocSelector", 0)), "paragraph TOC entry"),
	pvWord("indexCount", pvFrom(18)),
	pvFailure(codecField{name: "indexEntries", kind: codecList, count: "indexCount", minBytes: 8, conditions: []codecCondition{pvFrom(18)}, fields: paraIndexFields}, "paragraph index entries"),
	pvWord("Unnamed3", pvFrom(20)), pvWord("Unnamed4", pvFrom(20)),
	{name: "color", kind: codecChild, class: &paraColorCodec, conditions: []codecCondition{pvFrom(20)}},
	pvWord("Unnamed5", pvFrom(20)),
	pvScalar("runCount", pvFrom(22)),
	pvFailure(codecField{name: "runs", kind: codecList, count: "runCount", minBytes: 16, conditions: []codecCondition{pvFrom(22)}, fields: []codecField{
		pvFailure(pvScalar("kind"), "paragraph runs"),
		pvFailure(pvCountedText("text", pvGate("kind", 0, 0)), "paragraph runs"),
		pvFailure(pvScalar("Word1", pvExcept("kind", 0)), "paragraph runs"),
		pvFailure(pvScalar("Field1"), "paragraph runs"), pvFailure(pvScalar("Field2", pvExcept("Field1", 0)), "paragraph runs"),
		pvFailure(pvScalar("Field3"), "paragraph runs"), pvFailure(pvCountedText("Text2", pvExcept("Field3", 0)), "paragraph runs"),
		pvFailure(pvScalar("Field4"), "paragraph runs"),
		pvFailure(pvScalar("Field5", pvFrom(23)), "paragraph runs"),
		pvFailure(pvScalar("Field6", pvFrom(23)), "paragraph runs"),
		pvFailure(pvScalar("Field7", pvFrom(24)), "paragraph runs"),
	}}, "paragraph runs"),
	pvWord("keepWithNext", pvFrom(28)),
	pvWord("refFlag", pvFrom(30)), pvWord("refVariable", pvFrom(30), pvExcept("refFlag", 0)),
	pvWord("refWord", pvFrom(83), pvExcept("refFlag", 0)),
	// A word whose value is not reported precedes the next field; any bits are
	// accepted.
	pvWord("paraDiscarded1", pvFrom(36)), pvWord("Word1", pvFrom(36)),
	pvWord("Word2", pvGate("$version", 102, 102)),
	pvWord("Word3", pvFrom(39)), pvWord("styleOI", pvFrom(42)), pvWord("Word4", pvFrom(42)),
	pvWord("Word5", pvGate("$textVersion", 56, 57)), pvWord("Word5", pvFrom(59)),
	pvWord("Word6", pvGate("$textVersion", 56, 57), pvExcept("Word5", 0)), pvWord("Word6", pvFrom(59), pvExcept("Word5", 0)),
	pvWord("Word7", pvGate("$textVersion", 56, 57), pvExcept("Word5", 0)), pvWord("Word7", pvFrom(59), pvExcept("Word5", 0)),
	{name: "legacy58Discard", kind: codecU32, setVersion: 59, conditions: []codecCondition{pvGate("$textVersion", 58, 58), pvGate("$listFlag", -1<<31, -76)}, inWords: true},
	pvWord("Word8", pvGate("$effective", 68, 1<<31-1)),
	pvWord("spaceBetween", pvGate("$effective", 71, 1<<31-1)), pvWord("keepTogether", pvGate("$effective", 72, 1<<31-1)),
	pvWord("paraDiscarded2", pvGate("$effective", 73, 85)),
	pvWord("ruleIndex", pvGate("$effective", 86, 1<<31-1)), pvWord("Word9", pvGate("$effective", 86, 1<<31-1)),
	tdWhen(codecField{name: "block102", kind: codecBlock, ordinal: 102, fixedSize: SizeVariable, minBodyBytes: 4, fields: []codecField{pvScalar("Block102Word")}}, pvGate("$version", 103, 1<<31-1)),
	pvBlock("pdfBookmark", 103, SizeVariable,
		pvScalar("present"), pvScalar("mode", pvExcept("present", 0)),
		pvScalar("value", pvExcept("present", 0), pvGate("mode", 1, 1)),
		pvCountedText("text", pvExcept("present", 0), pvGate("mode", 0, 0))),
	pvBlock("flowMethod", 104, SizeVariable, pvScalar("flowMethodWord")),
	pvBlock("metadata", 105, SizeVariable, codecField{name: "meta", kind: codecChild, class: &paraMetadataRecordCodec}),
	pvBlock("block106", 106, SizeVariable, pvScalar("Block106Word")),
	pvBlock("block107", 107, 4, pvScalar("Block107Word")), pvBlock("block108", 108, 4, pvScalar("Block108Word")),
}}
