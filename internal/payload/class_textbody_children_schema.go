package payload

// Child readers used by the text body. The reserved blocks 117 and 124 of
// LiveControlProperties are empty in stored records. A nonempty unknown child
// record is rejected.
var textChoiceListCodec = codecClass{base: ChoiceListBase, versions: ChoiceListVersions, fields: []codecField{
	pvScalar("Count"), tdList("Items", "Count", 8, pvCountedText("Display"), pvCountedText("Value")),
}}
var textFormFieldCodec = codecClass{base: formFieldRecordBase, versions: FormFieldRecordVersions, fields: []codecField{
	pvScalar("CombKind"), tdChild("LineColor", &paraColorCodec), tdChild("FillColor", &paraColorCodec),
	pvScalar("LineWidth"), pvScalar("FillEnabled"), pvScalar("AutoSized"), pvScalar("FormSpace"), pvScalar("FormHeight"), pvScalar("FormWidth"),
	pvBlock("insert", 102, 4, pvScalar("FormInsertAllowed")),
}}
var textMetadataEntryCodec = codecClass{base: scopedBase, versions: MetadataEntryVersions, fields: []codecField{
	pvScalar("OwnerTableNumber"), pvScalar("MetadataOI"), pvBlock("value", 102, SizeVariable, pvText("ValueText"), pvScalar("ValueVarOI")),
}}
var textScopedCodec = codecClass{base: scopedBase, versions: ScopedVersions, fields: []codecField{
	pvScalar("TableNumber"), pvScalar("OI"), pvText("Name"), tdBits("Expires"), pvScalar("Status"),
	pvBlock("legacy", 102, SizeVariable,
		pvScalar("MetadataCount", tdUntil(103)), tdWhen(tdList("MetadataOIs", "MetadataCount", 4, pvScalar("value")), tdUntil(103))),
	pvBlock("discriminator", 103, SizeVariable, pvScalar("Block103Word"), pvScalar("legacyVersion", pvExcept("Block103Word", 0))),
	pvBlock("owned", 104, SizeVariable, pvScalar("OwnedMetadataCount"), tdList("OwnedMetadata", "OwnedMetadataCount", 8, tdChild("value", &textMetadataEntryCodec))),
}}
var textAcroFormFields = []codecField{
	pvScalar("Active"), pvCountedText("Name", pvGate("Active", 1, 1)),
	pvScalar("Required", pvGate("Active", 1, 1)), pvScalar("Multiline", pvGate("Active", 1, 1)),
	pvScalar("ListType", pvGate("Active", 1, 1)), pvScalar("VariableListOI", pvGate("Active", 1, 1)),
	tdChild("Choices", &textChoiceListCodec, pvGate("Active", 1, 1), pvGate("ListType", int64(AcroFormListInline), int64(AcroFormListInline))),
	pvScalar("MaxLength", pvGate("Active", 1, 1)), pvScalar("ExtraLength", pvGate("Active", 1, 1)),
}
var textEditableCodec = codecClass{base: LiveControlPropertiesBase, versions: LiveControlPropertiesVersions, fields: []codecField{
	pvScalar("HideAllowed"), pvScalar("ResizeAllowed"), pvScalar("MoveAllowed"), pvScalar("ChangeKind"),
	pvScalar("FormatChangeAllowed"), pvScalar("TypingAllowed"), pvScalar("PropertyChangeAllowed"), pvScalar("LiveValidation"), pvScalar("ContentVariable"),
	pvWord("SpanStart"), pvWord("SpanEnd"), pvScalar("ContentPickType"), pvScalar("ObjectPropsAllowed"), pvScalar("ListKind"), pvScalar("ButtonFunctionOI"),
	pvCountedText("ToolTip"), pvScalar("ListReturnVariableOI"), pvScalar("LinkVisited"), pvScalar("ListDisplayVariableOI"), pvScalar("MultiSelectAllowed"), pvScalar("SortedListEnabled"),
	tdChild("Choices", &textChoiceListCodec), pvScalar("EnableVariable"), pvScalar("discarded"), pvScalar("Changed"), pvCountedText("Link"),
	pvScalar("RotateAllowed"), pvScalar("TextField"), pvScalar("MinTextWidth"),
	pvCountedText("Name", tdFrom(102)), pvScalar("SelectionVariable", tdFrom(102)), pvScalar("PromptType", tdFrom(102)),
	pvCountedText("SelectionValue", tdFrom(102)), pvScalar("UserHidden", tdFrom(102)), pvScalar("Valid", tdFrom(102)),
	pvBlock("contentIndex", 104, 4, pvScalar("ContentVariableIndex")), pvBlock("link", 105, 8, pvScalar("LinkType"), pvScalar("LinkOI")),
	// Block 106 is read only when it is empty; a nonempty block 106 is not
	// read.
	pvBlock("legacy106", 106, SizeVariable),
	pvBlock("form", 107, SizeVariable, pvScalar("rawFormPrefix"), pvCountedText("FormMask"), pvScalar("FormFieldSource"), pvScalar("FormFieldOI"), tdChild("FormFieldRecord", &textFormFieldCodec)),
	pvBlock("buttons", 108, 8, pvScalar("StartButtonFunctionOI"), pvScalar("EndButtonFunctionOI")),
	pvBlock("caption", 109, SizeVariable, pvCountedText("LiveCaption")), pvBlock("inheritance", 110, 4, pvScalar("Inheritance")),
	pvBlock("tab", 111, 12, pvScalar("TabOrderNumber"), pvScalar("DesignerTabVisible"), pvScalar("TabStopAllowed")),
	pvBlock("upload", 112, SizeVariable, pvCountedText("UploadPrompt")), pvBlock("library", 113, 4, pvScalar("InLibrary")),
	pvBlock("scoped", 114, SizeVariable, tdChild("Scoped", &textScopedCodec)),
	pvBlock("children", 115, SizeVariable, tdDomain(pvScalar("childrenPresent"), 0)),
	pvBlock("outline", 116, 4, pvScalar("OutlineTreeExcluded")), pvBlock("reserved117", 117, SizeVariable),
	pvBlock("textProperties", 118, SizeVariable, pvScalar("TextPropertiesEditable")), pvBlock("comment", 119, 4, pvScalar("RequireComment")),
	pvBlock("objectVariables", 120, SizeVariable, pvScalar("ObjPropsCount"), tdList("ObjPropsVars", "ObjPropsCount", 4, pvScalar("value"))),
	{name: "pageName", kind: codecBlock, ordinal: 121, fixedSize: 4, overflow: true, fields: []codecField{pvScalar("PageNameMode"), pvScalar("PageNameVariableOI"), pvCountedText("StaticPageName")}},
	pvBlock("reserved122", 122, 4, pvScalar("Block122Word")),
	pvBlock("editRoles", 123, SizeVariable, pvScalar("EditRolesPresent"), pvScalar("EditRolesCount"), tdList("EditRoleOIs", "EditRolesCount", 4, pvScalar("value"))),
	pvBlock("reserved124", 124, SizeVariable), pvBlock("acro", 125, SizeVariable, tdGroup("AcroForm", textAcroFormFields...)),
}}
var textColorSchemeEntryFields = append([]codecField{pvScalar("Word"), pvText("Name")}, append(tdColor("Fore", 102), append(tdColor("Back", 102), pvScalar("Trail", tdFrom(103)))...)...)
var textColorSchemeCodec = codecClass{base: ColorSchemeBase, versions: ColorSchemeVersions, fields: []codecField{
	pvScalar("Flag"), tdChild("Fore", &paraColorCodec, tdFrom(102)), pvScalar("Fore", tdUntil(101)),
	tdChild("Back", &paraColorCodec, tdFrom(102)), pvScalar("Back", tdUntil(101)),
	tdWhen(tdGroup("Extra", pvScalar("0"), pvScalar("1")), tdFrom(103)),
	{name: "Entries", kind: codecList, fixedCount: colorSchemeFixedEntries, minBytes: 1, conditions: []codecCondition{tdUntil(103), pvExcept("Flag", 0)}, fields: textColorSchemeEntryFields},
	pvScalar("EntryCount", tdFrom(104), pvExcept("Flag", 0)), tdWhen(tdList("Entries", "EntryCount", colorSchemeEntryMinBytes, textColorSchemeEntryFields...), tdFrom(104), pvExcept("Flag", 0)),
}}
