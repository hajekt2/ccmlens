package exstream

func populateApplicationContentTreeReferences(result *ApplicationContentTree) {
	if result == nil {
		return
	}
	refs := contentTreeReferenceIndex{
		messages:              indexContentTreeRefs(result.ReferencedMessages),
		variables:             indexContentTreeRefs(result.ReferencedVariables),
		editableProperties:    indexContentTreeRefs(result.ReferencedEditableProperties),
		rules:                 indexContentTreeRefs(result.ReferencedRules),
		paperTypes:            indexContentTreeRefs(result.ReferencedPaperTypes),
		styleSheets:           indexContentTreeRefs(result.ReferencedStyleSheets),
		pageTemplates:         indexContentTreeRefs(result.ReferencedPageTemplates),
		templates:             indexContentTreeRefs(result.ReferencedTemplates),
		messageTypes:          indexContentTreeRefs(result.ReferencedMessageTypes),
		namedFlows:            indexContentTreeRefs(result.ReferencedNamedFlows),
		functions:             indexContentTreeRefs(result.ReferencedFunctions),
		pageMessageTypes:      result.pageMessageTypes,
		paragraphMessageTypes: result.paragraphMessageTypes,
		pageResourceRefs:      result.pageResourceRefs,
		paragraphResourceRefs: result.paragraphResourceRefs,
	}
	for i := range result.Documents {
		result.Documents[i].Document.References = contentTreeDocumentReferences(refs, result.Documents[i].Document)
		for j := range result.Documents[i].Pages {
			result.Documents[i].Pages[j].References = contentTreePageReferences(refs, result.Documents[i].Pages[j])
		}
		for j := range result.Documents[i].Sections {
			populateContentTreeSectionReferences(&result.Documents[i].Sections[j], refs)
		}
	}
}

func contentTreeDocumentReferences(index contentTreeReferenceIndex, doc DocumentVersion) *DocumentReferences {
	var editableProperty *ObjectRef
	if doc.References != nil {
		editableProperty = doc.References.EditableProperty
	}
	refs := &DocumentReferences{
		PaperTypeVariable:        contentTreeTypedRef(index.variables, "variable", "document_paper_type_variable", documentPropertyValue(doc, "paper_type_variable_oi")),
		MessageIncludeVariable:   contentTreeTypedRef(index.variables, "variable", "document_message_include_variable", documentPropertyValue(doc, "message_selection_variable_oi")),
		ParagraphIncludeVariable: contentTreeTypedRef(index.variables, "variable", "document_paragraph_include_variable", documentPropertyValue(doc, "paragraph_selection_variable_oi")),
		IDVariable:               contentTreeTypedRef(index.variables, "variable", "document_id_variable", documentPropertyValue(doc, "id_variable_oi")),
		EditableProperty:         editableProperty,
	}
	if refs.PaperTypeVariable == nil && refs.MessageIncludeVariable == nil && refs.ParagraphIncludeVariable == nil && refs.IDVariable == nil && refs.EditableProperty == nil {
		return nil
	}
	return refs
}

func documentPropertyValue(doc DocumentVersion, name string) string {
	for _, property := range doc.Properties {
		if property.Name == name {
			return property.Value
		}
	}
	return ""
}

type contentTreeReferenceIndex struct {
	messages              map[int64]ObjectRef
	variables             map[int64]ObjectRef
	rules                 map[int64]ObjectRef
	paperTypes            map[int64]ObjectRef
	styleSheets           map[int64]ObjectRef
	pageTemplates         map[int64]ObjectRef
	templates             map[int64]ObjectRef
	messageTypes          map[int64]ObjectRef
	namedFlows            map[int64]ObjectRef
	functions             map[int64]ObjectRef
	pageMessageTypes      map[int64]ObjectRef
	paragraphMessageTypes map[int64]ObjectRef
	editableProperties    map[int64]ObjectRef
	pageResourceRefs      map[string]map[int64][]ObjectRef
	paragraphResourceRefs map[string]map[int64][]ObjectRef
}

func indexContentTreeRefs(refs []ObjectRef) map[int64]ObjectRef {
	result := make(map[int64]ObjectRef, len(refs))
	for _, ref := range refs {
		if ref.OI != 0 {
			result[ref.OI] = ref
		}
	}
	return result
}

func contentTreePageReferences(index contentTreeReferenceIndex, page DocumentPage) *DocumentPageReferences {
	messageType := contentTreeTypedRef(index.messageTypes, "message_type", "page_message_type", page.MessageTypeOI)
	if messageType == nil && index.pageMessageTypes != nil {
		if ref, ok := index.pageMessageTypes[page.OI]; ok {
			ref.Role = "page_message_type"
			ref.DXFElement = objectRefDXFElement("message_type")
			ref.DXFReference = objectRefDXFReference("message_type")
			messageType = &ref
		}
	}
	var editableProperty *ObjectRef
	if page.References != nil {
		editableProperty = page.References.EditableProperty
	}
	refs := &DocumentPageReferences{
		Template:                      contentTreeTypedRef(index.templates, "template", "page_template", page.TemplateOI),
		PageTemplate:                  contentTreeTypedRef(index.pageTemplates, "page_template", "page_page_template", page.PageTemplateOI),
		StyleSheet:                    contentTreeTypedRef(index.styleSheets, "style_sheet", "page_style_sheet", page.StyleSheetOI),
		Rule:                          contentTreeTypedRef(index.rules, "rule", "page_usage_rule", page.RuleOI),
		FlowToPage:                    contentTreeTypedRef(index.messages, "page", "page_flow_to_page", page.FlowToPageOI),
		MessageType:                   messageType,
		PaperType:                     contentTreeTypedRef(index.paperTypes, "paper_type", "page_paper_type", page.PaperTypeOI),
		PaperTypeVariable:             contentTreeTypedRef(index.variables, "variable", "page_paper_type_variable", page.PaperTypeVariableOI),
		IDVariable:                    contentTreeTypedRef(index.variables, "variable", "page_id_variable", page.IDVariableOI),
		HyperlinkVariable:             contentTreeTypedRef(index.variables, "variable", "page_hyperlink_variable", page.HyperlinkVariableOI),
		AccessibilityLanguageVariable: contentTreeTypedRef(index.variables, "variable", "page_accessibility_language_variable", page.AccessibilityLanguageVariableOI),
		WeightVariable:                contentTreeTypedRef(index.variables, "variable", "page_weight_variable", page.WeightVariableOI),
		InitFunction:                  contentTreeTypedRef(index.functions, "function", "page_init_function", page.InitFunctionOI),
		ValidateFunction:              contentTreeTypedRef(index.functions, "function", "page_validate_function", page.ValidateFunctionOI),
		EditableProperty:              contentTreeTypedRef(index.editableProperties, "editable_property", "page_editable_property", page.EditablePropertyOI),
		Styles:                        contentTreeHierarchyResourceRefs(index.pageResourceRefs, "style", page.OI),
		NamedColors:                   contentTreeHierarchyResourceRefs(index.pageResourceRefs, "named_color", page.OI),
		ColorFamilies:                 contentTreeHierarchyResourceRefs(index.pageResourceRefs, "color_family", page.OI),
		Fonts:                         contentTreeHierarchyResourceRefs(index.pageResourceRefs, "font", page.OI),
		ContainerLabels:               contentTreeHierarchyResourceRefs(index.pageResourceRefs, "container_label", page.OI),
	}
	if refs.EditableProperty == nil {
		refs.EditableProperty = editableProperty
	}
	if refs.Template == nil && refs.PageTemplate == nil && refs.StyleSheet == nil && refs.Rule == nil && refs.FlowToPage == nil && refs.MessageType == nil && refs.PaperType == nil && refs.PaperTypeVariable == nil && refs.IDVariable == nil && refs.HyperlinkVariable == nil && refs.AccessibilityLanguageVariable == nil && refs.WeightVariable == nil && refs.InitFunction == nil && refs.ValidateFunction == nil && refs.EditableProperty == nil && len(refs.Styles) == 0 && len(refs.NamedColors) == 0 && len(refs.ColorFamilies) == 0 && len(refs.Fonts) == 0 && len(refs.ContainerLabels) == 0 {
		return nil
	}
	return refs
}

func populateContentTreeSectionReferences(section *ContentTreeSection, index contentTreeReferenceIndex) {
	if section == nil {
		return
	}
	section.Section.References = &DocumentSectionReferences{
		Rule:             contentTreeTypedRef(index.rules, "rule", "section_usage_rule", section.Section.RuleOI),
		DesignPage:       contentTreeTypedRef(index.messages, "page", "section_design_page", section.Section.DesignPageOI),
		NamedFlow:        contentTreeTypedRef(index.namedFlows, "named_flow", "section_named_flow", section.Section.NamedFlowOI),
		MessageType:      contentTreeTypedRef(index.messageTypes, "message_type", "section_message_type", section.Section.MessageTypeOI),
		EditableProperty: contentTreeTypedRef(index.editableProperties, "editable_property", "section_editable_property", section.Section.EditablePropertyOI),
	}
	if section.Section.References.Rule == nil && section.Section.References.DesignPage == nil && section.Section.References.NamedFlow == nil && section.Section.References.MessageType == nil && section.Section.References.EditableProperty == nil {
		section.Section.References = nil
	}
	for i := range section.Paragraphs {
		section.Paragraphs[i].Paragraph.References = contentTreeParagraphReferences(index, section.Paragraphs[i].Paragraph)
	}
	for i := range section.Sections {
		populateContentTreeSectionReferences(&section.Sections[i], index)
	}
}

func contentTreeParagraphReferences(index contentTreeReferenceIndex, paragraph SectionParagraph) *SectionParagraphReferences {
	messageType := contentTreeTypedRef(index.messageTypes, "message_type", "paragraph_message_type", paragraph.MessageTypeOI)
	if messageType == nil && index.paragraphMessageTypes != nil {
		if ref, ok := index.paragraphMessageTypes[paragraph.OI]; ok {
			ref.Role = "paragraph_message_type"
			ref.DXFElement = objectRefDXFElement("message_type")
			ref.DXFReference = objectRefDXFReference("message_type")
			messageType = &ref
		}
	}
	refs := &SectionParagraphReferences{
		Template:                      contentTreeTypedRef(index.templates, "template", "paragraph_template", paragraph.TemplateOI),
		MessageType:                   messageType,
		PageTemplate:                  contentTreeTypedRef(index.pageTemplates, "page_template", "paragraph_page_template", paragraph.PageTemplateOI),
		PaperType:                     contentTreeTypedRef(index.paperTypes, "paper_type", "paragraph_paper_type", paragraph.PaperTypeOI),
		PaperTypeVariable:             contentTreeTypedRef(index.variables, "variable", "paragraph_paper_type_variable", paragraph.PaperTypeVariableOI),
		IDVariable:                    contentTreeTypedRef(index.variables, "variable", "paragraph_id_variable", paragraph.IDVariableOI),
		Rule:                          contentTreeTypedRef(index.rules, "rule", "paragraph_usage_rule", paragraph.RuleOI),
		StyleSheet:                    contentTreeTypedRef(index.styleSheets, "style_sheet", "paragraph_style_sheet", paragraph.StyleSheetOI),
		FlowToPage:                    contentTreeTypedRef(index.messages, "page", "paragraph_flow_to_page", paragraph.FlowToPageOI),
		HyperlinkVariable:             contentTreeTypedRef(index.variables, "variable", "paragraph_hyperlink_variable", paragraph.HyperlinkVarOI),
		AccessibilityLanguageVariable: contentTreeTypedRef(index.variables, "variable", "paragraph_accessibility_language_variable", paragraph.AccessibilityLanguageVariableOI),
		InitFunction:                  contentTreeTypedRef(index.functions, "function", "paragraph_init_function", paragraph.InitFunctionOI),
		ValidateFunction:              contentTreeTypedRef(index.functions, "function", "paragraph_validate_function", paragraph.ValidateFunctionOI),
		EditableProperty:              contentTreeTypedRef(index.editableProperties, "editable_property", "paragraph_editable_property", paragraph.EditablePropertyOI),
		Styles:                        contentTreeHierarchyResourceRefs(index.paragraphResourceRefs, "style", paragraph.OI),
		NamedColors:                   contentTreeHierarchyResourceRefs(index.paragraphResourceRefs, "named_color", paragraph.OI),
		ColorFamilies:                 contentTreeHierarchyResourceRefs(index.paragraphResourceRefs, "color_family", paragraph.OI),
		Fonts:                         contentTreeHierarchyResourceRefs(index.paragraphResourceRefs, "font", paragraph.OI),
		ContainerLabels:               contentTreeHierarchyResourceRefs(index.paragraphResourceRefs, "container_label", paragraph.OI),
	}
	if refs.Template == nil && refs.MessageType == nil && refs.PageTemplate == nil && refs.PaperType == nil && refs.PaperTypeVariable == nil && refs.IDVariable == nil && refs.Rule == nil && refs.StyleSheet == nil && refs.FlowToPage == nil && refs.HyperlinkVariable == nil && refs.AccessibilityLanguageVariable == nil && refs.InitFunction == nil && refs.ValidateFunction == nil && refs.EditableProperty == nil && len(refs.Styles) == 0 && len(refs.NamedColors) == 0 && len(refs.ColorFamilies) == 0 && len(refs.Fonts) == 0 && len(refs.ContainerLabels) == 0 {
		return nil
	}
	return refs
}

func contentTreeHierarchyResourceRefs(index map[string]map[int64][]ObjectRef, kind string, ownerOI int64) []ObjectRef {
	if ownerOI == 0 || index == nil {
		return nil
	}
	return index[kind][ownerOI]
}

func contentTreeTypedRef(index map[int64]ObjectRef, kind, role, value string) *ObjectRef {
	oi := parseInt(value)
	if oi == 0 {
		return nil
	}
	ref, ok := index[oi]
	if !ok {
		ref = ObjectRef{OI: oi}
	}
	ref.Role = role
	ref.DXFElement = objectRefDXFElement(kind)
	ref.DXFReference = objectRefDXFReference(kind)
	return &ref
}
