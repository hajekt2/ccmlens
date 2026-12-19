package cli

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
)

func displayCodeLabel(code, label string) string {
	if code == "" {
		return ""
	}
	if label == "" {
		return code
	}
	return label + " (" + code + ")"
}

func objectPropertyValue(property exstream.ObjectProperty) string {
	if property.Code != "" || property.Label != "" {
		return displayCodeLabel(property.Code, property.Label)
	}
	return property.Value
}

func refName(ref *exstream.ObjectRef, fallbackOI string) string {
	if ref == nil {
		return fallbackOI
	}
	if ref.Name != "" {
		return displayCodeLabel(intString(ref.OI), ref.Name)
	}
	return intString(ref.OI)
}

func refNameValue(name, oi string) string {
	if name != "" {
		return displayCodeLabel(oi, name)
	}
	return oi
}

func pageSize(widthInches, heightInches, rawWidth, rawHeight string) string {
	if widthInches != "" && heightInches != "" {
		return widthInches + " x " + heightInches + " in"
	}
	if rawWidth != "" && rawHeight != "" {
		return rawWidth + " x " + rawHeight
	}
	return ""
}

func intString[T ~int | ~int64](value T) string {
	if value == 0 {
		return ""
	}
	return fmtInt(int64(value))
}

func countString[T ~int | ~int64](value T) string {
	return fmtInt(int64(value))
}

func paragraphValue(item exstream.SectionParagraph) string {
	return paragraphValueWithComponentCount(item, item.ComponentCount)
}

func paragraphValueWithComponentCount(item exstream.SectionParagraph, componentCount int) string {
	parts := []string{}
	if item.SourceTable != "" {
		parts = append(parts, "source="+item.SourceTable)
	}
	if item.TypeCode != "" {
		parts = append(parts, "type="+displayCodeLabel(item.TypeCode, item.Type))
	}
	if item.TemplateOI != "" {
		parts = append(parts, "template="+refNameValue(item.TemplateName, item.TemplateOI))
	}
	if item.PageTemplateOI != "" {
		parts = append(parts, "page_template="+refNameValue(item.PageTemplateName, item.PageTemplateOI))
	}
	if item.PaperTypeOI != "" {
		parts = append(parts, "paper_type="+refNameValue(item.PaperTypeName, item.PaperTypeOI))
	}
	if item.StyleSheetOI != "" {
		parts = append(parts, "style_sheet="+refNameValue(item.StyleSheetName, item.StyleSheetOI))
	}
	if item.FlowTypeCode != "" {
		parts = append(parts, "flow_type="+displayCodeLabel(item.FlowTypeCode, item.FlowType))
	}
	if item.FlowToPageOI != "" {
		parts = append(parts, "flow_to_page="+refNameValue(item.FlowToPageName, item.FlowToPageOI))
	}
	if item.OrientationCode != "" {
		parts = append(parts, "page_orientation="+displayCodeLabel(item.OrientationCode, item.Orientation))
	}
	if item.DuplexCode != "" {
		parts = append(parts, "page_duplex="+displayCodeLabel(item.DuplexCode, item.Duplex))
	}
	if item.PagePlacementCode != "" {
		parts = append(parts, "page_placement="+displayCodeLabel(item.PagePlacementCode, item.PagePlacement))
	}
	if item.RenumberTextCode != "" {
		parts = append(parts, "renumber_text="+displayCodeLabel(item.RenumberTextCode, item.RenumberText))
	}
	if item.SendDefaultCode != "" {
		parts = append(parts, "send_default="+displayCodeLabel(item.SendDefaultCode, item.SendDefault))
	}
	if item.ChecksumCode != "" {
		parts = append(parts, "allow_doc_checksum="+displayCodeLabel(item.ChecksumCode, item.Checksum))
	}
	if item.TopFlowMargin != "" {
		parts = append(parts, "top_flow_margin="+item.TopFlowMargin)
	}
	if item.BottomFlowMargin != "" {
		parts = append(parts, "bottom_flow_margin="+item.BottomFlowMargin)
	}
	if item.TrackingLevel != "" {
		parts = append(parts, "tracking_level="+item.TrackingLevel)
	}
	if item.TrackBegin != "" {
		parts = append(parts, "track_begin="+item.TrackBegin)
	}
	if item.TrackEnd != "" {
		parts = append(parts, "track_end="+item.TrackEnd)
	}
	if item.HyperlinkType != "" {
		parts = append(parts, "hyperlink_type="+item.HyperlinkType)
	}
	if item.HyperlinkVarOI != "" {
		parts = append(parts, "hyperlink_variable="+refNameValue(item.HyperlinkVarName, item.HyperlinkVarOI))
	}
	if strings.TrimSpace(item.URL) != "" {
		parts = append(parts, "url="+strings.TrimSpace(item.URL))
	}
	if item.SizeX != "" || item.SizeY != "" {
		parts = append(parts, "size="+item.SizeX+"x"+item.SizeY)
	}
	if item.DesignResolution != "" {
		parts = append(parts, "design_resolution="+item.DesignResolution)
	}
	if componentCount > 0 {
		parts = append(parts, "components="+intString(int64(componentCount)))
	}
	if item.HasContent {
		parts = append(parts, "content_bytes="+intString(item.ContentBytes))
	}
	if len(item.ComponentVersions) > 0 {
		parts = append(parts, "component_versions="+joinInt64s(item.ComponentVersions))
	}
	if len(item.ComponentTypes) > 0 {
		parts = append(parts, "component_types="+strings.Join(item.ComponentTypes, ","))
	}
	if len(item.ComponentKinds) > 0 {
		parts = append(parts, "component_kinds="+strings.Join(item.ComponentKinds, ","))
	}
	if len(item.LanguageOIs) > 0 {
		parts = append(parts, "language_ois="+strings.Join(item.LanguageOIs, ","))
	}
	return strings.Join(parts, "; ")
}

func joinInt64s(values []int64) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, intString(value))
	}
	return strings.Join(parts, ",")
}

func displayVersionString(display string, raw int64) string {
	if display != "" {
		return display
	}
	return intString(raw)
}

func boolString(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
