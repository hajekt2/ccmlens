package payload

// tdFrom begins the text-body record declaration, with stored presence gates
// and stored field order. Fields without an established meaning are numeric
// fields, never byte ranges. The declaration includes the plain fields after
// block 94.
func tdFrom(v int32) codecCondition  { return pvGate("$version", int64(v), 1<<31-1) }
func tdUntil(v int32) codecCondition { return pvGate("$version", -1<<31, int64(v)) }
func tdHalf(name string, gates ...codecCondition) codecField {
	return codecField{name: name, kind: codecU16, conditions: gates}
}
func tdByte(name string, gates ...codecCondition) codecField {
	return codecField{name: name, kind: codecU8, conditions: gates}
}
func tdBits(name string) codecField { return codecField{name: name, kind: codecU64Bits} }
func tdChild(name string, class *codecClass, gates ...codecCondition) codecField {
	return codecField{name: name, kind: codecChild, class: class, conditions: gates}
}
func tdGroup(name string, fields ...codecField) codecField {
	return codecField{name: name, kind: codecGroup, fields: fields}
}
func tdList(name, count string, min int, fields ...codecField) codecField {
	return codecField{name: name, kind: codecList, count: count, minBytes: min, fields: fields}
}
func tdSequence(name string, fields ...codecField) codecField {
	return codecField{name: name, kind: codecSequence, fields: fields, minBytes: 1}
}
func tdWhen(field codecField, gates ...codecCondition) codecField {
	field.conditions = append(field.conditions, gates...)
	return field
}
func tdDomain(field codecField, values ...int32) codecField {
	field.allowed = values
	return field
}
func tdRange(field codecField, min, max int32) codecField {
	field.wordRange = &[2]int32{min, max}
	return field
}
func tdColor(name string, from int32) []codecField {
	return []codecField{tdChild(name, &paraColorCodec, tdFrom(from)), pvScalar(name, tdUntil(from-1))}
}

var textRunFields = []codecField{
	pvScalar("Start"), pvScalar("Word1", tdFrom(55)), tdHalf("Word2"), pvScalar("Length"),
	pvScalar("Word3", tdFrom(82)), pvScalar("Word4", tdFrom(81)),
	tdHalf("Half1", tdFrom(47)), tdHalf("Half2", tdFrom(47)),
	pvScalar("Word5", tdFrom(82)), tdByte("Flags", tdFrom(58)),
	tdGroup("Bytes", tdByte("0"), tdByte("1"), tdByte("2"), tdByte("3"), tdByte("4")),
	tdByte("rawExtra56", pvGate("$version", 56, 56)),
	pvScalar("Word6", tdFrom(81)), pvScalar("Word7", tdFrom(81)),
}
var textStyleFields = []codecField{
	pvScalar("A"), pvScalar("B", tdFrom(29)), pvScalar("C", tdFrom(29)),
	tdChild("Color", &paraColorCodec, tdFrom(61)),
	tdWhen(tdGroup("Halves", tdHalf("0"), tdHalf("1"), tdHalf("2"), tdHalf("3")), tdFrom(74)),
	tdWhen(tdGroup("Extra", tdHalf("0"), tdHalf("1")), tdFrom(79)),
}
var textNoteFields = []codecField{
	tdHalf("Half1"), tdHalf("Half2"), tdHalf("Half3"), pvCountedText("Author"),
	pvScalar("Word1", tdFrom(69), pvGate("$width", int64(WideChars), int64(WideChars))),
	pvScalar("Word2", tdFrom(76), pvGate("$width", int64(WideChars), int64(WideChars))),
	tdHalf("Half4"), tdHalf("Half5"), tdHalf("Half6"), tdHalf("Half7"), tdHalf("Half8"),
	tdHalf("Pair1", tdUntil(88)), tdHalf("Pair2", tdUntil(88)),
	pvScalar("Pair1", tdFrom(89)), pvScalar("Pair2", tdFrom(89)),
	tdHalf("Half9", tdFrom(66)), pvScalar("Word3", tdFrom(94)), pvCountedText("Comment"),
	pvScalar("Word4", tdFrom(19)), pvScalar("Word5", tdFrom(19)), tdChild("Color", &paraColorCodec, tdFrom(19)), pvScalar("Word6", tdFrom(19)),
	tdHalf("HalfField10", tdFrom(25)), pvScalar("Word7", tdFrom(45)), tdHalf("HalfField11", tdFrom(84)),
	pvScalar("PropsFlag", tdFrom(84)), tdChild("Props", &textEditableCodec, tdFrom(84), pvExcept("PropsFlag", 0)),
	pvScalar("Word8", tdFrom(91)), pvScalar("Word9", pvGate("$version", 101, 101)),
	pvScalar("Field10", tdFrom(101)), pvScalar("Field11", tdFrom(101)), pvScalar("Field12", tdFrom(101)),
	pvScalar("Field13", tdFrom(103)), pvScalar("Field14", tdFrom(103)),
}
var textSlotColorCodec = codecClass{base: MetadataRecordBase, versions: MetadataRecordVersions, fields: []codecField{pvScalar("0"), pvScalar("1")}}
var textSlotFields = []codecField{
	tdGroup("Words", pvScalar("0"), pvScalar("1"), pvScalar("2"), pvScalar("3"), pvScalar("4"), pvScalar("5"), pvScalar("6"), pvScalar("7"), pvScalar("8"), pvScalar("9"), pvScalar("10"), pvScalar("11")),
	tdChild("Fields", &textSlotColorCodec),
	tdGroup("Trailing", pvScalar("0", tdFrom(98)), pvScalar("1", tdFrom(98)), pvScalar("2", tdFrom(99)), pvScalar("3", tdFrom(112)), pvScalar("4", tdFrom(113)), pvScalar("5", tdFrom(113)), pvScalar("6", tdFrom(113)), pvScalar("7", tdFrom(113))),
}
var textAccessibilityFields = []codecField{
	pvText("Text"), pvScalar("Word1", tdFrom(2)), pvScalar("Word2", tdFrom(3)), pvScalar("Word3", tdFrom(9)),
	tdWhen(tdList("PerCharacter", "bodyCharCountRaw", 1, tdByte("value")), tdFrom(10)),
	pvScalar("Word4", tdFrom(11)), pvScalar("Word5", tdFrom(12)), pvScalar("Word6", tdFrom(13)),
	pvScalar("LinkCount", tdFrom(16)), tdWhen(tdList("Links", "LinkCount", textLinkMinBytes,
		pvScalar("Kind", tdFrom(60)), pvScalar("legacyRaw", tdUntil(59)), pvCountedText("Target"),
		pvScalar("VariableOI", tdFrom(60)), pvScalar("NewWindowWord", tdFrom(60)), tdChild("Meta", &paraMetadataRecordCodec, tdFrom(106))), tdFrom(16)),
	pvScalar("Word7"), pvScalar("RefCount"), tdList("Referenced", "RefCount", 4, pvScalar("value")),
	pvScalar("NoteCount"), tdList("Notes", "NoteCount", textNoteMinBytes, textNoteFields...),
	pvScalar("Word8"), tdChild("Scheme", &textColorSchemeCodec, pvExcept("Word8", 0)),
	tdGroup("Middle", pvScalar("0"), pvScalar("1"), pvScalar("2")), pvScalar("Word9"), pvScalar("Field10"),
	pvScalar("MarkedCount"), tdList("Marked", "MarkedCount", 4, pvScalar("value")),
	pvScalar("Field11"), pvScalar("SlotCount"), tdList("Slots", "SlotCount", textSlotBytes, textSlotFields...),
	pvScalar("Field12"), pvScalar("EditableCount"), tdList("Editable", "EditableCount", liveControlPropertiesMinBytes, tdChild("value", &textEditableCodec)),
}
var textRuleCodec = codecClass{base: TextRuleBase, versions: TextRuleVersions, fields: []codecField{
	pvWord("SimpleCondition"), pvText("Name"), pvScalar("OI"), pvScalar("WatchLevel"), pvScalar("TraceLevel"),
	pvScalar("SubstitutionTime", tdFrom(101)), pvWord("CompareFlag", tdFrom(102)),
	pvScalar("ConditionVarOI", tdFrom(102), pvExcept("CompareFlag", 0)), pvText("CompareValue", tdFrom(102), pvExcept("CompareFlag", 0)),
	pvText("Script", tdFrom(103), pvExcept("SimpleCondition", 0)),
}}
var textRevisionEntryCodec = codecClass{base: RevisionReferenceEntryBase, versions: RevisionReferenceEntryVersions, fields: []codecField{
	pvScalar("Word1"), pvCountedText("Author"), tdBits("Timestamp"),
	pvBlock("block102", 102, 4, pvScalar("Block102Word")),
	pvBlock("block103", 103, SizeVariable, tdSequence("Block103Words", pvScalar("value"))),
	pvBlock("block104", 104, SizeVariable, tdSequence("Block104Texts", pvText("value"))),
	pvBlock("block105", 105, 4, pvScalar("Block105Word")),
}}
var textRevisionListCodec = codecClass{base: 100, versions: RevisionListVersions, fields: []codecField{
	pvScalar("EntryCount"), tdList("Entries", "EntryCount", 4, pvScalar("VariableOI"), tdChild("entry", &textRevisionEntryCodec)),
}}
var textRevisionFields = []codecField{
	tdDomain(pvScalar("RevisionMarker"), -94, 0x66),
	// Mode 2 stores no revision-reference list.
	tdDomain(pvScalar("RevisionMode", pvGate("RevisionMarker", -94, -94)), 0, 2),
	tdChild("RevisionList", &textRevisionListCodec, pvGate("RevisionMarker", -94, -94), pvGate("RevisionMode", 0, 0)),
	tdRange(pvScalar("ReferenceCount", pvGate("RevisionMarker", 0x66, 0x66)), 1, 1<<31-1),
	tdWhen(tdList("RevisionReferenceValues", "ReferenceCount", 4, tdRange(pvScalar("value"), -1<<31, 9_999_999)), pvGate("RevisionMarker", 0x66, 0x66)),
	tdDomain(pvScalar("referenceEnd", pvGate("RevisionMarker", 0x66, 0x66)), int32(Terminator)),
}
var textRevisionMarkFields = []codecField{
	pvScalar("A"), pvScalar("B"), pvScalar("Index", pvGate("$version", 105, 106)),
	pvScalar("Left", pvExcept("$version", 105), pvExcept("$version", 106)),
	pvScalar("Top", pvExcept("$version", 105), pvExcept("$version", 106)),
	pvScalar("Right", pvExcept("$version", 105), pvExcept("$version", 106)),
	pvScalar("Down", pvExcept("$version", 105), pvExcept("$version", 106)),
}
var textRecordCodec = codecClass{base: TextRecordBase, versions: TextRecordVersions, fields: textRecordStops([]codecField{
	pvWord("bodyCharCountRaw"), pvWord("BlockCount"), pvWord("Columns"), pvWord("discarded1"), pvWord("Unknown1"),
	tdChild("FillColor", &paraColorCodec, tdFrom(33)), pvScalar("FillColor", tdUntil(32)),
	pvWord("Unknown2", tdFrom(7)), pvWord("ColumnWidth"),
	tdChild("LineColor", &paraColorCodec, tdFrom(33)), pvScalar("LineColor", tdUntil(32)),
	pvWord("ColumnPenWidth"), pvWord("ColumnPenStyle"), pvWord("GutterSize"), pvWord("BalanceColumns"), pvWord("WidowOrphan"), pvWord("HideEmpty"),
	pvWord("LayoutScale"), pvWord("DesignResolution"), pvWord("DeviceResolution"), pvScalar("Width"), pvScalar("Height"),
	pvWord("OverrideMargins", tdFrom(53)), pvWord("Unknown3", tdFrom(70)), pvWord("XYFontScaling", tdFrom(74)), pvWord("FixedHeight", tdFrom(74)),
	pvScalar("MarginTop"), pvScalar("MarginRight"), pvScalar("MarginBottom"), pvScalar("MarginLeft"),
	pvWord("Unknown4"), pvWord("Unknown5"), pvWord("Unknown6"), pvWord("Unknown7"), pvWord("Unknown8"), pvWord("Unknown9"), pvWord("Unknown10", tdFrom(49)),
	pvWord("Kerning"), pvWord("KerningPointWord"), pvWord("Unknown11", tdFrom(27)), tdBits("RotationSin"), tdBits("RotationCos"),
	pvScalar("ParagraphFormatCount"), tdList("ParagraphFormats", "ParagraphFormatCount", paragraphFormatMinBytes, tdChild("value", &paragraphFormatCodec)),
	pvScalar("ColorCount"), tdList("Colors", "ColorCount", 4, tdColor("value", 33)...),
	pvCountedText("Body"), pvScalar("IndexCount"), tdWhen(tdList("Index", "IndexCount", 4, pvScalar("value")), tdFrom(81)),
	pvScalar("RunCount"), tdList("Runs", "RunCount", textRunMinBytes, textRunFields...),
	pvScalar("PositionCount"), tdList("Positions", "PositionCount", textPositionMinSize, pvScalar("A"), pvScalar("B"), pvScalar("C"), pvScalar("D", tdFrom(18))),
	pvScalar("StyleCount"), tdList("Styles", "StyleCount", textStyleMinSize, textStyleFields...),
	tdGroup("Accessibility", textAccessibilityFields...),
	pvBlock("reserved86", 86, 0), pvBlock("unicode", 87, 8, pvScalar("UnicodeScript"), pvScalar("UnicodeDigits")),
	pvBlock("rules", 88, SizeVariable, tdSequence("Rules", tdChild("value", &textRuleCodec))),
	pvBlock("reserved89", 89, 0), pvBlock("variables", 90, SizeVariable, tdSequence("VariableDataIndices", pvScalar("value"))),
	pvBlock("reserved91", 91, 0), pvBlock("cpi", 92, 8, pvScalar("CPIEnabledRaw"), pvScalar("CharacterSpacing")),
	pvBlock("includes", 93, SizeVariable, tdSequence("RuleIncludes", pvScalar("value"))), {name: "revision", kind: codecBlock, ordinal: 94, fixedSize: SizeVariable, optionalBody: true, keepBody: true, fields: textRevisionFields},
	{name: "tail", kind: codecGroup, tail: true, fields: []codecField{
		pvWord("Unknown12", tdFrom(96)), pvWord("Unknown13", tdFrom(97)), pvWord("Unknown14", tdFrom(100)), pvWord("Unknown15", tdFrom(104)),
		pvWord("MarksFlag", tdFrom(105)), pvScalar("MarkCount", tdFrom(105), pvExcept("MarksFlag", 0)),
		tdWhen(tdList("RevisionMarks", "MarkCount", textRevisionMarkMinBytes, textRevisionMarkFields...), tdFrom(105), pvExcept("MarksFlag", 0)),
		pvScalar("FlowCount", tdFrom(109)), tdWhen(tdList("Flows", "FlowCount", textFlowMinBytes, pvScalar("A"), pvScalar("B"), pvScalar("RecordCount"), tdList("Records", "RecordCount", textFlowRecordBytes, pvScalar("0"), pvScalar("1"), pvScalar("2"), pvScalar("3"), pvScalar("4"), pvScalar("5"))), tdFrom(109)),
		tdWhen(tdList("markOffsets", "MarkCount", 16, pvScalar("left"), pvScalar("down"), pvScalar("top"), pvScalar("right")), pvGate("$version", 110, 110), pvExcept("MarksFlag", 0)),
	}},
})}

// Stop labels keep the decoder's diagnostic categories.
func textRecordStops(fields []codecField) []codecField {
	header := true
	for i := range fields {
		f := &fields[i]
		if f.name == "Body" {
			header = false
		}
		switch f.name {
		case "ParagraphFormatCount", "ParagraphFormats", "ColorCount", "Colors":
			f.failureStop = "paragraph values"
		case "Body", "IndexCount", "Index", "RunCount", "Runs":
			f.failureStop = "text runs"
		case "PositionCount", "Positions", "StyleCount", "Styles":
			f.failureStop = "text positions or styles"
		case "Accessibility":
			f.failureStop = boundaryTextTrailingRecord
		case "tail":
			f.failureStop = "the fields after the last block"
			for j := range f.fields {
				switch f.fields[j].name {
				case "RevisionMarks":
					f.fields[j].failureStop = "revision marks"
				case "Flows":
					f.fields[j].failureStop = "text flows"
				case "markOffsets":
					f.fields[j].failureStop = "revision mark offsets"
				}
			}
		}
		if f.kind == codecBlock {
			f.failureStop = "the block list"
		}
		if header && f.failureStop == "" {
			f.failureStop = "paragraph values"
		}
	}
	return fields
}
