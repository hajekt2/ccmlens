package exstream

import (
	"context"
	"fmt"
	"strings"
)

func (s Store) SectionDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "section", "SECTION", name, mode)
	if err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "section"
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "design_page_oi", column: "DESIGNPAGE_OI"},
		{name: "jurisdiction_use", column: "JURISDICTIONUSE"},
		{name: "flow_target_type", column: "FLOWTARGETTYPE"},
		{name: "named_flow_oi", column: "NAMEDFLOW_OI"},
		{name: "message_type_oi", column: "MESSTYPE_OI"},
		{name: "editable_property_oi", column: "EDITABLE_PROP_OI"},
		{name: "section_paragraph_usage", column: "FRAMEUSAGE"},
		{name: "data_section_use", column: "DATASECTIONUSE"},
		{name: "data_section_name", column: "DATASECTIONNAME"},
		{name: "aggregate_data_boundary", column: "AGGR_GROUP"},
		{name: "can_aggregate", column: "CAN_AGGREGATE"},
		{name: "max_allowed_paragraphs", column: "MAX_ALLOWED_PARAS"},
		{name: "section_name_node_location", column: "SEC_NAME_NODE_LOC"},
		{name: "cas_id", column: "CAS_ID"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: sectionEnumLabel(property.column, value),
			})
		}
	}
	if err := s.enrichSectionObjectPropertyRefs(ctx, details.Properties); err != nil {
		return result, err
	}
	if err := s.appendObjectColumnReferences(ctx, result.Columns, &details, []objectColumnReference{
		{Column: "DESIGNPAGE_OI", Kind: "page", Table: "MESSAGE", Role: "section_design_page"},
		{Column: "NAMEDFLOW_OI", Kind: "named_flow", Table: "NAMED_FLOW", Role: "section_named_flow"},
		{Column: "MESSTYPE_OI", Kind: "message_type", Table: "MESSAGETYPE", Role: "section_message_type"},
		{Column: "EDITABLE_PROP_OI", Kind: "editable_property", Table: "EDITABLE_PROPERTY", Role: "section_editable_property"},
	}); err != nil {
		return result, err
	}
	result.Details = &details
	result.Paragraphs, err = s.sectionParagraphs(ctx, result.Object.OI, result.Object.Version, mode)
	if err != nil {
		return result, err
	}
	result.Sections, err = s.sectionChildSections(ctx, DocumentSection{OI: result.Object.OI, Version: result.Object.Version}, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichDocumentSectionTree(ctx, result.Sections, mode, documentDescriptionOptions{componentDepth: 1, includeComponentFindings: true}, map[string]bool{}); err != nil {
		return result, err
	}
	result.UsedByDocuments, err = s.documentObjectUses(ctx, "DOCUMENT_X_SECTION", result.Object.OI, mode, nil)
	if err != nil {
		return result, err
	}
	result.UsedBySections, err = s.sectionObjectUses(ctx, "SECTION_X_SECTION", result.Object.OI, mode, nil)
	if err != nil {
		return result, err
	}
	result.ComponentRefs, err = s.sectionComponents(ctx, result.Paragraphs)
	if err != nil {
		return result, err
	}
	result.Paragraphs = enrichParagraphs(result.Paragraphs, result.ComponentRefs)
	findings, err := s.componentFindings(ctx, result.ComponentRefs)
	result.ComponentFindings = append(result.ComponentFindings, findings...)
	return result, err
}

func (s Store) enrichSectionObjectPropertyRefs(ctx context.Context, properties []ObjectProperty) error {
	refTables := map[string]string{
		"design_page_oi":  "MESSAGE",
		"named_flow_oi":   "NAMED_FLOW",
		"message_type_oi": "MESSAGETYPE",
	}
	names := map[string]map[int64]string{}
	for i := range properties {
		table := refTables[properties[i].Name]
		if table == "" {
			continue
		}
		oi := parseInt(properties[i].Value)
		if oi == 0 {
			continue
		}
		if names[table] == nil {
			names[table] = map[int64]string{}
		}
		name, ok := names[table][oi]
		if !ok {
			var err error
			name, err = s.lookupNameByOI(ctx, table, oi)
			if err != nil {
				return err
			}
			names[table][oi] = name
		}
		if name == "" {
			continue
		}
		properties[i].Code = properties[i].Value
		properties[i].Label = name
	}
	return nil
}

func (s Store) ParagraphDescription(ctx context.Context, name, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	result, err := s.namedObjectDescription(ctx, "paragraph", "MESSAGE", name, mode)
	if err != nil {
		return result, err
	}
	if err := s.messageKindRefusal(ctx, "paragraph", result.Object.OI, name); err != nil {
		return result, err
	}
	details, err := s.libraryObjectDetails(ctx, result)
	if err != nil {
		return result, err
	}
	details.DXFElement = "paragraph"
	for _, property := range []struct {
		name   string
		column string
	}{
		{name: "page_type", column: "MSGPAGETYPE"},
		{name: "usage_rule_oi", column: "RULE_OI"},
		{name: "paper_type_oi", column: "PAPERTYPE_OI"},
		{name: "page_template_oi", column: "PGTEMPLATE_OI"},
		{name: "page_orientation", column: "PAGEORIENTATION"},
		{name: "page_duplex", column: "PAGEDUPLEX"},
		{name: "page_placement", column: "PAGEPLACEMENT"},
		{name: "flow_type", column: "FLOWTYPE"},
		{name: "flow_to_page_oi", column: "FLOWTOPAGE_OI"},
		{name: "style_sheet_oi", column: "STYLESHEET_OI"},
		{name: "message_template_oi", column: "TEMPLATE_OI"},
		{name: "message_type_oi", column: "MESSAGETYPE_OI"},
		{name: "editable_property_oi", column: "EDITABLE_PROP_OI"},
		{name: "aggregate_data_enable", column: "CAN_AGGR"},
		{name: "keep_with_next", column: "KEEP_NEXT"},
		{name: "keep_with_previous", column: "KEEP_PREV"},
		{name: "widow_orphan", column: "WIDOWORPHAN"},
		{name: "top_flow_margin", column: "TOPFLOWMARGIN"},
		{name: "bottom_flow_margin", column: "FLOWMARGIN"},
		{name: "jurisdiction_use", column: "JURISDICTIONUSE"},
		{name: "send_default", column: "SENDDEFAULT"},
		{name: "design_resolution", column: "DESIGNRES"},
		{name: "default_as_background", column: "DEFAULTBACKGROUND"},
		{name: "renumber_text", column: "RENUMBERTEXT"},
		{name: "can_split_text", column: "CANSPLITTEXT"},
		{name: "internet", column: "INTERNET"},
		{name: "url", column: "URL"},
		{name: "user_identifier", column: "USER_ID"},
		{name: "tracking_level", column: "TRACKINGLEVEL"},
		{name: "track_begin", column: "TRACKBEGIN"},
		{name: "track_end", column: "TRACKEND"},
		{name: "allow_doc_checksum", column: "ENABLECHECKSUM"},
		{name: "form_type", column: "FORMTYPE"},
		{name: "type_name", column: "TYPE_NAME"},
		{name: "group_required", column: "GROUP_REQUIRED"},
		{name: "revision_tracking", column: "REV_TRACKING"},
		{name: "interactive_interview", column: "BINTERVIEW"},
		{name: "web_form", column: "BWEBFORM"},
		{name: "link_type", column: "HYPERLINK_TYPE"},
		{name: "variable_hyperlink_oi", column: "HYPERLINK_VAR_OI"},
		{name: "link_new_window", column: "LINKNEWWINDOW"},
		{name: "accessibility_language_control", column: "ACCESS_LANG_OPTION"},
		{name: "accessibility_language_variable_oi", column: "ACCESS_LANG_VAR_OI"},
		{name: "use_for_cbd_only", column: "USE_FOR_CBD_ONLY"},
		{name: "size_x", column: "SIZE_X"},
		{name: "size_y", column: "SIZE_Y"},
		{name: "cas_id", column: "CAS_ID"},
	} {
		if value := strings.TrimSpace(result.Columns[property.column]); value != "" {
			details.Properties = append(details.Properties, ObjectProperty{
				Name:  property.name,
				Value: value,
				Code:  value,
				Label: paragraphEnumLabel(property.column, value),
			})
		}
	}
	if strings.TrimSpace(result.Columns["MSGPAGETYPE"]) == "0" {
		details.DXFElement = "message"
	}
	details.HasContent, details.ContentBytes, err = s.messageContentSummary(ctx, result.Object.OI, result.Object.Version)
	if err != nil {
		return result, err
	}
	details.DecodedContent, err = s.paragraphContentDecode(ctx, result.Object.OI, result.Object.Version)
	if err != nil {
		return result, err
	}
	if err := s.enrichParagraphObjectPropertyRefs(ctx, details.Properties); err != nil {
		return result, err
	}
	if err := s.appendObjectColumnReferences(ctx, result.Columns, &details, []objectColumnReference{
		{Column: "RULE_OI", Kind: "rule", Table: "LIBRARYRULE", Role: "paragraph_usage_rule"},
		{Column: "PAPERTYPE_OI", Kind: "paper_type", Table: "E_PAPERTYPE", Role: "paragraph_paper_type"},
		{Column: "PGTEMPLATE_OI", Kind: "page_template", Table: "PAGETEMPLATE", Role: "paragraph_page_template"},
		{Column: "FLOWTOPAGE_OI", Kind: "page", Table: "MESSAGE", Role: "paragraph_flow_to_page"},
		{Column: "STYLESHEET_OI", Kind: "style_sheet", Table: "STYLE_SHEET", Role: "paragraph_style_sheet"},
		{Column: "TEMPLATE_OI", Kind: "message_template", Table: "E_TEMPLATE", Role: "paragraph_message_template"},
		{Column: "MESSAGETYPE_OI", Kind: "message_type", Table: "MESSAGETYPE", Role: "paragraph_message_type"},
		{Column: "HYPERLINK_VAR_OI", Kind: "variable", Table: "E_VARIABLE", Role: "paragraph_hyperlink_variable"},
		{Column: "ACCESS_LANG_VAR_OI", Kind: "variable", Table: "E_VARIABLE", Role: "paragraph_accessibility_language_variable"},
		{Column: "EDITABLE_PROP_OI", Kind: "editable_property", Table: "EDITABLE_PROPERTY", Role: "paragraph_editable_property"},
	}); err != nil {
		return result, err
	}
	result.Details = &details
	paragraph := SectionParagraph{
		Seq:            1,
		RefOI:          result.Object.OI,
		SourceTable:    "MESSAGE",
		OI:             result.Object.OI,
		Version:        result.Object.Version,
		DisplayVersion: result.Object.DisplayVersion,
		Name:           result.Object.Name,
		Status:         result.Object.Status,
		StatusLabel:    result.Object.StatusLabel,
	}
	result.ComponentRefs, err = s.sectionComponents(ctx, []SectionParagraph{paragraph})
	if err != nil {
		return result, err
	}
	result.UsedBySections, err = s.sectionObjectUses(ctx, "SECTION_X_PARA", result.Object.OI, mode, nil)
	if err != nil {
		return result, err
	}
	findings, err := s.componentFindings(ctx, result.ComponentRefs)
	result.ComponentFindings = append(result.ComponentFindings, findings...)
	return result, err
}

type objectColumnReference struct {
	Column string
	Kind   string
	Table  string
	Role   string
}

func (s Store) appendObjectColumnReferences(ctx context.Context, columns map[string]string, details *LibraryObject, mappings []objectColumnReference) error {
	if details == nil {
		return nil
	}
	for _, mapping := range mappings {
		oi := parseInt(columns[mapping.Column])
		if oi == 0 {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, mapping.Kind, mapping.Table, mapping.Role, oi)
		if err != nil {
			return err
		}
		duplicate := false
		for _, existing := range details.References {
			if existing.Role == ref.Role && existing.OI == ref.OI {
				duplicate = true
				break
			}
		}
		if !duplicate {
			details.References = append(details.References, ref)
		}
	}
	return nil
}

func (s Store) messageContentSummary(ctx context.Context, oi, version int64) (bool, int64, error) {
	if s.readModel == nil {
		return false, 0, fmt.Errorf("MESSAGE summaries require the shared read model")
	}
	present, size, _, err := s.readModel.MessageContentSummary(ctx, oi, version)
	return present, size, err
}

func (s Store) paragraphContentDecode(ctx context.Context, oi, version int64) (*ParagraphContentDecode, error) {
	// Message/page/paragraph-owned COMPONENT rows use table number 21; nested
	// LIBRARYCOMPONENT rows use 87 and can reuse the same OI/version values.
	// Types 5 and 6 are selected because paragraph-owned tables and images are
	// separate rows rather than bytes inside the type-15 text payload.
	return s.componentContentDecode(ctx, oi, version, 21, []int64{5, 6, 15}, componentContentContextParagraph)
}

func (s Store) enrichParagraphObjectPropertyRefs(ctx context.Context, properties []ObjectProperty) error {
	refTables := map[string]string{
		"usage_rule_oi":                      "LIBRARYRULE",
		"paper_type_oi":                      "E_PAPERTYPE",
		"page_template_oi":                   "PAGETEMPLATE",
		"flow_to_page_oi":                    "MESSAGE",
		"style_sheet_oi":                     "STYLE_SHEET",
		"message_template_oi":                "E_TEMPLATE",
		"message_type_oi":                    "MESSAGETYPE",
		"variable_hyperlink_oi":              "E_VARIABLE",
		"accessibility_language_variable_oi": "E_VARIABLE",
	}
	names := map[string]map[int64]string{}
	for i := range properties {
		table := refTables[properties[i].Name]
		if table == "" {
			continue
		}
		oi := parseInt(properties[i].Value)
		if oi == 0 {
			continue
		}
		if names[table] == nil {
			names[table] = map[int64]string{}
		}
		name, ok := names[table][oi]
		if !ok {
			var err error
			name, err = s.lookupNameByOI(ctx, table, oi)
			if err != nil {
				return err
			}
			names[table][oi] = name
		}
		if name == "" {
			continue
		}
		properties[i].Code = properties[i].Value
		properties[i].Label = name
	}
	return nil
}
