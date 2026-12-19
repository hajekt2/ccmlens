package payload

func projectMetadataRecord(v *codecValue) MetadataRecord {
	m := MetadataRecord{Version: v.version, Order: v.u32("order"), Options: v.u32("options"), AlternateText: v.textAt("altText"), OrderOffset: v.offset("order"), OptionsOffset: v.offset("options"), Language: v.wordAt("languageWord"), LanguageName: v.textAt("languageName"), StructureTag: v.wordAt("pdfTagWord"), LanguageOption: v.wordAt("languageOption"), ScopedLanguageVariable: v.wordAt("languageVar"), TableHeaderID: v.textAt("headerID")}
	m.TableHeaderIDRefs = projectList(v, "headerRefs", func(item *codecValue) string { return item.textAt("reference") })
	for _, field := range paraMetadataRecordCodec.fields {
		if field.kind == codecBlock {
			if b := v.field(field.name); b != nil {
				ordinal := field.ordinal
				if v.version.Negative() {
					ordinal = -ordinal
				}
				m.Blocks = append(m.Blocks, MetadataRecordBlock{Marker: ordinal, RecordOffset: b.start, PayloadOffset: b.start + 8, PayloadBytes: b.end - b.start - 8})
			}
		}
	}
	return m
}
func projectChoiceList(v *codecValue) ChoiceList {
	l := ChoiceList{Version: v.version, Items: projectList(v, "Items", func(item *codecValue) ListItem {
		return ListItem{Display: item.textAt("Display"), Value: item.textAt("Value")}
	})}
	if l.Items == nil {
		l.Items = []ListItem{}
	}
	return l
}
func projectFormField(v *codecValue) FormFieldRecord {
	return FormFieldRecord{CombKind: v.wordAt("CombKind"), LineColor: colorMember(v, "LineColor"), FillColor: colorMember(v, "FillColor"), LineWidth: v.wordAt("LineWidth"), FillEnabled: v.wordAt("FillEnabled"), AutoSized: v.wordAt("AutoSized"), FormSpace: v.wordAt("FormSpace"), FormHeight: v.wordAt("FormHeight"), FormWidth: v.wordAt("FormWidth"), FormInsertAllowed: v.wordAt("FormInsertAllowed")}
}
func projectScoped(v *codecValue) *Scoped {
	metadataOIs := projectWordList(v, "MetadataOIs")
	if metadataOIs == nil && v.find("MetadataOIs") != nil {
		metadataOIs = []int32{}
	}
	s := &Scoped{Version: v.version, TableNumber: v.u32("TableNumber"), OI: v.u32("OI"), Name: v.textAt("Name"), Expires: v.bitsAt("Expires"), Status: v.u32("Status"), MetadataOIs: metadataOIs, OwnedMetadataCount: v.wordAt("OwnedMetadataCount"), OwnedMetadataCountPresent: v.find("OwnedMetadataCount") != nil, OwnedMetadataOffset: v.offset("OwnedMetadataCount")}
	if s.OwnedMetadataCountPresent {
		s.OwnedMetadata = projectList(v, "OwnedMetadata", func(item *codecValue) MetadataEntry {
			m := item.field("value")
			return MetadataEntry{Version: m.version, OwnerTableNumber: m.u32("OwnerTableNumber"), MetadataOI: m.u32("MetadataOI"), ValueText: m.textAt("ValueText"), ValueVarOI: m.wordAt("ValueVarOI")}
		})
		if s.OwnedMetadata == nil {
			s.OwnedMetadata = []MetadataEntry{}
		}
	}
	if f := v.find("Block103Word"); f != nil {
		word := int32(f.word)
		s.Block103Word = &word
	}
	return s
}
func projectAcro(v *codecValue) *AcroFormField {
	if v == nil {
		return nil
	}
	a := &AcroFormField{Active: v.u32("Active"), Name: v.textAt("Name"), Required: v.u32("Required"), Multiline: v.u32("Multiline"), ListType: v.u32("ListType"), VariableListOI: v.u32("VariableListOI"), MaxLength: v.u32("MaxLength"), ExtraLength: v.u32("ExtraLength")}
	if f := v.field("Choices"); f != nil {
		l := projectChoiceList(f)
		a.Choices = &l
	}
	return a
}
func projectEditable(v *codecValue) LiveControlProperties {
	if v == nil {
		return LiveControlProperties{}
	}
	e := LiveControlProperties{Version: v.version, Words: projectWords(v, textEditableCodec.fields), HasName: v.field("Name") != nil}
	e.HideAllowed, e.ResizeAllowed, e.MoveAllowed = v.wordAt("HideAllowed"), v.wordAt("ResizeAllowed"), v.wordAt("MoveAllowed")
	e.ChangeKind, e.FormatChangeAllowed, e.TypingAllowed, e.PropertyChangeAllowed = v.wordAt("ChangeKind"), v.wordAt("FormatChangeAllowed"), v.wordAt("TypingAllowed"), v.wordAt("PropertyChangeAllowed")
	e.LiveValidation, e.ContentVariable, e.ContentPickType, e.ObjectPropsAllowed = v.wordAt("LiveValidation"), v.wordAt("ContentVariable"), v.wordAt("ContentPickType"), v.wordAt("ObjectPropsAllowed")
	e.ListKind, e.ButtonFunctionOI, e.ToolTip = v.wordAt("ListKind"), v.wordAt("ButtonFunctionOI"), v.textAt("ToolTip")
	e.ListReturnVariableOI, e.LinkVisited, e.ListDisplayVariableOI = v.wordAt("ListReturnVariableOI"), v.wordAt("LinkVisited"), v.wordAt("ListDisplayVariableOI")
	e.MultiSelectAllowed, e.SortedListEnabled = v.wordAt("MultiSelectAllowed"), v.wordAt("SortedListEnabled")
	if f := v.field("Choices"); f != nil {
		e.Choices = projectChoiceList(f)
	}
	e.EnableVariable, e.Changed, e.Link = v.wordAt("EnableVariable"), v.wordAt("Changed"), v.textAt("Link")
	e.RotateAllowed, e.TextField, e.MinTextWidth = v.wordAt("RotateAllowed"), v.wordAt("TextField"), v.wordAt("MinTextWidth")
	e.Name, e.SelectionVariable, e.PromptType, e.SelectionValue = v.textAt("Name"), v.wordAt("SelectionVariable"), v.wordAt("PromptType"), v.textAt("SelectionValue")
	e.UserHidden, e.Valid = v.wordAt("UserHidden"), v.wordAt("Valid")
	e.ContentVariableIndex, e.LinkType, e.LinkOI = v.wordAt("ContentVariableIndex"), v.wordAt("LinkType"), v.wordAt("LinkOI")
	e.FormMask, e.FormFieldSource, e.FormFieldOI = v.textAt("FormMask"), v.wordAt("FormFieldSource"), v.wordAt("FormFieldOI")
	if f := v.find("FormFieldRecord"); f != nil {
		info := projectFormField(f)
		e.FormFieldRecord = &info
	}
	e.StartButtonFunctionOI, e.EndButtonFunctionOI, e.LiveCaption = v.wordAt("StartButtonFunctionOI"), v.wordAt("EndButtonFunctionOI"), v.textAt("LiveCaption")
	e.Inheritance, e.TabOrderNumber, e.DesignerTabVisible, e.TabStopAllowed = v.wordAt("Inheritance"), v.wordAt("TabOrderNumber"), v.wordAt("DesignerTabVisible"), v.wordAt("TabStopAllowed")
	e.UploadPrompt, e.InLibrary = v.textAt("UploadPrompt"), v.wordAt("InLibrary")
	if f := v.find("Scoped"); f != nil {
		e.Scoped = projectScoped(f)
		e.ScopedOffset = f.start
	}
	e.OutlineTreeExcluded, e.TextPropertiesEditable, e.RequireComment = v.wordAt("OutlineTreeExcluded"), v.wordAt("TextPropertiesEditable"), v.wordAt("RequireComment")
	e.ObjPropsVars = projectWordList(v, "ObjPropsVars")
	e.PageNameMode, e.PageNameVariableOI, e.StaticPageName = v.wordAt("PageNameMode"), v.wordAt("PageNameVariableOI"), v.textAt("StaticPageName")
	e.EditRolesPresent = v.wordAt("EditRolesPresent")
	e.EditRoleOIs = projectWordList(v, "EditRoleOIs")
	if b := v.field("editRoles"); b != nil {
		e.EditRolesOffset = b.start + 8
		if e.EditRoleOIs == nil {
			e.EditRoleOIs = []int32{}
		}
	}
	if b := v.field("acro"); b != nil {
		e.AcroFormOffset = b.start + 8
		e.AcroForm = projectAcro(b.field("AcroForm"))
	}
	for _, f := range v.children {
		if f.kind == codecBlock {
			e.blockStart = f.start
			break
		}
	}
	return e
}
func projectColorScheme(v *codecValue) ColorScheme {
	x := ColorScheme{Version: v.version, Flag: v.u32("Flag"), Fore: colorMember(v, "Fore"), Back: colorMember(v, "Back")}
	projectArray(v, "Extra", x.Extra[:])
	x.Entries = projectList(v, "Entries", func(item *codecValue) ColorSchemeEntry {
		return ColorSchemeEntry{Word: item.u32("Word"), Name: item.textAt("Name"), Fore: colorMember(item, "Fore"), Back: colorMember(item, "Back"), Trail: item.u32("Trail")}
	})
	return x
}
