package cli

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func documentDescriptionTable(value exstream.DocumentDescription) output.Table {
	rows := [][]string{
		{"document", value.Document.Name, intString(value.Document.OI), displayVersionString(value.Document.DisplayVersion, value.Document.Version), value.Document.StatusLabel, "", "", ""},
	}
	if value.Document.Rule.OI != 0 {
		rows = append(rows, []string{"document_rule", value.Document.Rule.Name, intString(value.Document.Rule.OI), displayVersionString(value.Document.Rule.DisplayVersion, value.Document.Rule.Version), value.Document.Rule.StatusLabel, "", "", value.Document.RuleText})
	}
	for _, property := range value.Document.Properties {
		if property.Value != "" {
			rows = append(rows, []string{"property", property.Name, "", "", "", "", "", objectPropertyValue(property)})
		}
	}
	for _, item := range value.UsedBy {
		rows = append(rows, []string{"application", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), "", applicationRefValue(item)})
	}
	for _, item := range value.Pages {
		rows = append(rows, []string{"page", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), "", documentPageValue(item)})
		for _, frame := range item.Frames {
			rows = append(rows, []string{"page_frame", layoutFrameName(frame), "", "", "", intString(frame.Seq), "", layoutFrameValue(frame)})
		}
		appendComponentRowsWithType(&rows, item.Components, "page_component")
	}
	for _, item := range value.Sections {
		rows = append(rows, []string{"section", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), intString(int64(len(item.Paragraphs))), documentSectionValue(item)})
		if item.Rule.OI != 0 {
			rows = append(rows, []string{"section_rule", item.Rule.Name, intString(item.Rule.OI), displayVersionString(item.Rule.DisplayVersion, item.Rule.Version), item.Rule.StatusLabel, intString(item.Seq), "", item.RuleText})
		}
		for _, para := range item.Paragraphs {
			rows = append(rows, []string{"paragraph", paragraphName(para), intString(para.RefOI), displayVersionString(para.DisplayVersion, para.Version), para.StatusLabel, intString(para.Seq), "", paragraphValue(para)})
		}
	}
	for _, ref := range value.References {
		rows = append(rows, []string{ref.Kind, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), "", documentReferenceValue(ref)})
	}
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "SEQ", "PARAGRAPHS", "COMPONENTS"},
		Rows:    rows,
	}
}

func documentReferenceValue(ref exstream.DocumentReference) string {
	parts := []string{"role=" + ref.Role, "path=" + ref.Path}
	if ref.DataFile != "" {
		parts = append(parts, "data_file="+ref.DataFile)
	}
	if ref.DataFileOI != 0 {
		parts = append(parts, "data_file_oi="+intString(ref.DataFileOI))
	}
	if ref.DataFileVersion != 0 {
		parts = append(parts, "data_file_version="+intString(ref.DataFileVersion))
	}
	if ref.RecordNum != 0 {
		parts = append(parts, "record_num="+intString(ref.RecordNum))
	}
	if ref.Seq != 0 {
		parts = append(parts, "field_seq="+intString(ref.Seq))
	}
	if ref.Usage != "" {
		parts = append(parts, "usage="+ref.Usage)
	}
	if ref.FormatType != "" {
		parts = append(parts, "format_type="+ref.FormatType)
	}
	if ref.Offset != "" || ref.Length != "" {
		parts = append(parts, "offset_length="+ref.Offset+","+ref.Length)
	}
	if ref.LogicalPath != "" {
		parts = append(parts, "logical_path="+ref.LogicalPath)
	}
	return strings.Join(parts, "; ")
}

func documentPageUseValue(use exstream.DocumentPageUse) string {
	var parts []string
	if use.DXFElement != "" {
		parts = append(parts, "dxf_element="+use.DXFElement)
	}
	if use.DXFReference != "" {
		parts = append(parts, "dxf_reference="+use.DXFReference)
	}
	if use.PagePosition != "" {
		parts = append(parts, "page_position="+displayCodeLabel(use.PagePosition, use.PagePositionLabel))
	}
	if use.PageNumber != "" {
		parts = append(parts, "page_number="+use.PageNumber)
	}
	if use.MaxCopies != "" {
		parts = append(parts, "max_copies="+use.MaxCopies)
	}
	return strings.Join(parts, "; ")
}

func applicationRefValue(ref exstream.ApplicationRef) string {
	if ref.DXFElement == "" {
		return ""
	}
	return "dxf_element=" + ref.DXFElement
}

func documentValue(doc exstream.DocumentVersion, pageCount, sectionCount int) string {
	parts := []string{}
	if doc.Description != "" {
		parts = append(parts, "description="+doc.Description)
	}
	if doc.FolderPath != "" {
		parts = append(parts, "folder="+doc.FolderPath)
	}
	if doc.RuleOI != "" {
		parts = append(parts, "rule="+refNameValue(doc.Rule.Name, doc.RuleOI))
	}
	for _, propertyName := range []string{
		"document_type",
		"doc_number_type",
		"page_number_type",
		"separator_type",
		"duplex_mode",
		"duplex_control",
		"frame_fill_method",
		"jurisdiction_use",
		"rule_run_time",
		"message_selection",
		"paragraph_selection",
		"doc_combine_1",
		"doc_combine_2",
		"restart_page_count",
		"restart_doc_count",
		"back_page_type",
		"data_section_use",
		"max_marketing_pages",
	} {
		if value := documentPropertyValue(doc, propertyName); value != "" {
			parts = append(parts, propertyName+"="+value)
		}
	}
	if pageCount != 0 {
		parts = append(parts, "pages="+intString(int64(pageCount)))
	}
	if sectionCount != 0 {
		parts = append(parts, "sections="+intString(int64(sectionCount)))
	}
	return strings.Join(parts, "; ")
}

func documentPropertyValue(doc exstream.DocumentVersion, name string) string {
	for _, property := range doc.Properties {
		if property.Name == name {
			return objectPropertyValue(property)
		}
	}
	return ""
}

func documentPageValue(page exstream.DocumentPage) string {
	var parts []string
	if page.SourceTable != "" {
		parts = append(parts, "source="+page.SourceTable)
	}
	if page.PagePosition != "" {
		parts = append(parts, "page_position="+displayCodeLabel(page.PagePosition, page.PagePositionLabel))
	}
	if page.PageNumber != "" {
		parts = append(parts, "page_number="+page.PageNumber)
	}
	if page.MaxCopies != "" {
		parts = append(parts, "max_copies="+page.MaxCopies)
	}
	if page.TemplateOI != "" {
		parts = append(parts, "template="+refNameValue(page.TemplateName, page.TemplateOI))
	}
	if page.PageTemplateOI != "" {
		parts = append(parts, "page_template="+refNameValue(page.PageTemplateName, page.PageTemplateOI))
	}
	if page.PaperTypeOI != "" {
		parts = append(parts, "paper_type="+refNameValue(page.PaperTypeName, page.PaperTypeOI))
	}
	if page.InterviewCode != "" && page.InterviewCode != "0" && page.Interview != "false" {
		parts = append(parts, "interactive_interview="+displayCodeLabel(page.InterviewCode, page.Interview))
	}
	if page.WebFormCode != "" && page.WebFormCode != "0" && page.WebForm != "false" {
		parts = append(parts, "web_form="+displayCodeLabel(page.WebFormCode, page.WebForm))
	}
	if page.PageOrientation != "" {
		parts = append(parts, "orientation="+page.PageOrientation)
	}
	if page.SizeX != "" || page.SizeY != "" {
		parts = append(parts, "size="+page.SizeX+"x"+page.SizeY)
	}
	if page.HasContent {
		parts = append(parts, "content_bytes="+intString(page.ContentBytes))
	}
	return strings.Join(parts, "; ")
}

func contentTreePageValue(page exstream.DocumentPage) string {
	parts := []string{"components=" + intString(int64(len(page.Components)))}
	if value := documentPageValue(page); value != "" {
		parts = append(parts, value)
	}
	return strings.Join(parts, "; ")
}

func pageObjectRefs(refs exstream.PageReferences) []exstream.ObjectRef {
	candidates := []*exstream.ObjectRef{
		refs.PaperType,
		refs.PaperTypeVariable,
		refs.PageTemplate,
		refs.Template,
		refs.StyleSheet,
		refs.Rule,
		refs.FlowToPage,
		refs.IDVariable,
		refs.LanguageVariable,
		refs.InitFunction,
		refs.ValidateFunction,
	}
	var result []exstream.ObjectRef
	for _, ref := range candidates {
		if ref != nil && ref.OI != 0 {
			result = append(result, *ref)
		}
	}
	return result
}

func layoutFrameName(frame exstream.LayoutFrame) string {
	if frame.ReferenceName != "" {
		return frame.ReferenceName
	}
	if frame.MessageTypeName != "" {
		return frame.MessageTypeName
	}
	if frame.NamedFlowName != "" {
		return frame.NamedFlowName
	}
	return frame.LanguageName
}

func layoutFrameValue(frame exstream.LayoutFrame) string {
	var parts []string
	if frame.LanguageName != "" {
		parts = append(parts, "language="+frame.LanguageName)
	}
	var accepts []string
	if frame.CanBeText {
		accepts = append(accepts, "text")
	}
	if frame.CanBeGraphic {
		accepts = append(accepts, "graphic")
	}
	if frame.CanBeTableFlow {
		accepts = append(accepts, "table-flow")
	}
	if frame.CanBeTOC {
		accepts = append(accepts, "toc")
	}
	if len(accepts) > 0 {
		parts = append(parts, "accepts="+strings.Join(accepts, ","))
	}
	if frame.MessageTypeOI != "" {
		parts = append(parts, "message_type="+refNameValue(frame.MessageTypeName, frame.MessageTypeOI))
	}
	if frame.NamedFlowOI != "" {
		parts = append(parts, "named_flow="+refNameValue(frame.NamedFlowName, frame.NamedFlowOI))
	}
	if frame.TemplateOI != "" {
		parts = append(parts, "template="+refNameValue(frame.TemplateName, frame.TemplateOI))
	}
	if frame.RectLeft != "" || frame.RectTop != "" || frame.RectRight != "" || frame.RectBottom != "" {
		parts = append(parts, "rect="+strings.Join([]string{frame.RectLeft, frame.RectTop, frame.RectRight, frame.RectBottom}, ","))
	}
	if frame.OrientationCode != "" {
		parts = append(parts, "orientation="+displayCodeLabel(frame.OrientationCode, frame.Orientation))
	}
	if frame.SpaceUseCode != "" {
		parts = append(parts, "space_use="+displayCodeLabel(frame.SpaceUseCode, frame.SpaceUse))
	}
	if frame.ContentTypeCode != "" {
		parts = append(parts, "content_type="+displayCodeLabel(frame.ContentTypeCode, frame.ContentType))
	}
	if frame.FlowAroundCode != "" {
		parts = append(parts, "flow_around="+displayCodeLabel(frame.FlowAroundCode, frame.FlowAround))
	}
	if frame.FootnoteTypeCode != "" {
		parts = append(parts, "footnote_type="+displayCodeLabel(frame.FootnoteTypeCode, frame.FootnoteType))
	}
	if frame.RelativeAboveCode != "" {
		parts = append(parts, "relative_above="+displayCodeLabel(frame.RelativeAboveCode, frame.RelativeAbove))
	}
	if frame.RelativeYPosition != "" {
		parts = append(parts, "relative_y="+frame.RelativeYPosition)
	}
	if frame.FlowControlCode != "" {
		parts = append(parts, "flow_control="+displayCodeLabel(frame.FlowControlCode, frame.FlowControl))
	}
	if frame.MultipleMessages != "" {
		parts = append(parts, "multiple_messages_code="+frame.MultipleMessages)
	}
	if frame.MultiMessageTypeCode != "" || frame.MultiMessageType != "" {
		parts = append(parts, "multiple_message_type="+displayCodeLabel(frame.MultiMessageTypeCode, frame.MultiMessageType))
	}
	if frame.MultiMessageCount != "" {
		parts = append(parts, "multiple_message_count="+frame.MultiMessageCount)
	}
	if frame.SplitAllowed {
		parts = append(parts, "can_split=yes")
	}
	if frame.IsPlaceholder {
		parts = append(parts, "placeholder=yes")
	}
	if frame.IsTeaser {
		parts = append(parts, "teaser=yes")
	}
	if frame.AutoHide {
		parts = append(parts, "auto_hide=yes")
	}
	if frame.HideMargin != "" {
		parts = append(parts, "hide_margin="+frame.HideMargin)
	}
	if frame.MinAfterOverlap != "" {
		parts = append(parts, "min_after_overlap="+frame.MinAfterOverlap)
	}
	if frame.FrameColor != "" || frame.FrameWeight != "" || frame.FrameLine != "" || frame.FrameOffset != "" || frame.FrameStyle != "" {
		parts = append(parts, "frame_line="+strings.Join([]string{frame.FrameColor, frame.FrameWeight, frame.FrameLine, frame.FrameOffset, frame.FrameStyle}, ","))
	}
	if frame.PaperTypeOI != "" {
		parts = append(parts, "paper_type="+refNameValue(frame.PaperTypeName, frame.PaperTypeOI))
	}
	if frame.NumTextCols != "" {
		parts = append(parts, "num_text_columns="+frame.NumTextCols)
	}
	if frame.GutterWidth != "" {
		parts = append(parts, "text_column_gutter_width="+frame.GutterWidth)
	}
	if frame.Locked {
		parts = append(parts, "locked=yes")
	}
	if frame.AllowBleed {
		parts = append(parts, "allow_bleed=yes")
	}
	if frame.BleedTop != "" || frame.BleedBottom != "" || frame.BleedLeft != "" || frame.BleedRight != "" {
		parts = append(parts, "bleed="+strings.Join([]string{frame.BleedTop, frame.BleedBottom, frame.BleedLeft, frame.BleedRight}, ","))
	}
	if frame.AvailableObjectsListed {
		parts = append(parts, "in_available_objects=yes")
	}
	if frame.EnableContentAuthoring {
		parts = append(parts, "content_authoring=yes")
	}
	if frame.RestrictEditing {
		parts = append(parts, "restrict_editing=yes")
	}
	if frame.UUID != "" {
		parts = append(parts, "uuid="+frame.UUID)
	}
	return strings.Join(parts, "; ")
}

func documentSectionValue(section exstream.DocumentSection) string {
	return documentSectionValueWithCounts(section, len(section.Paragraphs), len(section.ComponentRefs))
}

func documentSectionValueWithCounts(section exstream.DocumentSection, paragraphCount, componentCount int) string {
	parts := []string{}
	if paragraphCount > 0 {
		parts = append(parts, "paragraphs="+intString(int64(paragraphCount)))
	}
	if componentCount > 0 {
		parts = append(parts, "components="+intString(int64(componentCount)))
	}
	if section.RuleOI != "" {
		parts = append(parts, "rule="+refNameValue(section.Rule.Name, section.RuleOI))
	}
	if section.DesignPageOI != "" {
		parts = append(parts, "design_page="+refNameValue(section.DesignPageName, section.DesignPageOI))
	}
	if section.FlowTargetTypeCode != "" {
		parts = append(parts, "flow_target_type="+displayCodeLabel(section.FlowTargetTypeCode, section.FlowTargetType))
	}
	if section.JurisdictionUseCode != "" {
		parts = append(parts, "jurisdiction_use="+displayCodeLabel(section.JurisdictionUseCode, section.JurisdictionUse))
	}
	if section.NamedFlowOI != "" {
		parts = append(parts, "named_flow="+refNameValue(section.NamedFlowName, section.NamedFlowOI))
	}
	if section.MessageTypeOI != "" {
		parts = append(parts, "message_type="+refNameValue(section.MessageTypeName, section.MessageTypeOI))
	}
	if section.FrameUsageCode != "" {
		parts = append(parts, "frame_usage="+displayCodeLabel(section.FrameUsageCode, section.FrameUsage))
	}
	if section.DataSectionUseCode != "" {
		parts = append(parts, "data_section_use="+displayCodeLabel(section.DataSectionUseCode, section.DataSectionUse))
	}
	if section.DataSectionName != "" {
		parts = append(parts, "data_section_name="+section.DataSectionName)
	}
	if section.AggregateBoundaryCode != "" {
		parts = append(parts, "aggregate_boundary="+displayCodeLabel(section.AggregateBoundaryCode, section.AggregateBoundary))
	}
	if section.CanAggregateCode != "" {
		parts = append(parts, "can_aggregate="+displayCodeLabel(section.CanAggregateCode, section.CanAggregate))
	}
	if section.MaxAllowedParas != "" {
		parts = append(parts, "max_allowed_paragraphs="+section.MaxAllowedParas)
	}
	if section.SectionNameNode != "" {
		parts = append(parts, "section_name_node="+section.SectionNameNode)
	}
	if section.HasContent {
		parts = append(parts, "content_bytes="+intString(section.ContentBytes))
	}
	return strings.Join(parts, "; ")
}

func selectionRange(minimum, maximum string) string {
	if minimum == "" && maximum == "" {
		return ""
	}
	if minimum == maximum {
		return minimum
	}
	return minimum + " to " + maximum
}
