package exstream

// RelationCoverageStatus describes the extraction evidence recorded for a
// relation family registered by Coverage.
type RelationCoverageStatus string

const (
	RelationExtracted           RelationCoverageStatus = "extracted"
	RelationIntentionalBoundary RelationCoverageStatus = "intentional-boundary"
	RelationSampleNeeded        RelationCoverageStatus = "sample-needed"
)

// RelationCoverageEvidence identifies the user-visible extraction surface or
// explicit boundary for one registered relation family.
type RelationCoverageEvidence struct {
	Surface string                 `json:"surface"`
	Status  RelationCoverageStatus `json:"status"`
}

// RelationCoverageManifest records kind -> extraction surface -> status
// for every relation family registered by db coverage.
func RelationCoverageManifest() map[string]RelationCoverageEvidence {
	return relationCoverageEntries(
		RelationExtracted, "app graph/content-tree",
		"application_application",
		RelationExtracted, "app describe/content-tree",
		"application_campaign", "campaign_message",
		RelationExtracted, "app graph/content-tree",
		"application_data_file", "application_document", "application_queue",
		RelationExtracted, "app describe",
		"application_variable",
		RelationExtracted, "app describe",
		"application_interactive_view", "application_author_view",
		RelationExtracted, "app describe",
		"application_search_key",
		RelationExtracted, "app describe",
		"application_barcode_prefix", "barcode_build_part",
		RelationExtracted, "app content-tree",
		"application_paper_type", "document_page", "document_section", "section_paragraph", "section_section",
		RelationExtracted, "app describe",
		"application_stylesheet",
		RelationExtracted, "stylesheet describe",
		"stylesheet_style",
		RelationExtracted, "style describe",
		"page_style", "library_component_style", "page_template_style",
		RelationExtracted, "fontface describe",
		"font_face_size",
		RelationExtracted, "content-tree",
		"component_variable", "component_rule", "component_function",
		RelationExtracted, "editableproperty describe",
		"editable_property_variable",
		RelationExtracted, "variable describe/content-tree",
		"variable_dependency_variable", "variable_dependency_function",
		RelationExtracted, "function describe",
		"function_argument", "function_file", "function_variable", "function_function",
		RelationExtracted, "rule describe",
		"rule_variable", "rule_function",
		RelationExtracted, "object describe",
		"object_metadata",
		RelationExtracted, "datafile describe",
		"data_file_auxiliary", "data_file_record_layout", "data_file_fixed_area", "data_file_xml_area", "data_file_xml_attribute",
		RelationExtracted, "outputdevice describe",
		"bin_content_paper_type", "output_device_bin_content",
		RelationExtracted, "content-tree",
		"output_queue_banner", "output_queue_message", "output_queue_inserter",
		RelationExtracted, "content-tree",
		"page_barcode", "library_component_barcode", "inserter_barcode",
		RelationExtracted, "content-tree",
		"page_message_type",
		RelationExtracted, "content-tree",
		"library_component_variable", "library_component_rule", "library_component_function", "library_component_named_color", "library_component_font",
		RelationExtracted, "content-tree",
		"page_template_font",
		RelationExtracted, "content-tree",
		"page_named_color",
		RelationExtracted, "content-tree",
		"page_font",
		RelationExtracted, "fontface describe",
		"font_face_font",
		RelationExtracted, "content-tree",
		"container_label_cascading_style_sheet",
		RelationExtracted, "content-tree",
		"design_layer_output_device",
		RelationExtracted, "page describe",
		"page_component_metadata",
		RelationExtracted, "content-tree",
		"page_container_label",

		RelationSampleNeeded, "No stored rows are available for this relation family; a representative sample row is needed to extract its mapping",
		"component_field", "component_message", "component_hyperlink", "component_internal_role",
		"editable_property_field", "editable_property_function", "editable_property_internal_role",
		"variable_lookup_value", "data_file_variable", "page_message_template", "library_component_template",
		"library_component_message_type", "library_component_field", "library_component_hyperlink",
		"library_component_internal_role", "page_template_barcode", "page_template_variable", "template_barcode",
		"template_variable", "page_search_key", "library_component_search_key", "page_template_named_color",
		"template_named_color", "page_color_family", "library_component_color_family", "page_template_color_family",
		"template_color_family", "template_font",
	)
}

func relationCoverageEntries(values ...any) map[string]RelationCoverageEvidence {
	entries := make(map[string]RelationCoverageEvidence)
	for i := 0; i < len(values); {
		status, ok := values[i].(RelationCoverageStatus)
		if !ok || i+1 >= len(values) {
			panic("relation coverage manifest must start each group with status and surface")
		}
		surface, ok := values[i+1].(string)
		if !ok {
			panic("relation coverage manifest surface must be a string")
		}
		i += 2
		for i < len(values) {
			kind, ok := values[i].(string)
			if !ok {
				break
			}
			if _, exists := entries[kind]; exists {
				panic("duplicate relation coverage manifest kind: " + kind)
			}
			entries[kind] = RelationCoverageEvidence{Surface: surface, Status: status}
			i++
		}
	}
	return entries
}
