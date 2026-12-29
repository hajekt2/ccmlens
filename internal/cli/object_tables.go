package cli

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func objectDescriptionTable(value exstream.ObjectDescription) output.Table {
	rows := [][]string{
		{value.Kind, value.Object.Name, intString(value.Object.OI), displayVersionString(value.Object.DisplayVersion, value.Object.Version), value.Object.StatusLabel, "", ""},
	}
	if value.Details != nil {
		rows = append(rows, libraryObjectRows(*value.Details)...)
	}
	if value.Folder != nil {
		rows = append(rows, folderRows(*value.Folder)...)
	}
	for _, use := range value.UsedByDocuments {
		rows = append(rows, []string{"used_by:document_section", use.DocumentName, intString(use.DocumentOI), displayVersionString(use.DisplayVersion, use.DocumentVersion), use.StatusLabel, intString(use.Seq), documentObjectUseValue(use)})
	}
	for _, use := range value.UsedBySections {
		rows = append(rows, []string{"used_by:section_paragraph", use.SectionName, intString(use.SectionOI), displayVersionString(use.DisplayVersion, use.SectionVersion), use.StatusLabel, intString(use.Seq), sectionObjectUseValue(use)})
	}
	for _, section := range value.Sections {
		rows = append(rows, []string{"section", section.Name, intString(section.OI), displayVersionString(section.DisplayVersion, section.Version), section.StatusLabel, intString(section.Seq), ""})
	}
	if value.Page != nil {
		rows = append(rows, pageRows(*value.Page)...)
	}
	if value.Variable != nil {
		rows = append(rows, variableRows(*value.Variable)...)
	}
	if value.DataFile != nil {
		rows = append(rows, dataFileRows(*value.DataFile)...)
	}
	if value.OutputQueue != nil {
		rows = append(rows, outputQueueRows(*value.OutputQueue)...)
	}
	for _, key := range []string{"VERSION_DESCRIPT", "DESCRIPTION", "EDIT_CREATED", "EDIT_LASTEDITED", "VERSION_APPROVED", "FORMULA_TEXT", "FORMULA", "DEFAULTBACKGROUND", "SIZE_X", "SIZE_Y", "PAGEORIENTATION", "RULE_OI", "DESIGNPAGE_OI", "MESSTYPE_OI"} {
		if value.Columns[key] != "" {
			rows = append(rows, []string{"property", key, "", "", "", "", value.Columns[key]})
		}
	}
	for _, para := range value.Paragraphs {
		rows = append(rows, []string{"paragraph", paragraphName(para), intString(para.RefOI), displayVersionString(para.DisplayVersion, para.Version), para.StatusLabel, intString(para.Seq), paragraphValue(para)})
	}
	for _, ref := range value.ComponentFindings {
		role := ref.Kind
		if ref.Role != "" {
			role = ref.Role
		}
		rows = append(rows, []string{"component_ref:" + role, ref.Name, intString(ref.OI), displayVersionString("", ref.Version), ref.StatusLabel, "", componentFindingValue(ref)})
	}
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "SEQ", "VALUE"},
		Rows:    rows,
	}
}

func addProperty(rows *[][]string, name, value string) {
	if value != "" {
		*rows = append(*rows, []string{"property", name, "", "", "", "", value})
	}
}

func libraryObjectRows(details exstream.LibraryObject) [][]string {
	var rows [][]string
	addProperty(&rows, "description", details.Description)
	addProperty(&rows, "version_note", details.Lifecycle.VersionDescription)
	addProperty(&rows, "folder_path", details.FolderPath)
	if details.Folder != nil {
		rows = append(rows, []string{"ref:folder", details.Folder.Name, intString(details.Folder.OI), "", "", "", objectRefValue(*details.Folder)})
	}
	addProperty(&rows, "dxf_element", details.DXFElement)
	if !hasNamedTypeProperty(details.Properties) {
		addProperty(&rows, "type_code", details.TypeCode)
	}
	if details.HasContent {
		addProperty(&rows, "content_bytes", intString(details.ContentBytes))
	}
	if details.DecodedContent != nil {
		addProperty(&rows, "decoded_content_status", details.DecodedContent.Status)
		for _, payload := range details.DecodedContent.Payloads {
			rows = append(rows, []string{
				"content_payload:" + payload.Status,
				payload.OwnerTable,
				intString(payload.OwnerOI),
				displayVersionString("", payload.OwnerVersion),
				payload.ComponentType,
				intString(payload.Seq),
				decodedContentPayloadValue(payload),
			})
		}
	}
	addProperty(&rows, "rule_text", details.RuleText)
	addProperty(&rows, "dxf_rule_content", details.DXFRuleContent)
	addProperty(&rows, "condition", details.ConditionText)
	addProperty(&rows, "code_text", details.CodeText)
	addProperty(&rows, "content_text", details.ContentText)
	for _, property := range details.Properties {
		addProperty(&rows, property.Name, objectPropertyValue(property))
	}
	for _, ref := range details.References {
		rows = append(rows, []string{"ref:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", objectRefValue(ref)})
	}
	for _, part := range details.BarcodeParts {
		name := part.TextValue
		oi := part.RefOI
		if part.Variable != nil {
			name = part.Variable.Name
			oi = part.Variable.OI
		}
		rows = append(rows, []string{"barcode_part", name, intString(oi), "", "", intString(part.Seq), barcodeBuildPartValue(part)})
	}
	for _, use := range details.StyleUses {
		rows = append(rows, []string{"style_use", styleUseName(use), styleUseOI(use), "", "", intString(use.Seq), styleUseValue(use)})
	}
	for _, size := range details.FontFaceSizes {
		rows = append(rows, []string{"font_face_size", "", "", "", "", intString(size.Seq), fontFaceSizeValue(size)})
	}
	for _, ref := range details.UsedByVars {
		rows = append(rows, []string{"used_by:variable", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", objectRefValue(ref)})
	}
	for _, ref := range details.UsedByObjects {
		rows = append(rows, []string{"used_by:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", objectRefValue(ref)})
	}
	for _, use := range details.UsedBy {
		rows = append(rows, []string{"used_by:component", use.OwnerName, intString(use.OwnerOI), displayVersionString("", use.OwnerVersion), use.OwnerKind, intString(use.Seq), componentUseValue(use)})
	}
	for _, use := range details.UsedByFrames {
		rows = append(rows, []string{"used_by:page_frame", use.OwnerName, intString(use.OwnerOI), displayVersionString("", use.OwnerVersion), use.OwnerKind, intString(use.Seq), layoutFrameUseValue(use)})
	}
	for _, use := range details.MetadataValues {
		parts := []string{}
		if use.OwnerDXFElement != "" {
			parts = append(parts, "owner_dxf_element="+use.OwnerDXFElement)
		}
		if use.OwnerDXFReference != "" {
			parts = append(parts, "owner_dxf_reference="+use.OwnerDXFReference)
		}
		if use.ValueText != "" {
			parts = append(parts, "value="+use.ValueText)
		}
		if use.ValueVariable != nil {
			if refValue := objectRefValue(*use.ValueVariable); refValue != "" {
				parts = append(parts, "value_variable="+refValue)
			}
		}
		rows = append(rows, []string{"metadata_value", use.OwnerName, intString(use.OwnerOI), displayVersionString(use.OwnerDisplayVersion, use.OwnerVersion), use.OwnerKind, intString(use.Seq), strings.Join(parts, "; ")})
	}
	appendComponentRows(&rows, details.Components)
	return rows
}

func folderRows(folder exstream.FolderDetails) [][]string {
	var rows [][]string
	addProperty(&rows, "description", folder.Summary.Description)
	addProperty(&rows, "path", folder.Summary.Path)
	addProperty(&rows, "parent", folder.Summary.ParentOI)
	addProperty(&rows, "created", folder.Lifecycle.Created)
	addProperty(&rows, "last_edited", folder.Lifecycle.LastEdited)
	addProperty(&rows, "checkout_user", folder.Lifecycle.CheckoutUser)
	addProperty(&rows, "objects_allowed", folder.Access.ObjectsAllowed)
	addProperty(&rows, "project_manager", folder.Project.ProjectManager)
	rows = append(rows, []string{"contained_rows", "", "", "", "", "", intString(int64(folder.ContainedRows))})
	for _, child := range folder.Children {
		rows = append(rows, []string{"child_folder", child.Name, intString(child.OI), "", "", "", child.Path})
	}
	for _, count := range folder.ObjectCounts {
		rows = append(rows, []string{"contains:" + count.Kind, count.Table, "", "", "", "", intString(count.Count)})
	}
	for _, member := range folder.ContainedObjects {
		rows = append(rows, []string{"contained:" + member.Kind, member.Name, intString(member.OI), displayVersionString(member.DisplayVersion, member.Version), "", "", member.Table})
	}
	if folder.ContainedObjectsTruncated {
		addProperty(&rows, "contained_objects_truncated", boolString(true))
	}
	return rows
}

func pageRows(page exstream.PageDetails) [][]string {
	var rows [][]string
	addProperty(&rows, "description", page.Summary.Description)
	addProperty(&rows, "version_note", page.Lifecycle.VersionDescription)
	addProperty(&rows, "folder_path", page.Summary.FolderPath)
	if page.Summary.Folder != nil {
		rows = append(rows, []string{"ref:folder", page.Summary.Folder.Name, intString(page.Summary.Folder.OI), "", "", "", objectRefValue(*page.Summary.Folder)})
	}
	addProperty(&rows, "type", displayCodeLabel(page.Summary.TypeCode, page.Summary.Type))
	addProperty(&rows, "paper_type", refName(page.References.PaperType, page.Basic.PaperTypeOI))
	addProperty(&rows, "dynamic_paper_type", refName(page.References.PaperTypeVariable, page.Basic.PaperTypeVariableOI))
	addProperty(&rows, "page_template", refName(page.References.PageTemplate, page.Basic.PageTemplateOI))
	addProperty(&rows, "orientation", displayCodeLabel(page.Basic.OrientationCode, page.Basic.Orientation))
	addProperty(&rows, "duplex", displayCodeLabel(page.Basic.DuplexCode, page.Basic.Duplex))
	addProperty(&rows, "page_placement", displayCodeLabel(page.Basic.PagePlacementCode, page.Basic.PagePlacement))
	addProperty(&rows, "size", pageSize(page.Basic.WidthInches, page.Basic.HeightInches, page.Basic.SizeX, page.Basic.SizeY))
	addProperty(&rows, "flow_type", displayCodeLabel(page.Flow.FlowTypeCode, page.Flow.FlowType))
	addProperty(&rows, "flow_to_page", refName(page.References.FlowToPage, page.Flow.FlowToPageOI))
	for _, language := range page.Languages {
		rows = append(rows, []string{"language", language.Name, intString(language.OI), "", "", intString(language.ComponentCount), ""})
	}
	for _, frame := range page.Frames {
		rows = append(rows, []string{"frame", layoutFrameName(frame), "", "", "", intString(frame.Seq), layoutFrameValue(frame)})
	}
	appendComponentRowsWithType(&rows, page.Components, "page_component")
	for _, ref := range page.UsedAsFlowBy {
		rows = append(rows, []string{"used_as_flow_page_by", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range page.UsedByObjects {
		rows = append(rows, []string{"used_by:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, use := range page.UsedByDocs {
		rows = append(rows, []string{"used_by:document_page", use.DocumentName, intString(use.DocumentOI), displayVersionString(use.DisplayVersion, use.DocumentVersion), use.StatusLabel, intString(use.Seq), documentPageUseValue(use)})
	}
	addProperty(&rows, "interactive_interview", displayCodeLabel(page.Interactive.InterviewCode, page.Interactive.Interview))
	addProperty(&rows, "web_form", displayCodeLabel(page.Interactive.WebFormCode, page.Interactive.WebForm))
	addProperty(&rows, "live_caption", page.Interactive.LiveCaption)
	addProperty(&rows, "show_and_hide", displayCodeLabel(page.Interactive.LiveHideOptionCode, page.Interactive.LiveHideOption))
	addProperty(&rows, "accessibility_read", displayCodeLabel(page.Accessibility.ReadOptionCode, page.Accessibility.ReadOption))
	addProperty(&rows, "accessibility_read_order", page.Accessibility.ReadOrder)
	addProperty(&rows, "accessibility_language_control", displayCodeLabel(page.Accessibility.LanguageControlCode, page.Accessibility.LanguageControl))
	addProperty(&rows, "send_default_language", displayCodeLabel(page.Accessibility.SendDefaultCode, page.Accessibility.SendDefault))
	addProperty(&rows, "jurisdiction_use", displayCodeLabel(page.Accessibility.JurisdictionUseCode, page.Accessibility.JurisdictionUse))
	for _, ref := range pageObjectRefs(page.References) {
		rows = append(rows, []string{"ref:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, warning := range page.Warnings {
		rows = append(rows, []string{"warning", "unmapped_enum", "", "", "", "", warning})
	}
	return rows
}

func variableRows(variable exstream.VariableDetails) [][]string {
	var rows [][]string
	addProperty(&rows, "description", variable.Summary.Description)
	addProperty(&rows, "version_note", variable.Lifecycle.VersionDescription)
	addProperty(&rows, "folder_path", variable.Summary.FolderPath)
	if variable.Summary.Folder != nil {
		rows = append(rows, []string{"ref:folder", variable.Summary.Folder.Name, intString(variable.Summary.Folder.OI), "", "", "", objectRefValue(*variable.Summary.Folder)})
	}
	addProperty(&rows, "data_type", displayCodeLabel(variable.Type.ElementDataTypeCode, variable.Type.ElementDataType))
	addProperty(&rows, "multi_valued", displayCodeLabel(variable.Type.MultivaluedCode, ""))
	addProperty(&rows, "array_type", displayCodeLabel(variable.Type.ArrayTypeCode, variable.Type.ArrayType))
	addProperty(&rows, "array_max", variable.Type.ArrayMax)
	addProperty(&rows, "array_reset", displayCodeLabel(variable.Type.ArrayResetCode, variable.Type.ArrayReset))
	addProperty(&rows, "reset_name", variable.Type.ResetName)
	addProperty(&rows, "language_dependent", displayCodeLabel(variable.Type.LanguageDependentCode, variable.Type.LanguageDependent))
	addProperty(&rows, "format_type", displayCodeLabel(variable.Format.FormatTypeCode, variable.Format.FormatType))
	addProperty(&rows, "format", variable.Format.FormatString)
	addProperty(&rows, "display", variable.Format.DisplayString)
	addProperty(&rows, "format_digits", variable.Format.Digits)
	addProperty(&rows, "thousands_symbol", variable.Format.ThousandsSymbol)
	addProperty(&rows, "decimal_symbol", variable.Format.DecimalSymbol)
	addProperty(&rows, "zero_format", displayCodeLabel(variable.Format.ZeroFormatCode, variable.Format.ZeroFormat))
	addProperty(&rows, "zero_string", variable.Format.ZeroString)
	addProperty(&rows, "negative_format", displayCodeLabel(variable.Format.NegativeFormatCode, variable.Format.NegativeFormat))
	addProperty(&rows, "currency_position", variable.Format.CurrencyPositionCode)
	addProperty(&rows, "use_locale_symbol", displayCodeLabel(variable.Format.UseLocaleSymbolCode, variable.Format.UseLocaleSymbol))
	addProperty(&rows, "currency_after_number", displayCodeLabel(variable.Format.CurrencyAfterNumberCode, variable.Format.CurrencyAfterNumber))
	addProperty(&rows, "currency_after_negative", displayCodeLabel(variable.Format.CurrencyAfterNegativeCode, variable.Format.CurrencyAfterNegative))
	addProperty(&rows, "currency_in_parentheses", displayCodeLabel(variable.Format.CurrencyInParenthesesCode, variable.Format.CurrencyInParentheses))
	addProperty(&rows, "convert_yen", displayCodeLabel(variable.Format.ConvertYenCode, variable.Format.ConvertYen))
	addProperty(&rows, "use_legacy_behavior", displayCodeLabel(variable.Format.UseLegacyBehaviorCode, variable.Format.UseLegacyBehavior))
	addProperty(&rows, "can_set_system_variable", displayCodeLabel(variable.Type.CanSetSystemVariableCode, variable.Type.CanSetSystemVariable))
	addProperty(&rows, "language_layer_options", variable.Type.LanguageLayerOptions)
	addProperty(&rows, "cas_resource", displayCodeLabel(variable.Type.IsCASResourceCode, variable.Type.IsCASResource))
	addProperty(&rows, "calculation_method", displayCodeLabel(variable.Calculation.MethodCode, variable.Calculation.Method))
	addProperty(&rows, "compute_time", displayCodeLabel(variable.Calculation.ComputeTimeCode, variable.Calculation.ComputeTime))
	addProperty(&rows, "post_sort_compute_time", displayCodeLabel(variable.Calculation.PostSortCode, variable.Calculation.PostSort))
	addProperty(&rows, "compute_name", variable.Calculation.ComputeName)
	addProperty(&rows, "no_break", displayCodeLabel(variable.Calculation.NoBreakCode, variable.Calculation.NoBreak))
	addProperty(&rows, "late_compose", displayCodeLabel(variable.Calculation.ComposeLateCode, variable.Calculation.ComposeLate))
	addProperty(&rows, "trace_level", displayCodeLabel(variable.Calculation.TraceLevelCode, variable.Calculation.TraceLevel))
	addProperty(&rows, "watch_level", displayCodeLabel(variable.Calculation.WatchLevelCode, variable.Calculation.WatchLevel))
	addProperty(&rows, "validation_type", displayCodeLabel(variable.Validation.TypeCode, variable.Validation.Type))
	addProperty(&rows, "validation_action", displayCodeLabel(variable.Validation.ActionCode, variable.Validation.Action))
	addProperty(&rows, "validation_1", variable.Validation.Validate1)
	addProperty(&rows, "validation_2", variable.Validation.Validate2)
	addProperty(&rows, "validation_function", refNameValue(variable.Validation.FunctionName, variable.Validation.FunctionOI))
	addProperty(&rows, "auto_lookup", displayCodeLabel(variable.Lookup.AutoLookupCode, variable.Lookup.AutoLookup))
	addProperty(&rows, "lookup_type", displayCodeLabel(variable.Lookup.TypeCode, variable.Lookup.Type))
	addProperty(&rows, "lookup_action", displayCodeLabel(variable.Lookup.ActionCode, variable.Lookup.Action))
	addProperty(&rows, "interactive_interview", displayCodeLabel(variable.Interactive.InterviewCode, variable.Interactive.Interview))
	addProperty(&rows, "live_selection", displayCodeLabel(variable.Interactive.LiveSelectionCode, variable.Interactive.LiveSelection))
	addProperty(&rows, "selection_range", selectionRange(variable.Interactive.MinSelectionsAllowed, variable.Interactive.MaxSelectionsAllowed))
	addProperty(&rows, "live_caption", variable.Interactive.LiveCaption)
	addProperty(&rows, "default_entry_mask", variable.Interactive.DefaultEntryMask)
	addProperty(&rows, "exclude_data_sheet", displayCodeLabel(variable.Interactive.ExcludeDataSheetCode, variable.Interactive.ExcludeDataSheet))
	addProperty(&rows, "privacy_mask_all", displayCodeLabel(variable.Privacy.MaskAllCode, variable.Privacy.MaskAll))
	addProperty(&rows, "privacy_mask_char", displayCodeLabel(variable.Privacy.MaskCharCode, variable.Privacy.MaskChar))
	addProperty(&rows, "privacy_mask", variable.Privacy.MaskCode)
	addProperty(&rows, "import_type", displayCodeLabel(variable.Placeholder.ImportTypeCode, variable.Placeholder.ImportType))
	addProperty(&rows, "import_unique", displayCodeLabel(variable.Placeholder.ImportUniqueCode, variable.Placeholder.ImportUnique))
	addProperty(&rows, "import_has_vars", displayCodeLabel(variable.Placeholder.ImportHasVarsCode, variable.Placeholder.ImportHasVars))
	addProperty(&rows, "import_keep", displayCodeLabel(variable.Placeholder.ImportKeepCode, variable.Placeholder.ImportKeep))
	addProperty(&rows, "import_encoding_oi", variable.Placeholder.ImportEncodingOI)
	addProperty(&rows, "placeholder_file_oi", variable.Placeholder.PlaceholderFileOI)
	addProperty(&rows, "placeholder_prod_oi", variable.Placeholder.PlaceholderProdOI)
	addProperty(&rows, "placeholder_layout_file_oi", variable.Placeholder.PlaceholderLayoutFileOI)
	addProperty(&rows, "placeholder_io_time", variable.Placeholder.PlaceholderIOTimeCode)
	addProperty(&rows, "pdf_pages", variable.Placeholder.PDFPagesCode)
	addProperty(&rows, "pdf_page_number_variable_oi", variable.Placeholder.PDFPageNumberVariableOI)
	addProperty(&rows, "web_view_placeholder_type", variable.Placeholder.WebViewPlaceholderTypeCode)
	addProperty(&rows, "web_view_scope", variable.Placeholder.WebViewScopeCode)
	addProperty(&rows, "dont_convert_html", displayCodeLabel(variable.Placeholder.DontConvertHTMLCode, variable.Placeholder.DontConvertHTML))
	addProperty(&rows, "formula", variable.Calculation.FormulaText)
	for _, item := range variable.Defaults {
		rows = append(rows, []string{"default_value", "", item.LanguageOI, "", "", intString(item.Seq), variableDefaultValue(item)})
	}
	if variable.Lookup.KeyVariableOI != "" {
		rows = append(rows, []string{"lookup_key_variable", "", variable.Lookup.KeyVariableOI, "", "", "", ""})
	}
	if variable.Lookup.OutputVariableOI != "" {
		rows = append(rows, []string{"lookup_output_variable", "", variable.Lookup.OutputVariableOI, "", "", "", ""})
	}
	for _, item := range variable.Lookup.Rows {
		rows = append(rows, []string{"lookup_row", "", item.LanguageOI, "", "", intString(item.Seq), variableLookupRowValue(item)})
	}
	for _, warning := range variable.Warnings {
		rows = append(rows, []string{"warning", "unmapped_enum", "", "", "", "", warning})
	}
	for _, ref := range variable.Dependencies.Variables {
		rows = append(rows, []string{"depends_on:variable", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range variable.Dependencies.Functions {
		rows = append(rows, []string{"depends_on:function", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range variable.WhereUsed.Applications {
		rows = append(rows, []string{"used_by:application", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range variable.WhereUsed.DataFiles {
		rows = append(rows, []string{"used_by:data_file", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, use := range variable.WhereUsed.DataFileLayouts {
		rows = append(rows, []string{"used_by:data_file_layout", use.DataFileName, intString(use.DataFileOI), displayVersionString(use.DisplayVersion, use.DataFileVersion), use.StatusLabel, intString(use.Seq), variableDataFileLayoutUseValue(use)})
	}
	for _, ref := range variable.WhereUsed.Objects {
		rows = append(rows, []string{"used_by:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, use := range variable.WhereUsed.Components {
		rows = append(rows, []string{"used_by:component", use.OwnerName, intString(use.OwnerOI), displayVersionString("", use.OwnerVersion), use.OwnerKind, intString(use.Seq), variableComponentUseValue(use)})
	}
	return rows
}

func dataFileRows(dataFile exstream.DataFileDetails) [][]string {
	var rows [][]string
	addProperty(&rows, "description", dataFile.Summary.Description)
	addProperty(&rows, "version_note", dataFile.Lifecycle.VersionDescription)
	addProperty(&rows, "folder_path", dataFile.Summary.FolderPath)
	if dataFile.Summary.Folder != nil {
		rows = append(rows, []string{"ref:folder", dataFile.Summary.Folder.Name, intString(dataFile.Summary.Folder.OI), "", "", "", objectRefValue(*dataFile.Summary.Folder)})
	}
	addProperty(&rows, "type", displayCodeLabel(dataFile.Summary.TypeCode, dataFile.Summary.Type))
	addProperty(&rows, "file_format", displayCodeLabel(dataFile.Basic.FileFormatCode, dataFile.Basic.FileFormat))
	addProperty(&rows, "data_mapping_method", displayCodeLabel(dataFile.Basic.DataMappingMethodCode, dataFile.Basic.DataMappingMethod))
	addProperty(&rows, "data_mapping_source", dataFile.Basic.DataMappingSource)
	addProperty(&rows, "delimiter", dataFile.Basic.Delimiter)
	addProperty(&rows, "character_set", displayCodeLabel(dataFile.Advanced.CharacterSetCode, dataFile.Advanced.CharacterSet))
	addProperty(&rows, "byte_order", displayCodeLabel(dataFile.Advanced.ByteOrderCode, dataFile.Advanced.ByteOrder))
	addProperty(&rows, "io_time", displayCodeLabel(dataFile.Advanced.IOTimeCode, dataFile.Advanced.IOTime))
	addProperty(&rows, "record_type", displayCodeLabel(dataFile.Advanced.RecordTypeCode, dataFile.Advanced.RecordType))
	addProperty(&rows, "fixed_record_length", dataFile.Advanced.FixedRecordLength)
	addProperty(&rows, "limit_data_mapping_records", dataFile.Advanced.LimitDataMappingRecords)
	addProperty(&rows, "rule_runtime", displayCodeLabel(dataFile.Advanced.RuleRuntimeCode, dataFile.Advanced.RuleRuntime))
	addProperty(&rows, "rule_text", dataFile.Advanced.RuleText)
	addProperty(&rows, "placeholder_variable", displayCodeLabel(dataFile.Interactive.PlaceholderOI, dataFile.Interactive.PlaceholderName))
	addProperty(&rows, "content_use", displayCodeLabel(dataFile.Interactive.ContentUseCode, dataFile.Interactive.ContentUse))
	if dataFile.Basic.KeyVariable.OI != 0 {
		rows = append(rows, []string{"key_variable", dataFile.Basic.KeyVariable.Name, intString(dataFile.Basic.KeyVariable.OI), displayVersionString(dataFile.Basic.KeyVariable.DisplayVersion, dataFile.Basic.KeyVariable.Version), dataFile.Basic.KeyVariable.StatusLabel, "", ""})
	}
	if dataFile.Advanced.Rule.OI != 0 {
		rows = append(rows, []string{"rule", dataFile.Advanced.Rule.Name, intString(dataFile.Advanced.Rule.OI), displayVersionString(dataFile.Advanced.Rule.DisplayVersion, dataFile.Advanced.Rule.Version), dataFile.Advanced.Rule.StatusLabel, "", ""})
	}
	for _, warning := range dataFile.Warnings {
		rows = append(rows, []string{"warning", "unmapped_enum", "", "", "", "", warning})
	}
	for _, ref := range dataFile.WhereUsed.Applications {
		rows = append(rows, []string{"used_by:application", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range dataFile.WhereUsed.Objects {
		rows = append(rows, []string{"used_by:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	rows = append(rows, []string{"layout", dataFile.Layout.Kind, "", "", "", intString(int64(dataFile.Layout.ItemCount)), boolString(dataFile.Layout.Truncated)})
	if dataFile.Layout.Offset != 0 || dataFile.Layout.NextOffset != 0 {
		rows = append(rows, []string{"layout:page", "offset", "", "", "", intString(int64(dataFile.Layout.Offset)), layoutPageValue(dataFile.Layout)})
	}
	for _, record := range dataFile.Layout.Records {
		rows = append(rows, []string{"layout:record", record.Indicator, "", "", "", intString(record.RecordNum), recordValue(record)})
	}
	for _, item := range dataFile.Layout.Items {
		name := item.Name
		if name == "" {
			name = item.VariableName
		}
		rows = append(rows, []string{"layout:" + item.NodeType, name, item.VariableOI, "", "", intString(item.RecordNum), layoutValue(item)})
	}
	return rows
}

func layoutPageValue(layout exstream.DataFileLayout) string {
	if layout.NextOffset == 0 {
		return "complete"
	}
	return "next_offset=" + intString(int64(layout.NextOffset))
}

func outputQueueRows(queue exstream.OutputQueueDetails) [][]string {
	var rows [][]string
	addProperty(&rows, "description", queue.Summary.Description)
	addProperty(&rows, "version_note", queue.Lifecycle.VersionDescription)
	addProperty(&rows, "folder_path", queue.Summary.FolderPath)
	if queue.Summary.Folder != nil {
		rows = append(rows, []string{"ref:folder", queue.Summary.Folder.Name, intString(queue.Summary.Folder.OI), "", "", "", objectRefValue(*queue.Summary.Folder)})
	}
	addProperty(&rows, "use", displayCodeLabel(queue.Basic.UseCode, queue.Basic.Use))
	addProperty(&rows, "test_file", queue.Basic.TestFile)
	addProperty(&rows, "production_file", queue.Basic.ProductionFile)
	addProperty(&rows, "do_not_create_print", displayCodeLabel(queue.Basic.DoNotCreatePrintCode, queue.Basic.DoNotCreatePrint))
	addProperty(&rows, "jogging", displayCodeLabel(queue.Basic.JoggingCode, queue.Basic.Jogging))
	addProperty(&rows, "dynamic_size_kb", queue.Basic.DynamicSizeKB)
	addProperty(&rows, "rule_text", queue.Basic.RuleText)
	addProperty(&rows, "break_pages", queue.Breaks.Pages)
	addProperty(&rows, "break_documents", queue.Breaks.Documents)
	addProperty(&rows, "break_customers", displayCodeLabel(queue.Breaks.SplitAfterEventCode, queue.Breaks.SplitAfterEvent))
	addProperty(&rows, "split_after_event", displayCodeLabel(queue.Breaks.SplitAfterEventCode, queue.Breaks.SplitAfterEvent))
	addProperty(&rows, "can_split_customers", displayCodeLabel(queue.Breaks.CanSplitCustomersCode, queue.Breaks.CanSplitCustomers))
	addProperty(&rows, "customer_file_method", displayCodeLabel(queue.Breaks.CustomerFileMethodCode, queue.Breaks.CustomerFileMethod))
	addProperty(&rows, "break_rule_text", queue.Breaks.BreakRuleText)
	addProperty(&rows, "report_test_file", queue.Reports.TestFile)
	addProperty(&rows, "report_production_file", queue.Reports.ProductionFile)
	addProperty(&rows, "report_break_method", displayCodeLabel(queue.Reports.BreakMethodCode, queue.Reports.BreakMethod))
	addProperty(&rows, "report_dynamic_size_kb", queue.Reports.DynamicSizeKB)
	addProperty(&rows, "page_sorting", displayCodeLabel(queue.SortingBundling.PageSortingCode, queue.SortingBundling.PageSorting))
	addProperty(&rows, "sort_output", displayCodeLabel(queue.SortingBundling.SortOutputCode, queue.SortingBundling.SortOutput))
	addProperty(&rows, "multiple_up_method", displayCodeLabel(queue.MultipleUp.MethodCode, queue.MultipleUp.Method))
	addProperty(&rows, "page_creep", queue.MultipleUp.PageCreep)
	addProperty(&rows, "sequentially_reorder", displayCodeLabel(queue.MultipleUp.SequentiallyReorderCode, queue.MultipleUp.SequentiallyReorder))
	addProperty(&rows, "use_customer_break_as_mup_group", displayCodeLabel(queue.MultipleUp.UseCustomerBreakAsGroupCode, queue.MultipleUp.UseCustomerBreakAsGroup))
	addObjectRef := func(kind string, ref *exstream.ObjectRef) {
		if ref != nil && ref.OI != 0 {
			rows = append(rows, []string{kind, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
		}
	}
	addObjectRef("output", queue.References.Output)
	addObjectRef("rule", queue.References.Rule)
	for _, ref := range queue.Inserters {
		addObjectRef("inserter", &ref)
	}
	for _, ref := range queue.Banners {
		addObjectRef("banner_page", &ref)
	}
	addObjectRef("break_rule", queue.References.BreakRule)
	addObjectRef("filename_variable", queue.References.FilenameVariable)
	addObjectRef("record_prefix_variable", queue.References.RecordPrefixVariable)
	addObjectRef("variable_change", queue.References.VariableChange)
	addObjectRef("report_file", queue.References.ReportFile)
	addObjectRef("report_filename_variable", queue.References.ReportFilenameVariable)
	addObjectRef("sort_file", queue.References.SortFile)
	addObjectRef("delivery_to_variable", queue.References.DeliveryToVariable)
	addObjectRef("delivery_from_variable", queue.References.DeliveryFromVariable)
	addObjectRef("delivery_subject_variable", queue.References.DeliverySubjectVariable)
	addObjectRef("delivery_cc_variable", queue.References.DeliveryCCVariable)
	addObjectRef("delivery_bcc_variable", queue.References.DeliveryBCCVariable)
	addObjectRef("delivery_attachment_variable", queue.References.DeliveryAttachmentVariable)
	for _, ref := range queue.Messages {
		addObjectRef("message", &ref)
	}
	for _, ref := range queue.WhereUsed.Applications {
		rows = append(rows, []string{"used_by:application", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range queue.WhereUsed.SearchKeyApplications {
		rows = append(rows, []string{"used_by:application_search_key", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", objectRefValue(ref)})
	}
	for _, warning := range queue.Warnings {
		rows = append(rows, []string{"warning", "unmapped_enum", "", "", "", "", warning})
	}
	return rows
}
func decodedContentPayloadValue(payload exstream.OwnedContentPayloadDecode) string {
	// Table output is a compact human-readable summary, not an escaped or
	// machine-parseable contract. Consumers that need stable fields use JSON.
	parts := appendDecodedContentTableValues(nil,
		"language_oi", intString(payload.LanguageOI),
		"bytes", intString(payload.PayloadBytes),
	)
	parts = appendDecodedContentTextRows(parts, payload)
	parts = appendDecodedContentLayoutRows(parts, payload)
	parts = appendDecodedContentBinaryRows(parts, payload)
	parts = appendDecodedContentButtonRows(parts, payload)
	parts = appendDecodedContentLiveRows(parts, payload)
	parts = appendDecodedContentVariableRows(parts, payload)
	embeddedObjects := make([]string, 0)
	parts = appendDecodedContentTextComponentRows(parts, payload, &embeddedObjects)
	memberEmbeddedObjects, memberFonts := decodedContentMemberRows(payload)
	embeddedObjects = append(embeddedObjects, memberEmbeddedObjects...)
	if len(embeddedObjects) > 0 {
		parts = append(parts, "embedded_objects="+strings.Join(embeddedObjects, ";"))
	}
	if len(memberFonts) > 0 {
		parts = append(parts, "member_fonts="+strings.Join(memberFonts, ";"))
	}
	parts = appendDecodedContentTableRows(parts, payload)
	if payload.Reason != "" {
		parts = appendDecodedContentTableValues(parts, "reason", payload.Reason)
	}
	return strings.Join(parts, " ")
}

func appendDecodedContentTextRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	appendIf(payload.Format != "", "format", payload.Format)
	appendIf(payload.Encoding != "", "encoding", payload.Encoding)
	appendIf(payload.Header != "", "header", payload.Header)
	appendIf(reportedString(payload.Text) != "", "text", strconv.Quote(reportedString(payload.Text)))
	appendIf(payload.TextRuns.Status != "", "text_runs_status", payload.TextRuns.Status)
	runValues := reportedSlice(payload.TextRuns)
	runs := make([]string, 0, len(runValues))
	for _, run := range runValues {
		runs = append(runs, decodedContentTextRunValue(run))
	}
	if len(runs) > 0 {
		parts = append(parts, "text_runs="+strings.Join(runs, ","))
	}
	appendIf(payload.TextRuns.Reason != "", "text_runs_reason", payload.TextRuns.Reason)
	parts = appendDecodedColumnBreaks(parts, payload.ColumnBreaks.Status, payload.ColumnBreaks.Reason, reportedSlice(payload.ColumnBreaks))
	appendIf(payload.BodyRulesStatus != "", "body_rules_status", payload.BodyRulesStatus)
	if len(payload.BodyRuleOIs) > 0 {
		ois := make([]string, 0, len(payload.BodyRuleOIs))
		for _, oi := range payload.BodyRuleOIs {
			ois = append(ois, intString(oi))
		}
		parts = append(parts, "body_rule_ois="+strings.Join(ois, ","))
	}
	appendIf(payload.BodyRulesReason != "", "body_rules_reason", payload.BodyRulesReason)
	appendIf(payload.BasicLinks.Status != "", "basic_links_status", payload.BasicLinks.Status)
	linkValues := reportedSlice(payload.BasicLinks)
	links := make([]string, 0, len(linkValues))
	for _, link := range linkValues {
		links = append(links, link.LinkType+":"+strconv.Quote(link.ExternalDestination)+":new_window="+strconv.FormatBool(link.NewWindow))
	}
	if len(links) > 0 {
		parts = append(parts, "basic_links="+strings.Join(links, ","))
	}
	appendIf(payload.BasicLinks.Reason != "", "basic_links_reason", payload.BasicLinks.Reason)
	return parts
}

func reportedString(value exstream.Reported[string]) string {
	if value.Value == nil {
		return ""
	}
	return *value.Value
}

func reportedSlice[T any](value exstream.Reported[[]T]) []T {
	if value.Value == nil {
		return nil
	}
	return *value.Value
}

func appendDecodedContentLayoutRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	if payload.Flow != nil {
		parts = appendDecodedContentTableValues(parts,
			"flow", intString(payload.Flow.Width)+"x"+intString(payload.Flow.Height),
			"margins", intString(payload.Flow.MarginTop)+","+intString(payload.Flow.MarginRight)+","+intString(payload.Flow.MarginBottom)+","+intString(payload.Flow.MarginLeft),
		)
	}
	if payload.Tabs != nil {
		parts = appendDecodedContentTableValues(parts,
			"literal_tabs", strconv.Itoa(payload.Tabs.LiteralCount),
			"tab_rulers", payload.Tabs.RulerStatus,
		)
		rulers := make([]string, 0, len(payload.Tabs.Rulers))
		for _, ruler := range payload.Tabs.Rulers {
			rulers = append(rulers, strconv.FormatInt(ruler.Index, 10)+":"+strconv.FormatInt(ruler.DefaultTab, 10)+ruler.Unit)
		}
		if len(rulers) > 0 {
			parts = append(parts, "tab_defaults="+strings.Join(rulers, ","))
		}
	}
	return parts
}

func appendDecodedContentBinaryRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	appendIf(payload.Binary.Status != "", "binary_status", payload.Binary.Status)
	if payload.Binary.Value != nil {
		binary := payload.Binary.Value
		parts = appendDecodedContentTableValues(parts,
			"binary_media_type", binary.MediaType,
			"binary_bytes", intString(binary.Bytes),
			"binary_sha256", binary.SHA256,
			"binary_dimensions", intString(binary.Width)+"x"+intString(binary.Height),
			"binary_bits_per_sample", intString(binary.BitsPerSample),
			"binary_components", intString(binary.Components),
			"binary_jpeg_process", binary.JPEGProcess,
		)
		if binary.DensityUnit != "" {
			parts = append(parts, "binary_density="+intString(binary.DensityX)+"x"+intString(binary.DensityY)+binary.DensityUnit)
		}
	}
	appendIf(payload.Binary.Reason != "", "binary_reason", payload.Binary.Reason)
	return parts
}

func appendDecodedContentButtonRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	if payload.Button.Value != nil {
		button := payload.Button.Value
		parts = appendDecodedContentTableValues(parts,
			"button_type", button.ButtonType,
			"button_configuration_status", button.ConfigurationStatus,
			"button_font_props_status", button.FontProps.Status,
		)
		if button.ConfigurationReason != "" {
			parts = append(parts, "button_configuration_reason="+button.ConfigurationReason)
		}
		if button.FontProps.Value != nil {
			parts = append(parts, "button_font_oi="+intString(button.FontProps.Value.FontOI))
		}
		if button.FontProps.Reason != "" {
			parts = append(parts, "button_font_props_reason="+button.FontProps.Reason)
		}
	}
	return parts
}

func appendDecodedContentLiveRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	appendIf(payload.Live.Status != "", "live_status", payload.Live.Status)
	appendIf(payload.Live.Reason != "", "live_reason", payload.Live.Reason)
	if payload.Live.Value != nil {
		live := payload.Live.Value
		parts = appendDecodedContentTableValues(parts,
			"live_configuration_status", live.ConfigurationStatus,
			"live_selection_prompt_type", live.SelectionPromptType,
			"live_text_field_minimum_width", intString(live.TextFieldMinimumWidth),
		)
		if live.FormatChangeAllowed != nil {
			parts = append(parts, "live_can_change_format="+strconv.FormatBool(*live.FormatChangeAllowed))
		}
		if live.CanDoObjectProperties != nil {
			parts = append(parts, "live_can_do_object_properties="+intString(*live.CanDoObjectProperties))
		}
		if live.TypingAllowed != nil {
			parts = append(parts, "live_can_type="+strconv.FormatBool(*live.TypingAllowed))
		}
		if live.TextFieldType != nil {
			parts = append(parts, "live_text_field_type="+*live.TextFieldType)
		}
	}
	return parts
}

func appendDecodedContentVariableRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	appendIf(payload.VariableUses.Status != "", "variable_uses_status", payload.VariableUses.Status)
	appendIf(payload.VariableUses.Reason != "", "variable_uses_reason", payload.VariableUses.Reason)
	uses := reportedSlice(payload.VariableUses)
	if len(uses) > 0 {
		variableOIs := make([]string, 0, len(uses))
		for _, use := range uses {
			variableOIs = append(variableOIs, intString(use.VariableOI))
		}
		parts = appendDecodedContentTableValues(parts,
			"variable_uses", strconv.Itoa(len(uses)),
			"variable_use_ois", strings.Join(variableOIs, ","),
		)
	}
	return parts
}

func appendDecodedContentTextComponentRows(parts []string, payload exstream.OwnedContentPayloadDecode, embeddedObjects *[]string) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	if payload.TextComponent != nil {
		parts = append(parts, "text_flow="+intString(payload.TextComponent.Flow.Width)+"x"+intString(payload.TextComponent.Flow.Height))
		appendIf(payload.TextComponent.BodyStatus != "", "body_status", payload.TextComponent.BodyStatus)
		runs := make([]string, 0, len(payload.TextComponent.BodyRuns))
		for _, run := range payload.TextComponent.BodyRuns {
			runs = append(runs, decodedContentTextRunValue(run))
		}
		if len(runs) > 0 {
			parts = append(parts, "body_runs="+strings.Join(runs, ","))
		}
		appendIf(payload.TextComponent.BodyReason != "", "body_reason", payload.TextComponent.BodyReason)
		parts = appendDecodedColumnBreaks(parts, payload.TextComponent.ColumnBreaks.Status, payload.TextComponent.ColumnBreaks.Reason, reportedSlice(payload.TextComponent.ColumnBreaks))
		appendIf(payload.TextComponent.FontRefsStatus != "", "font_refs_status", payload.TextComponent.FontRefsStatus)
		appendIf(payload.TextComponent.FontRefsReason != "", "font_refs_reason", payload.TextComponent.FontRefsReason)
		appendIf(payload.TextComponent.InlineColorsStatus != "", "inline_colors_status", payload.TextComponent.InlineColorsStatus)
		appendIf(payload.TextComponent.InlineColorsReason != "", "inline_colors_reason", payload.TextComponent.InlineColorsReason)
		appendIf(payload.TextComponent.ComponentRulesStatus != "", "usage_rules_status", payload.TextComponent.ComponentRulesStatus)
		if len(payload.TextComponent.ComponentRuleOIs) > 0 {
			ruleOIs := make([]string, 0, len(payload.TextComponent.ComponentRuleOIs))
			for _, oi := range payload.TextComponent.ComponentRuleOIs {
				ruleOIs = append(ruleOIs, intString(oi))
			}
			parts = append(parts, "usage_rule_ois="+strings.Join(ruleOIs, ","))
		}
		appendIf(payload.TextComponent.ComponentRulesReason != "", "usage_rules_reason", payload.TextComponent.ComponentRulesReason)
		appendIf(payload.TextComponent.VariableUses.Status != "", "variable_uses_status", payload.TextComponent.VariableUses.Status)
		usesValue := reportedSlice(payload.TextComponent.VariableUses)
		uses := make([]string, 0, len(usesValue))
		for _, use := range usesValue {
			uses = append(uses, intString(use.VariableOI)+":"+strconv.Quote(use.DisplayString))
		}
		if len(uses) > 0 {
			parts = append(parts, "variable_uses="+strings.Join(uses, ","))
		}
		appendIf(payload.TextComponent.VariableUses.Reason != "", "variable_uses_reason", payload.TextComponent.VariableUses.Reason)
		appendIf(payload.TextComponent.CrossReferences.Status != "", "cross_references_status", payload.TextComponent.CrossReferences.Status)
		crossReferenceValues := reportedSlice(payload.TextComponent.CrossReferences)
		crossReferences := make([]string, 0, len(crossReferenceValues))
		for _, crossReference := range crossReferenceValues {
			crossReferences = append(crossReferences, intString(crossReference.VariableOI)+":"+crossReference.Populate)
		}
		if len(crossReferences) > 0 {
			parts = append(parts, "cross_references="+strings.Join(crossReferences, ","))
		}
		appendIf(payload.TextComponent.CrossReferences.Reason != "", "cross_references_reason", payload.TextComponent.CrossReferences.Reason)
		for _, embedded := range payload.TextComponent.EmbeddedObjects {
			*embeddedObjects = append(*embeddedObjects,
				"text:"+embedded.DXFElement+":"+intString(embedded.RefID)+"@"+
					strconv.FormatInt(embedded.LowerLeftX, 10)+","+strconv.FormatInt(embedded.LowerLeftY, 10)+"+"+
					intString(embedded.Width)+"x"+intString(embedded.Height)+embedded.Unit+":"+
					embedded.EmbedAnchor+"/"+embedded.EmbedMethod,
			)
		}
	}
	return parts
}

func decodedContentMemberRows(payload exstream.OwnedContentPayloadDecode) (embeddedObjects, memberFonts []string) {
	embeddedObjects = make([]string, 0)
	memberFonts = make([]string, 0)
	for _, member := range payload.Members {
		if member.TextComponent != nil && member.TextComponent.FontRefsStatus != "" {
			fonts := make([]string, 0, len(member.TextComponent.BodyRuns))
			for _, run := range member.TextComponent.BodyRuns {
				if run.FontOI != 0 {
					fonts = append(fonts, decodedContentTextRunFontValue(run))
				}
			}
			value := "member=" + intString(member.RefID) + ":" + member.TextComponent.FontRefsStatus
			if len(fonts) > 0 {
				value += "[" + strings.Join(fonts, ",") + "]"
			}
			if member.TextComponent.FontRefsReason != "" {
				value += ":" + strconv.Quote(member.TextComponent.FontRefsReason)
			}
			memberFonts = append(memberFonts, value)
		}
		for _, embedded := range member.EmbeddedObjects {
			embeddedObjects = append(embeddedObjects,
				"member="+intString(member.RefID)+":"+embedded.DXFElement+":"+intString(embedded.RefID)+"@"+
					strconv.FormatInt(embedded.LowerLeftX, 10)+","+strconv.FormatInt(embedded.LowerLeftY, 10)+"+"+
					intString(embedded.Width)+"x"+intString(embedded.Height)+embedded.Unit,
			)
		}
	}
	return embeddedObjects, memberFonts
}

func appendDecodedContentTableRows(parts []string, payload exstream.OwnedContentPayloadDecode) []string {
	appendIf := func(include bool, label, value string) {
		if include {
			parts = appendDecodedContentTableValues(parts, label, value)
		}
	}
	if payload.Table.Value != nil {
		table := payload.Table.Value
		appendIf(table.Settings.Status != "", "table_settings", table.Settings.Status)
		if settings := table.Settings.Value; settings != nil {
			parts = append(parts,
				"table_settings_values="+
					"type:"+intString(settings.TableType)+
					",frame:"+intString(settings.FrameStyle)+
					",frame_extent:"+intString(settings.FrameStyleExtent)+
					",alternate_fill:"+intString(settings.AlternateFill)+
					",remove_empty_rows:"+intString(settings.RemoveEmptyRows),
			)
		}
		columns := make([]string, 0, len(table.Columns))
		columnBorders := make([]string, 0, len(table.Columns))
		for _, column := range table.Columns {
			columns = append(columns, intString(column.Number)+":"+intString(column.Width)+column.Unit)
			if column.LeftBorder != nil || column.RightBorder != nil {
				columnBorders = append(columnBorders,
					intString(column.Number)+":left="+decodedContentTableBorderValue(column.LeftBorder)+
						",right="+decodedContentTableBorderValue(column.RightBorder),
				)
			}
		}
		parts = appendDecodedContentTableValues(parts,
			"table_columns", strings.Join(columns, ","),
			"table_rows", table.Rows.Status,
			"table_cells", table.Cells.Status,
			"table_body", table.BodyStatus,
		)
		if len(columnBorders) > 0 {
			parts = append(parts, "table_column_borders="+strings.Join(columnBorders, ";"))
		}
		rowsValue := reportedSlice(table.Rows)
		rows := make([]string, 0, len(rowsValue))
		rowBorders := make([]string, 0, len(rowsValue))
		for _, row := range rowsValue {
			rows = append(rows, intString(row.Number)+":"+intString(row.Height)+row.Unit)
			if row.TopBorder != nil || row.BottomBorder != nil {
				rowBorders = append(rowBorders,
					intString(row.Number)+":top="+decodedContentTableBorderValue(row.TopBorder)+
						",bottom="+decodedContentTableBorderValue(row.BottomBorder),
				)
			}
		}
		if len(rows) > 0 {
			parts = append(parts, "table_row_heights="+strings.Join(rows, ","))
		}
		if len(rowBorders) > 0 {
			parts = append(parts, "table_row_borders="+strings.Join(rowBorders, ";"))
		}
		cellsValue := reportedSlice(table.Cells)
		cells := make([]string, 0, len(cellsValue))
		cellOrder := make([]string, 0, len(cellsValue))
		cellBorders := make([]string, 0, len(cellsValue))
		for _, cell := range cellsValue {
			cells = append(cells,
				"c"+intString(cell.Column)+"r"+intString(cell.Row)+":"+
					intString(cell.Width)+"x"+intString(cell.Height)+"+"+
					intString(cell.MarginTop)+","+intString(cell.MarginRight)+","+
					intString(cell.MarginBottom)+","+intString(cell.MarginLeft)+cell.Unit,
			)
			cellOrder = append(cellOrder,
				"o"+intString(cell.StreamOrdinal)+":c"+intString(cell.Column)+"r"+intString(cell.Row)+
					"+"+intString(cell.ColumnSpan)+"x"+intString(cell.RowSpan),
			)
			if cell.Border.Value != nil {
				border := cell.Border.Value
				value := "o" + intString(cell.StreamOrdinal) +
					":c" + intString(cell.Column) + "r" + intString(cell.Row) +
					":frame=" + strconv.FormatInt(border.FrameStyle, 10) +
					",line=" + strconv.FormatInt(border.LineType, 10) +
					",width=" + strconv.FormatInt(border.Width, 10) + border.Unit
				if border.Color != nil {
					value += ",color=" + decodedContentColorValue(*border.Color)
				}
				cellBorders = append(cellBorders, value)
			}
		}
		if len(cells) > 0 {
			parts = append(parts, "table_cell_boxes="+strings.Join(cells, ","))
			parts = append(parts, "table_cell_order="+strings.Join(cellOrder, ","))
		}
		if len(cellBorders) > 0 {
			parts = append(parts, "table_cell_borders="+strings.Join(cellBorders, ";"))
		}
		cellBodies := make([]string, 0, len(cellsValue))
		for _, cell := range cellsValue {
			value := "c" + intString(cell.Column) + "r" + intString(cell.Row) + "=" + cell.BodyStatus
			runs := make([]string, 0, len(cell.BodyRuns))
			for _, run := range cell.BodyRuns {
				runs = append(runs, decodedContentTextRunValue(run))
			}
			if len(runs) > 0 {
				value += "[" + strings.Join(runs, ",") + "]"
			}
			columnBreaks := appendDecodedColumnBreaks(nil, cell.ColumnBreaks.Status, cell.ColumnBreaks.Reason, reportedSlice(cell.ColumnBreaks))
			if len(columnBreaks) > 0 {
				value += "{" + strings.Join(columnBreaks, ",") + "}"
			}
			cellBodies = append(cellBodies, value)
		}
		if len(cellBodies) > 0 {
			parts = append(parts, "table_cell_bodies="+strings.Join(cellBodies, ";"))
		}
	}
	return parts
}

func decodedContentTableBorderValue(border *exstream.DecodedContentTableBorder) string {
	if border == nil {
		return "absent"
	}
	return "style=" + strconv.FormatInt(border.Style, 10) +
		",width=" + strconv.FormatInt(border.Width, 10) + border.Unit +
		",color=" + decodedContentColorValue(border.Color)
}

func appendDecodedContentTableValues(parts []string, labelValues ...string) []string {
	for index := 0; index < len(labelValues); index += 2 {
		parts = append(parts, labelValues[index]+"="+labelValues[index+1])
	}
	return parts
}

func decodedContentTextRunValue(run exstream.DecodedContentTextRun) string {
	value := run.Kind + ":" + strconv.Quote(run.StoredText)
	if run.VariableOI != 0 {
		value += "@" + intString(run.VariableOI)
	}
	if run.FontOI != 0 {
		value += "{font=" + decodedContentTextRunFontValue(run) + "}"
	}
	if run.Color != nil {
		value += "{color=" + decodedContentColorValue(*run.Color) + "}"
	}
	return value
}

func decodedContentColorValue(color exstream.DecodedContentColor) string {
	switch {
	case color.Kind == "default":
		return "default"
	case color.Kind == "named-color":
		return "named-color@" + intString(color.NamedColorOI)
	case color.Kind == "rgb" && color.RGB != nil:
		return "rgb(" + strconv.FormatInt(color.RGB.Red, 10) + "," +
			strconv.FormatInt(color.RGB.Green, 10) + "," +
			strconv.FormatInt(color.RGB.Blue, 10) + ")"
	default:
		return color.Kind
	}
}

func appendDecodedColumnBreaks(parts []string, status, reason string, breaks []exstream.DecodedContentColumnBreak) []string {
	if status != "" {
		parts = append(parts, "column_breaks_status="+status)
	}
	values := make([]string, 0, len(breaks))
	for _, columnBreak := range breaks {
		values = append(values, "after_run="+strconv.Itoa(columnBreak.AfterRunIndex)+"@"+intString(columnBreak.PayloadOffset))
	}
	if len(values) > 0 {
		parts = append(parts, "column_breaks="+strings.Join(values, ","))
	}
	if reason != "" {
		parts = append(parts, "column_breaks_reason="+reason)
	}
	return parts
}

// decodedContentTextRunFontValue renders the font a run is drawn in. The last
// segment is the run's own decoration, from its style flags, because that is
// what the run renders with; the FONT row's UNDERLINE and STRIKETHRU columns are
// a designer-side default and stay on the Font object's own description, where
// they are what they say they are.
func decodedContentTextRunFontValue(run exstream.DecodedContentTextRun) string {
	value := intString(run.FontOI)
	if run.Font != nil {
		decoration := run.Decoration
		if decoration == "" {
			decoration = "none"
		}
		value += ":" + run.Font.Family + "/" + run.Font.PointSizePT + "/" +
			run.Font.FontStyle + "/" + intString(run.Font.FontWeight) + "/" + decoration
	}
	return value
}

func styleUseName(use exstream.StyleUse) string {
	if use.Style != nil {
		return use.Style.Name
	}
	return ""
}

func styleUseOI(use exstream.StyleUse) string {
	if use.Style != nil {
		return intString(use.Style.OI)
	}
	return ""
}

func styleUseValue(use exstream.StyleUse) string {
	parts := []string{}
	if use.Font != nil {
		parts = append(parts, "font="+objectRefValue(*use.Font))
	}
	if use.BulletFont != nil {
		parts = append(parts, "bullet_font="+objectRefValue(*use.BulletFont))
	}
	for _, value := range []struct{ name, value string }{
		{"color", use.Color}, {"color_type", use.ColorType}, {"internal_style", use.InternalStyle},
		{"internal_tracking", use.InternalTracking}, {"bullet_color", use.BulletColor},
		{"bullet_color_type", use.BulletColorType}, {"underline_weight", use.UnderlineWeight},
		{"underline_position", use.UnderlinePosition},
	} {
		if value.value != "" {
			parts = append(parts, value.name+"="+value.value)
		}
	}
	if use.Superscript {
		parts = append(parts, "superscript=yes")
	}
	if use.Subscript {
		parts = append(parts, "subscript=yes")
	}
	if use.StyleBlobBytes > 0 {
		parts = append(parts, "style_blob_bytes="+intString(use.StyleBlobBytes))
	}
	return strings.Join(parts, "; ")
}

func fontFaceSizeValue(size exstream.FontFaceSize) string {
	parts := []string{}
	for _, value := range []struct{ name, value string }{
		{"restrict_type", size.RestrictType}, {"size_start", size.SizeStart},
		{"size_end", size.SizeEnd}, {"increment_by", size.IncrementBy},
	} {
		if value.value != "" {
			parts = append(parts, value.name+"="+value.value)
		}
	}
	return strings.Join(parts, "; ")
}

func hasNamedTypeProperty(properties []exstream.ObjectProperty) bool {
	for _, property := range properties {
		switch property.Name {
		case "component_type", "function_type", "return_data_type", "type", "frame_type":
			return true
		}
	}
	return false
}

func barcodeBuildPartValue(part exstream.BarcodeBuildPart) string {
	parts := []string{"dxf_element=" + part.DXFElement}
	if part.PartTypeCode != "" || part.PartType != "" {
		parts = append(parts, "type="+displayCodeLabel(part.PartTypeCode, part.PartType))
	}
	if part.Digits != "" {
		parts = append(parts, "digits="+part.Digits)
	}
	parts = append(parts, "use_map="+boolString(part.UseMap), "allow_zero="+boolString(part.AllowZero))
	if part.Variable != nil {
		parts = append(parts, "variable="+objectRefValue(*part.Variable))
	}
	if part.TextValue != "" {
		parts = append(parts, "text="+part.TextValue)
	}
	return strings.Join(parts, "; ")
}

func recordValue(record exstream.DataFileRecord) string {
	parts := []string{}
	if record.Section != "" {
		parts = append(parts, "section="+record.Section)
	}
	if record.IsNewCustomer {
		parts = append(parts, "new_customer=true")
	}
	if record.IsNewRecipient {
		parts = append(parts, "new_recipient=true")
	}
	if record.IsNewAccount {
		parts = append(parts, "new_account=true")
	}
	if record.FirstOnly {
		parts = append(parts, "first_only=true")
	}
	if record.IgnoreRecord {
		parts = append(parts, "ignore=true")
	}
	if record.IOTime != "" || record.IOTimeCode != "" {
		parts = append(parts, "io_time="+displayCodeLabel(record.IOTimeCode, record.IOTime))
	}
	return strings.Join(parts, "; ")
}

func variableDefaultValue(item exstream.VariableDefault) string {
	parts := []string{}
	if item.LanguageOI != "" {
		parts = append(parts, "language="+displayCodeLabel(item.LanguageOI, item.LanguageName))
	}
	if item.Value != "" {
		parts = append(parts, "value="+item.Value)
	}
	if item.NewValue != "" {
		parts = append(parts, "new_value="+item.NewValue)
	}
	return strings.Join(parts, "; ")
}

func variableLookupRowValue(item exstream.VariableLookupRow) string {
	parts := []string{}
	if item.Abbrev != "" {
		parts = append(parts, "abbrev="+item.Abbrev)
	}
	if item.Value != "" {
		parts = append(parts, "value="+item.Value)
	}
	return strings.Join(parts, "; ")
}

func objectRefValue(ref exstream.ObjectRef) string {
	parts := []string{}
	if ref.DXFElement != "" {
		parts = append(parts, "dxf_element="+ref.DXFElement)
	}
	if ref.DXFReference != "" {
		parts = append(parts, "dxf_reference="+ref.DXFReference)
	}
	return strings.Join(parts, "; ")
}

func documentObjectUseValue(use exstream.DocumentObjectUse) string {
	parts := []string{}
	if use.DXFElement != "" {
		parts = append(parts, "dxf_element="+use.DXFElement)
	}
	if use.DXFReference != "" {
		parts = append(parts, "dxf_reference="+use.DXFReference)
	}
	return strings.Join(parts, "; ")
}

func sectionObjectUseValue(use exstream.SectionObjectUse) string {
	parts := []string{}
	if use.DXFElement != "" {
		parts = append(parts, "dxf_element="+use.DXFElement)
	}
	if use.DXFReference != "" {
		parts = append(parts, "dxf_reference="+use.DXFReference)
	}
	return strings.Join(parts, "; ")
}

func variableComponentUseValue(use exstream.VariableComponentUse) string {
	parts := []string{}
	if use.ComponentOI != 0 {
		parts = append(parts, "component_oi="+intString(use.ComponentOI))
	}
	if use.Length != "" {
		parts = append(parts, "length="+use.Length)
	}
	if use.Offset != "" {
		parts = append(parts, "offset="+use.Offset)
	}
	return strings.Join(parts, "; ")
}

func variableDataFileLayoutUseValue(use exstream.VariableDataFileLayoutUse) string {
	parts := []string{}
	if use.Table != "" {
		parts = append(parts, "table="+use.Table)
	}
	if use.RecordNum != 0 {
		parts = append(parts, "record="+intString(use.RecordNum))
	}
	if use.Usage != "" || use.UsageCode != "" {
		parts = append(parts, "use="+displayCodeLabel(use.UsageCode, use.Usage))
	}
	if use.FormatType != "" || use.FormatTypeCode != "" {
		parts = append(parts, "format="+displayCodeLabel(use.FormatTypeCode, use.FormatType))
	}
	if use.Offset != "" {
		parts = append(parts, "offset="+use.Offset)
	}
	if use.Length != "" {
		parts = append(parts, "length="+use.Length)
	}
	if use.LogicalPath != "" {
		parts = append(parts, "path="+use.LogicalPath)
	}
	return strings.Join(parts, "; ")
}

func layoutValue(item exstream.DataFileLayoutItem) string {
	parts := []string{}
	if item.RecordIndicator != "" {
		parts = append(parts, "record="+item.RecordIndicator)
	}
	if item.Begin != "" {
		parts = append(parts, "begin="+item.Begin)
	}
	if item.Length != "" {
		parts = append(parts, "length="+item.Length)
	}
	if item.FormatType != "" || item.FormatTypeCode != "" {
		parts = append(parts, "format="+displayCodeLabel(item.FormatTypeCode, item.FormatType))
	}
	if item.Usage != "" || item.UsageCode != "" {
		parts = append(parts, "use="+displayCodeLabel(item.UsageCode, item.Usage))
	}
	if item.ArrayIndex != "" {
		parts = append(parts, "array="+item.ArrayIndex)
	}
	if item.AttributeName != "" {
		parts = append(parts, "attribute="+item.AttributeName)
	}
	if item.LogicalPath != "" {
		parts = append(parts, "path="+item.LogicalPath)
	}
	if item.LayoutPath != "" {
		parts = append(parts, "layout="+item.LayoutPath)
	}
	if item.MatchLevels != "" {
		parts = append(parts, "match_levels="+item.MatchLevels)
	}
	if item.TagTypeCode != "" {
		parts = append(parts, "tag_type="+item.TagTypeCode)
	}
	if item.NewCustomer {
		parts = append(parts, "new_customer=true")
	}
	if item.NewRecipient {
		parts = append(parts, "new_recipient=true")
	}
	if item.Ignore {
		parts = append(parts, "ignore=true")
	}
	if item.SectionUseCode != "" {
		parts = append(parts, "section_use="+displayCodeLabel(item.SectionUseCode, item.SectionUse))
	}
	if item.SectionName != "" {
		parts = append(parts, "section="+item.SectionName)
	}
	if item.IncludeAll {
		parts = append(parts, "include_all=true")
	}
	if item.Standalone {
		parts = append(parts, "standalone=true")
	}
	if item.RequiredAttrs {
		parts = append(parts, "required_attributes=true")
	}
	return strings.Join(parts, "; ")
}
