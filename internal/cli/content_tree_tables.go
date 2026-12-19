package cli

import (
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func appContentTreeTable(value exstream.ApplicationContentTree) output.Table {
	rows := [][]string{
		{"application", value.Application.Name, intString(value.Application.OI), displayVersionString(value.Application.DisplayVersion, value.Application.Version), value.Application.StatusLabel, "", joinNonEmpty(applicationConfigSummary(value.Application), contentTreeSummary(value.Summary, value.MaxDepth))},
	}
	for _, item := range value.OutputQueues {
		rows = append(rows, []string{"output_queue", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.DataFiles {
		rows = append(rows, []string{"data_file", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.StyleSheets {
		rows = append(rows, []string{"style_sheet", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.PaperTypes {
		rows = append(rows, []string{"paper_type", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.Campaigns {
		rows = append(rows, []string{"campaign", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.IncludedApps {
		rows = append(rows, []string{"included_application", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range value.IncludedByApps {
		rows = append(rows, []string{"included_by_application", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), "dxf_element=" + item.DXFElement})
	}
	appendApplicationArchiveRows(&rows, value.SearchKeys, value.BarcodePrefixes)
	for _, item := range value.Variables {
		rows = append(rows, []string{"application_variable", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), applicationVariableValue(item)})
	}
	for _, item := range value.MetadataVariables {
		rows = append(rows, []string{"metadata_variable", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, "", "metadata_value_variable"})
	}
	for _, doc := range value.Documents {
		rows = append(rows, []string{"document", doc.Document.Name, intString(doc.Document.OI), displayVersionString(doc.Document.DisplayVersion, doc.Document.Version), doc.Document.StatusLabel, "", documentValue(doc.Document, len(doc.Pages), len(doc.Sections))})
		for _, page := range doc.Pages {
			rows = append(rows, []string{"page", page.Name, intString(page.OI), displayVersionString(page.DisplayVersion, page.Version), page.StatusLabel, intString(page.Seq), contentTreePageValue(page)})
			for _, frame := range page.Frames {
				rows = append(rows, []string{"page_frame", layoutFrameName(frame), "", "", "", intString(frame.Seq), layoutFrameValue(frame)})
			}
			appendComponentRowsWithType(&rows, page.Components, "page_component")
		}
		for _, section := range doc.Sections {
			item := section.Section
			componentCount := 0
			for _, paragraph := range section.Paragraphs {
				componentCount += len(paragraph.Components)
			}
			rows = append(rows, []string{"section", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), documentSectionValueWithCounts(item, len(section.Paragraphs), componentCount)})
			for _, paragraph := range section.Paragraphs {
				para := paragraph.Paragraph
				rows = append(rows, []string{"paragraph", paragraphName(para), intString(para.OI), displayVersionString(para.DisplayVersion, para.Version), para.StatusLabel, intString(para.Seq), paragraphValueWithComponentCount(para, len(paragraph.Components))})
				appendComponentRows(&rows, paragraph.Components)
			}
		}
	}
	for _, view := range value.Views {
		item := view.View
		value := "default=" + boolString(item.IsDefault)
		if item.TypeCode != "" {
			value += " preview_type=" + item.TypeCode
		}
		rows = append(rows, []string{item.Role, item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), value})
	}
	for _, finding := range value.LifecycleFindings {
		rows = append(rows, []string{"lifecycle_finding", "", "", "", "", "", finding})
	}
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "SEQ", "VALUE"},
		Rows:    rows,
	}
}

func contentTreeSummary(summary exstream.ContentTreeSummary, maxDepth int) string {
	parts := []string{
		"max_depth=" + countString(int64(maxDepth)),
		"documents=" + countString(int64(summary.Documents)),
		"pages=" + countString(int64(summary.Pages)),
		"doc_message_uses=" + countString(int64(summary.DocMessageUses)),
		"view_pages=" + countString(int64(summary.ViewPages)),
		"message_pages=" + countString(int64(summary.MessagePages)),
		"output_queues=" + countString(int64(summary.OutputQueues)),
		"data_files=" + countString(int64(summary.DataFiles)),
		"style_sheets=" + countString(int64(summary.StyleSheets)),
		"paper_types=" + countString(int64(summary.PaperTypes)),
		"campaigns=" + countString(int64(summary.Campaigns)),
		"included_applications=" + countString(int64(summary.IncludedApps)),
		"included_by_applications=" + countString(int64(summary.IncludedByApps)),
		"search_keys=" + countString(int64(summary.SearchKeys)),
		"barcode_prefixes=" + countString(int64(summary.BarcodePrefixes)),
		"application_variables=" + countString(int64(summary.ApplicationVars)),
		"metadata_variables=" + countString(int64(summary.MetadataVariables)),
		"page_frames=" + countString(int64(summary.LayoutFrames)),
		"page_components=" + countString(int64(summary.PageComponents)),
		"sections=" + countString(int64(summary.Sections)),
		"paragraphs=" + countString(int64(summary.Paragraphs)),
		"components=" + countString(int64(summary.Components)),
		"nested=" + countString(int64(summary.NestedComponents)),
		"variables=" + countString(int64(summary.Variables)),
		"variable_uses=" + countString(int64(summary.VariableUses)),
		"content_variable_uses=" + countString(int64(summary.ContentVariableUses)),
		"unique_variables=" + countString(int64(summary.UniqueVariables)),
		"unique_editable_properties=" + countString(int64(summary.UniqueEditableProperties)),
		"rules=" + countString(int64(summary.Rules)),
		"text_rules=" + countString(int64(summary.TextRules)),
		"usage_rules=" + countString(int64(summary.ComponentRules)),
		"unique_rules=" + countString(int64(summary.UniqueRules)),
		"library_components=" + countString(int64(summary.LibraryComponents)),
		"library_component_refs=" + countString(int64(summary.LibraryComponentRefs)),
		"direct_library_component_refs=" + countString(int64(summary.DirectLibraryRefs)),
		"nested_library_component_refs=" + countString(int64(summary.NestedLibraryRefs)),
		"unique_library_components=" + countString(int64(summary.UniqueLibraries)),
		"design_layers=" + countString(int64(summary.DesignLayers)),
		"unique_languages=" + countString(int64(summary.UniqueLanguages)),
		"unique_paper_types=" + countString(int64(summary.UniquePaperTypes)),
		"unique_page_templates=" + countString(int64(summary.UniquePageTemplates)),
		"unique_message_templates=" + countString(int64(summary.UniqueMessageTemplates)),
		"unique_message_types=" + countString(int64(summary.UniqueMessageTypes)),
	}
	if summary.UniqueNamedFlows > 0 {
		parts = append(parts, "unique_named_flows="+countString(int64(summary.UniqueNamedFlows)))
	}
	if summary.Functions > 0 {
		parts = append(parts, "functions="+countString(int64(summary.Functions)))
	}
	if summary.UniqueFunctions > 0 {
		parts = append(parts, "unique_functions="+countString(int64(summary.UniqueFunctions)))
	}
	if summary.Messages > 0 {
		parts = append(parts, "messages="+countString(int64(summary.Messages)))
	}
	if summary.UniqueMessages > 0 {
		parts = append(parts, "unique_messages="+countString(int64(summary.UniqueMessages)))
	}
	if summary.UniqueDocuments > 0 {
		parts = append(parts, "unique_documents="+countString(int64(summary.UniqueDocuments)))
	}
	if summary.UniquePages > 0 {
		parts = append(parts, "unique_pages="+countString(int64(summary.UniquePages)))
	}
	if summary.UniqueDataFiles > 0 {
		parts = append(parts, "unique_data_files="+countString(int64(summary.UniqueDataFiles)))
	}
	if summary.UniqueOutputDevices > 0 {
		parts = append(parts, "unique_output_devices="+countString(int64(summary.UniqueOutputDevices)))
	}
	if summary.Fields > 0 {
		parts = append(parts, "fields="+countString(int64(summary.Fields)))
	}
	if summary.UniqueFields > 0 {
		parts = append(parts, "unique_fields="+countString(int64(summary.UniqueFields)))
	}
	if summary.UniqueDesignLayers > 0 {
		parts = append(parts, "unique_design_layers="+countString(int64(summary.UniqueDesignLayers)))
	}
	if summary.UniqueBannerPages > 0 {
		parts = append(parts, "unique_banner_pages="+countString(int64(summary.UniqueBannerPages)))
	}
	if summary.UniqueInserters > 0 {
		parts = append(parts, "unique_inserters="+countString(int64(summary.UniqueInserters)))
	}
	if summary.NamedFlows > 0 {
		parts = append(parts, "named_flows="+countString(int64(summary.NamedFlows)))
	}
	if summary.UniqueBarcodes > 0 {
		parts = append(parts, "unique_barcodes="+countString(int64(summary.UniqueBarcodes)))
	}
	if summary.UniqueSearchKeys > 0 {
		parts = append(parts, "unique_search_keys="+countString(int64(summary.UniqueSearchKeys)))
	}
	if summary.UniqueNamedColors > 0 {
		parts = append(parts, "unique_named_colors="+countString(int64(summary.UniqueNamedColors)))
	}
	if summary.UniqueColorFamilies > 0 {
		parts = append(parts, "unique_color_families="+countString(int64(summary.UniqueColorFamilies)))
	}
	if summary.UniqueFonts > 0 {
		parts = append(parts, "unique_fonts="+countString(int64(summary.UniqueFonts)))
	}
	if summary.UniqueFontFaces > 0 {
		parts = append(parts, "unique_font_faces="+countString(int64(summary.UniqueFontFaces)))
	}
	if summary.UniqueContainerLabels > 0 {
		parts = append(parts, "unique_container_labels="+countString(int64(summary.UniqueContainerLabels)))
	}
	if summary.UniqueMetadata > 0 {
		parts = append(parts, "unique_metadata="+countString(int64(summary.UniqueMetadata)))
	}
	if summary.UniqueCascadingStyles > 0 {
		parts = append(parts, "unique_cascading_style_sheets="+countString(int64(summary.UniqueCascadingStyles)))
	}
	if summary.ApprovalGaps > 0 {
		parts = append(parts, "approval_gaps="+countString(int64(summary.ApprovalGaps)))
	}
	if len(summary.ComponentTypes) > 0 {
		parts = append(parts, "component_types="+componentTypeSummary(summary.ComponentTypes))
	}
	return strings.Join(parts, "; ")
}

func applicationVariableValue(item exstream.ApplicationVariable) string {
	var parts []string
	if item.DXFElement != "" {
		parts = append(parts, "dxf_element="+item.DXFElement)
	}
	if item.DXFReference != "" {
		parts = append(parts, "dxf_reference="+item.DXFReference)
	}
	if item.FolderPath != "" {
		parts = append(parts, "folder="+item.FolderPath)
	}
	if item.CalculationCode != "" || item.Calculation != "" {
		parts = append(parts, "calculation="+displayCodeLabel(item.CalculationCode, item.Calculation))
	}
	if item.ComputeTimeCode != "" || item.ComputeTime != "" {
		parts = append(parts, "compute_time="+displayCodeLabel(item.ComputeTimeCode, item.ComputeTime))
	}
	if item.PostSortCode != "" || item.PostSort != "" {
		parts = append(parts, "post_sort="+displayCodeLabel(item.PostSortCode, item.PostSort))
	}
	return strings.Join(parts, "; ")
}

func componentTypeSummary(values map[string]int) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+":"+intString(int64(values[key])))
	}
	return strings.Join(parts, ",")
}

func appendComponentRows(rows *[][]string, components []exstream.ContentComponent) {
	appendComponentRowsWithType(rows, components, "component")
}

func appendComponentRowsWithType(rows *[][]string, components []exstream.ContentComponent, rowType string) {
	for _, component := range components {
		*rows = append(*rows, []string{
			rowType,
			componentName(component),
			"",
			displayVersionString("", component.Version),
			"",
			intString(component.Seq),
			componentValue(component),
		})
		for _, ref := range component.Refs {
			role := ref.Kind
			if ref.Role != "" {
				role = ref.Role
			}
			*rows = append(*rows, []string{
				"component_ref:" + role,
				ref.Name,
				intString(ref.OI),
				displayVersionString("", ref.Version),
				ref.StatusLabel,
				"",
				componentFindingValue(ref),
			})
		}
		appendComponentRowsWithType(rows, component.Children, rowType)
	}
}

func componentFindingValue(ref exstream.ComponentFinding) string {
	parts := []string{}
	if ref.RefColumn != "" {
		parts = append(parts, "column="+ref.RefColumn)
	}
	if ref.DXFElement != "" {
		parts = append(parts, "dxf_element="+ref.DXFElement)
	}
	if ref.DXFReference != "" {
		parts = append(parts, "dxf_reference="+ref.DXFReference)
	}
	if ref.RelationOI != 0 {
		parts = append(parts, "relation_oi="+intString(ref.RelationOI))
	}
	if ref.RelationSeq != 0 {
		parts = append(parts, "relation_seq="+intString(ref.RelationSeq))
	}
	if ref.RelationOwnerOI != 0 {
		parts = append(parts, "relation_owner_oi="+intString(ref.RelationOwnerOI))
	}
	if ref.RelationLength != 0 {
		parts = append(parts, "relation_length="+intString(ref.RelationLength))
	}
	if ref.RelationOffset != 0 {
		parts = append(parts, "relation_offset="+intString(ref.RelationOffset))
	}
	if ref.RuleText != "" {
		parts = append(parts, "rule_text="+ref.RuleText)
	}
	if ref.AdvancedCode != "" || ref.Advanced != "" {
		parts = append(parts, "advanced="+displayCodeLabel(ref.AdvancedCode, ref.Advanced))
	}
	if ref.DefaultIncludeCode != "" || ref.DefaultInclude != "" {
		parts = append(parts, "default_include="+displayCodeLabel(ref.DefaultIncludeCode, ref.DefaultInclude))
	}
	if ref.InLibraryCode != "" || ref.InLibrary != "" {
		parts = append(parts, "in_library="+displayCodeLabel(ref.InLibraryCode, ref.InLibrary))
	}
	if ref.MaxCopies != "" {
		parts = append(parts, "max_copies="+ref.MaxCopies)
	}
	if ref.TraceLevelCode != "" || ref.TraceLevel != "" {
		parts = append(parts, "trace_level="+displayCodeLabel(ref.TraceLevelCode, ref.TraceLevel))
	}
	if ref.WatchLevelCode != "" || ref.WatchLevel != "" {
		parts = append(parts, "watch_level="+displayCodeLabel(ref.WatchLevelCode, ref.WatchLevel))
	}
	return strings.Join(parts, "; ")
}

func componentValue(component exstream.ContentComponent) string {
	parts := []string{}
	if component.ComponentType != "" {
		parts = append(parts, "component_type="+displayCodeLabel(component.ComponentType, component.ComponentTypeLabel))
	}
	if component.DXFElement != "" {
		parts = append(parts, "dxf_element="+component.DXFElement)
	}
	if component.DXFReference != "" {
		parts = append(parts, "dxf_reference="+component.DXFReference)
	}
	if component.ComponentKind != "" {
		parts = append(parts, "component_kind="+component.ComponentKind)
	}
	if component.Structure != nil {
		parts = append(parts, "structure="+component.Structure.Kind)
	}
	if component.StartOnly {
		parts = append(parts, "start_only=yes")
	}
	if component.Depth != 0 {
		parts = append(parts, "depth="+intString(component.Depth))
	}
	if component.LanguageOI != "" {
		parts = append(parts, "language="+refNameValue(component.LanguageName, component.LanguageOI))
	}
	if component.OwnerTN != "" {
		parts = append(parts, "owner_tn="+component.OwnerTN)
	}
	if component.OwnerKind != "" {
		parts = append(parts, "owner_kind="+component.OwnerKind)
	}
	if component.RuleOI != "" {
		parts = append(parts, "rule="+refNameValue(component.RuleName, component.RuleOI))
	}
	if component.ManyVarOI != "" {
		if component.ManyVarName != "" || component.ManyVarTargetOI != 0 {
			variableOI := component.ManyVarOI
			if component.ManyVarTargetOI != 0 {
				variableOI = intString(component.ManyVarTargetOI)
			}
			parts = append(parts, "variable="+refNameValue(component.ManyVarName, variableOI))
			parts = append(parts, "variable_relation="+component.ManyVarOI)
		} else {
			parts = append(parts, "variable_relation="+component.ManyVarOI)
		}
	}
	if component.ManyRuleOI != "" {
		if component.ManyRuleResolved {
			switch component.ManyRuleKind {
			case "variable":
				parts = append(parts, "usage_rule_variable="+refNameValue(component.ManyRuleName, component.ManyRuleOI))
			default:
				parts = append(parts, "usage_rule="+refNameValue(component.ManyRuleName, component.ManyRuleOI))
			}
		} else {
			parts = append(parts, "usage_rule_relation="+component.ManyRuleOI)
		}
	}
	if component.LibraryCompOI != "" {
		parts = append(parts, "library_component="+refNameValue(component.LibraryCompName, component.LibraryCompOI))
	}
	if component.ManyMessageOI != "" {
		parts = append(parts, "message="+refNameValue(component.ManyMessageName, component.ManyMessageOI))
	}
	if component.DesignLayerOI != "" {
		parts = append(parts, "design_layer="+refNameValue(component.DesignLayerName, component.DesignLayerOI))
	}
	if component.NamedFlowOI != "" {
		parts = append(parts, "named_flow="+refNameValue(component.NamedFlowName, component.NamedFlowOI))
	}
	if component.ManyFuncOI != "" {
		if component.ManyFuncResolved {
			switch component.ManyFuncKind {
			case "variable":
				parts = append(parts, "function_variable="+refNameValue(component.ManyFuncName, component.ManyFuncOI))
			default:
				parts = append(parts, "function="+refNameValue(component.ManyFuncName, component.ManyFuncOI))
			}
		} else {
			parts = append(parts, "function_relation="+component.ManyFuncOI)
		}
	}
	if component.ManyFieldOI != "" {
		if component.ManyFieldResolved {
			parts = append(parts, "field="+refNameValue(component.ManyFieldName, component.ManyFieldOI))
		} else {
			parts = append(parts, "field_relation="+component.ManyFieldOI)
		}
	}
	if component.ManyHyperOI != "" {
		parts = append(parts, "hyperlink_anchor="+component.ManyHyperOI)
	}
	if component.ManyIRoleOI != "" {
		parts = append(parts, "internal_role="+component.ManyIRoleOI)
	}
	if component.HasContent {
		parts = append(parts, "content_bytes="+intString(component.ContentBytes))
	}
	return strings.Join(parts, "; ")
}

func componentName(component exstream.ContentComponent) string {
	componentType := component.ComponentType
	if component.ComponentTypeLabel != "" {
		componentType = component.ComponentTypeLabel + ", " + component.ComponentType
	}
	if component.ComponentKind != "" && componentType != "" {
		return component.ComponentKind + " (" + componentType + ")"
	}
	if component.ComponentKind != "" {
		return component.ComponentKind
	}
	return componentType
}

func componentUseValue(use exstream.ComponentUse) string {
	parts := []string{}
	if use.RefColumn != "" {
		parts = append(parts, "column="+use.RefColumn)
	}
	if use.ComponentType != "" {
		parts = append(parts, "component_type="+displayCodeLabel(use.ComponentType, use.ComponentTypeLabel))
	}
	if use.DXFElement != "" {
		parts = append(parts, "dxf_element="+use.DXFElement)
	}
	if use.DXFReference != "" {
		parts = append(parts, "dxf_reference="+use.DXFReference)
	}
	if use.ComponentKind != "" {
		parts = append(parts, "component_kind="+use.ComponentKind)
	}
	if use.OwnerTN != "" {
		parts = append(parts, "owner_tn="+use.OwnerTN)
	}
	if use.OwnerKind != "" {
		parts = append(parts, "owner_kind="+use.OwnerKind)
	}
	if use.LanguageOI != "" {
		parts = append(parts, "language="+refNameValue(use.LanguageName, use.LanguageOI))
	}
	if use.HasContent {
		parts = append(parts, "content_bytes="+intString(use.ContentBytes))
	}
	return strings.Join(parts, "; ")
}

func applicationViewValue(ref exstream.ApplicationViewRef) string {
	parts := []string{"default=" + boolString(ref.IsDefault)}
	if ref.OutputOI != "" {
		value := ref.OutputOI
		if ref.OutputName != "" {
			value = displayCodeLabel(ref.OutputOI, ref.OutputName)
		}
		parts = append(parts, "output="+value)
	}
	if ref.TypeCode != "" {
		parts = append(parts, "preview_type="+ref.TypeCode)
	}
	return strings.Join(parts, "; ")
}

func firstNonZero(values ...int64) int64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func layoutFrameUseValue(use exstream.LayoutFrameUse) string {
	parts := []string{}
	if use.RefColumn != "" {
		parts = append(parts, "column="+use.RefColumn)
	}
	if use.DXFElement != "" {
		parts = append(parts, "dxf_element="+use.DXFElement)
	}
	if use.DXFReference != "" {
		parts = append(parts, "dxf_reference="+use.DXFReference)
	}
	if use.RefName != "" {
		parts = append(parts, "ref_name="+use.RefName)
	}
	if use.OwnerTN != "" {
		parts = append(parts, "owner_tn="+use.OwnerTN)
	}
	if use.LanguageOI != "" {
		parts = append(parts, "language="+refNameValue(use.LanguageName, use.LanguageOI))
	}
	if use.NamedFlowOI != "" {
		parts = append(parts, "named_flow="+refNameValue(use.NamedFlowName, use.NamedFlowOI))
	}
	if use.TemplateOI != "" {
		parts = append(parts, "template="+refNameValue(use.TemplateName, use.TemplateOI))
	}
	if use.MessageTypeOI != "" {
		parts = append(parts, "message_type="+refNameValue(use.MessageTypeName, use.MessageTypeOI))
	}
	if use.PaperTypeOI != "" {
		parts = append(parts, "paper_type="+refNameValue(use.PaperTypeName, use.PaperTypeOI))
	}
	var capabilities []string
	if use.CanBeText {
		capabilities = append(capabilities, "text")
	}
	if use.CanBeGraphic {
		capabilities = append(capabilities, "graphic")
	}
	if use.CanBeTableFlow {
		capabilities = append(capabilities, "table_flow")
	}
	if use.CanBeTOC {
		capabilities = append(capabilities, "toc")
	}
	if len(capabilities) > 0 {
		parts = append(parts, "capabilities="+strings.Join(capabilities, ","))
	}
	return strings.Join(parts, "; ")
}
