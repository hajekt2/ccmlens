package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

var applicationDirectVariableColumnRefs = []contentTreeColumnRef{
	{Column: "CUSTVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_customer_variable"},
	{Column: "CUSTKEYVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_customer_key_variable"},
	{Column: "DOCINCVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_document_include_variable"},
	{Column: "DOCSORTVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_document_sort_variable"},
	{Column: "APPTITLEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_title_variable"},
	{Column: "CUSTOUTNAMEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_customer_output_name_variable"},
	{Column: "DOCOUTNAMEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_document_output_name_variable"},
	{Column: "PAGEOUTNAMEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_page_output_name_variable"},
	{Column: "JURISDICTVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "application_jurisdiction_variable"},
}

type contentTreeResourceRefLookup struct {
	lookup func(Store, context.Context, *ApplicationContentTree, contentTreeResourceOwners) ([]ObjectRef, error)
	target func(*ApplicationContentTree) *[]ObjectRef
}

func runContentTreeResourceRefLookups(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners, lookups []contentTreeResourceRefLookup) error {
	for _, lookup := range lookups {
		refs, err := lookup.lookup(s, ctx, result, owners)
		if err != nil {
			return err
		}
		target := lookup.target(result)
		*target = mergeObjectRefs(*target, refs)
	}
	return nil
}

var contentTreeInitialResourceRefLookups = []contentTreeResourceRefLookup{
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Applications, "APPLICATION", applicationDirectVariableColumnRefs)
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Documents, "DOCUMENT", []contentTreeColumnRef{
				{Column: "PTVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "document_paper_type_variable"},
				{Column: "MSGINCVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "document_message_include_variable"},
				{Column: "PARAINCVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "document_paragraph_include_variable"},
				{Column: "ID_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "document_id_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Documents, "DOCUMENT", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "document_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Documents, "DOCUMENT", []contentTreeColumnRef{
				{Column: "BACKPAGE_OI", Kind: "page", TargetTable: "MESSAGE", Role: "document_back_page"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessages },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Pages, "MESSAGE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "page_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Pages, "MESSAGE", []contentTreeColumnRef{
				{Column: "ID_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_id_variable"},
				{Column: "PAPERTYPE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_paper_type_variable"},
				{Column: "HYPERLINK_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_hyperlink_variable"},
				{Column: "ACCESS_LANG_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_accessibility_language_variable"},
				{Column: "WEIGHT_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_weight_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Paragraphs, "MESSAGE", []contentTreeColumnRef{
				{Column: "ID_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "paragraph_id_variable"},
				{Column: "PAPERTYPE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "paragraph_paper_type_variable"},
				{Column: "HYPERLINK_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "paragraph_hyperlink_variable"},
				{Column: "ACCESS_LANG_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "paragraph_accessibility_language_variable"},
				{Column: "WEIGHT_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "paragraph_weight_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Pages, "MESSAGE", []contentTreeColumnRef{
				{Column: "INIT_FUNCTION_OI", Kind: "function", TargetTable: "EFUNCTION", Role: "page_init_function"},
				{Column: "VALIDATE_FUNC_OI", Kind: "function", TargetTable: "EFUNCTION", Role: "page_validate_function"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Paragraphs, "MESSAGE", []contentTreeColumnRef{
				{Column: "INIT_FUNCTION_OI", Kind: "function", TargetTable: "EFUNCTION", Role: "paragraph_init_function"},
				{Column: "VALIDATE_FUNC_OI", Kind: "function", TargetTable: "EFUNCTION", Role: "paragraph_validate_function"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Sections, "SECTION", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "section_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Paragraphs, "MESSAGE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "paragraph_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeColumnRefs(ctx, messageOwners, "MESSAGE", []contentTreeColumnRef{
				{Column: "PAPERTYPE_OI", Kind: "paper_type", TargetTable: "E_PAPERTYPE", Role: "message_paper_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedPaperTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeColumnRefs(ctx, messageOwners, "MESSAGE", []contentTreeColumnRef{
				{Column: "STYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "message_style_sheet"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedStyleSheets },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeColumnRefs(ctx, messageOwners, "MESSAGE", []contentTreeColumnRef{
				{Column: "MESSAGETYPE_OI", Kind: "message_type", TargetTable: "MESSAGETYPE", Role: "message_message_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Sections, "SECTION", []contentTreeColumnRef{
				{Column: "MESSTYPE_OI", Kind: "message_type", TargetTable: "MESSAGETYPE", Role: "section_message_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.OutputQueues, "OUTPUT_QUEUE", []contentTreeColumnRef{
				{Column: "FILENAMEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_filename_variable"},
				{Column: "RECORDPREFIXVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_record_prefix_variable"},
				{Column: "CHANGEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_change_variable"},
				{Column: "REPNAMEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_report_filename_variable"},
				{Column: "DEL_TO_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_to_variable"},
				{Column: "DEL_FROM_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_from_variable"},
				{Column: "DEL_SUB_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_subject_variable"},
				{Column: "DEL_CC_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_cc_variable"},
				{Column: "DEL_BCC_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_bcc_variable"},
				{Column: "DEL_ATTACH_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_queue_delivery_attachment_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.DataFiles, "EX_DATAFILE", []contentTreeColumnRef{
				{Column: "KEYVARIABLE_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "data_file_key_variable"},
				{Column: "XSL_FILE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "data_file_xsl_file_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.OutputQueues, "OUTPUT_QUEUE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "output_queue_rule"},
				{Column: "BREAK_RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "output_queue_break_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.DataFiles, "EX_DATAFILE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "data_file_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Campaigns, "CAMPAIGN", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "campaign_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.OutputQueues, "OUTPUT_QUEUE", []contentTreeColumnRef{
				{Column: "REPORTFILE_OI", Kind: "data_file", TargetTable: "EX_DATAFILE", Role: "output_queue_report_file"},
				{Column: "SORTFILE_OI", Kind: "data_file", TargetTable: "EX_DATAFILE", Role: "output_queue_sort_file"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedDataFiles },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.OutputQueues, "OUTPUT_QUEUE", []contentTreeColumnRef{
				{Column: "PRINTER_OI", Kind: "output_device", TargetTable: "OUTDEV", Role: "output_queue_output_device"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedOutputDevices },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedDesignLayers), RelationTable: "DESIGN_X_OUTDEV", Kind: "output_device", TargetTable: "OUTDEV", Role: "design_layer_output_device"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedOutputDevices },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			// The paper-slot read follows relation TN152 -> TN151 from each selected device.
			// Historical owner versions are not owners.
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedOutputDevices), RelationTable: "OUTDEV_X_BINCONT", Kind: "bin_content", TargetTable: "BIN_CONTENTS", Role: "output_device_bin_content"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedBinContents },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedOutputDevices), "OUTDEV", []contentTreeColumnRef{
				{Column: "PDFOPENPWVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_device_pdf_open_password_variable"},
				{Column: "PDFEDITPWVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_device_pdf_edit_password_variable"},
				{Column: "XSL_FILE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_device_xsl_file_variable"},
				{Column: "PASSTHRU_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "output_device_passthrough_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedOutputDevices), "OUTDEV", []contentTreeColumnRef{
				{Column: "LDDATAFILE_OI", Kind: "data_file", TargetTable: "EX_DATAFILE", Role: "output_device_live_data_file"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedDataFiles },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: owners.OutputQueues, RelationTable: "OUTPUT_Q_X_MESSAGE", Kind: "message", TargetTable: "MESSAGE", Role: "output_queue_message"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessages },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: owners.Campaigns, RelationTable: "CAMPAIGN_X_MESSAGE", Kind: "message", TargetTable: "MESSAGE", Role: "campaign_message"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessages },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: owners.OutputQueues, RelationTable: "OUTQ_X_INSERTER", Kind: "inserter", TargetTable: "INSERT_DEVICE", Role: "output_queue_inserter"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedInserters },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			// The declared scalar INSERTER_OI and OUTQ_X_INSERTER above
			// are separate queue edges; neither implies global membership.
			return s.contentTreeColumnRefs(ctx, owners.OutputQueues, "OUTPUT_QUEUE", []contentTreeColumnRef{
				{Column: "INSERTER_OI", Kind: "inserter", TargetTable: "INSERT_DEVICE", Role: "output_queue_inserter_direct"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedInserters },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedInserters), "INSERT_DEVICE", []contentTreeColumnRef{
				{Column: "WEIGHT_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "inserter_weight_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: owners.OutputQueues, RelationTable: "OUTPUT_Q_X_BANNER", Kind: "banner_page", TargetTable: "BANNER_PAGE", Role: "output_queue_banner"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedBannerPages },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedBannerPages), "BANNER_PAGE", []contentTreeColumnRef{
				{Column: "PAGE_OI", Kind: "message", TargetTable: "MESSAGE", Role: "banner_page_page"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessages },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedBannerPages), "BANNER_PAGE", []contentTreeColumnRef{
				{Column: "CHANGEVAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "banner_page_change_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedBannerPages), "BANNER_PAGE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "banner_page_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.PageTemplates, "PAGETEMPLATE", []contentTreeColumnRef{
				{Column: "PAPERTYPE_OI", Kind: "paper_type", TargetTable: "E_PAPERTYPE", Role: "page_template_paper_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedPaperTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.PageTemplates, "PAGETEMPLATE", []contentTreeColumnRef{
				{Column: "PAPERTYPE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "page_template_paper_type_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.PageTemplates, "PAGETEMPLATE", []contentTreeColumnRef{
				{Column: "STYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "page_template_style_sheet"},
				{Column: "DEFSTYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "page_template_default_style_sheet"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedStyleSheets },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.PageTemplates, "PAGETEMPLATE", []contentTreeColumnRef{
				{Column: "MESSAGETYPE_OI", Kind: "message_type", TargetTable: "MESSAGETYPE", Role: "page_template_message_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Templates, "E_TEMPLATE", []contentTreeColumnRef{
				{Column: "STYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "template_style_sheet"},
				{Column: "DEFSTYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "template_default_style_sheet"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedStyleSheets },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, owners.Templates, "E_TEMPLATE", []contentTreeColumnRef{
				{Column: "MESSAGETYPE_OI", Kind: "message_type", TargetTable: "MESSAGETYPE", Role: "template_message_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Pages, "page_message_template", "template", "page_message_template"),
				storageResourceRelation(owners.Libraries, "library_component_template", "template", "library_component_template"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedTemplates },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_message_type", "message_type", "library_component_message_type"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Templates, "template_variable", "variable", "template_variable"),
				storageResourceRelation(owners.PageTemplates, "page_template_variable", "variable", "page_template_variable"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Pages, "page_message_type", "message_type", "page_message_type"),
				storageResourceRelation(owners.Paragraphs, "page_message_type", "message_type", "paragraph_message_type"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes },
	},
}

var contentTreeSupportResourceRefLookups = []contentTreeResourceRefLookup{
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(messageOwners, "page_style", "style", "message_style"),
				storageResourceRelation(owners.PageTemplates, "page_template_style", "style", "page_template_style"),
				storageResourceRelation(owners.Libraries, "library_component_style", "style", "library_component_style"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedStyles },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Pages, "page_barcode", "barcode", "page_barcode"),
				storageResourceRelation(owners.PageTemplates, "page_template_barcode", "barcode", "page_template_barcode"),
				storageResourceRelation(owners.Templates, "template_barcode", "barcode", "template_barcode"),
				storageResourceRelation(owners.Libraries, "library_component_barcode", "barcode", "library_component_barcode"),
				storageResourceRelation(objectRefsToObjectVersions(result.ReferencedInserters), "inserter_barcode", "barcode", "inserter_barcode"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedBarcodes },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Pages, "page_search_key", "search_key", "page_search_key"),
				storageResourceRelation(owners.Libraries, "library_component_search_key", "search_key", "library_component_search_key"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedSearchKeys },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(messageOwners, "page_named_color", "named_color", "message_named_color"),
				storageResourceRelation(owners.PageTemplates, "page_template_named_color", "named_color", "page_template_named_color"),
				storageResourceRelation(owners.Templates, "template_named_color", "named_color", "template_named_color"),
				storageResourceRelation(owners.Libraries, "library_component_named_color", "named_color", "library_component_named_color"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedNamedColors },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(messageOwners, "page_color_family", "color_family", "message_color_family"),
				storageResourceRelation(owners.PageTemplates, "page_template_color_family", "color_family", "page_template_color_family"),
				storageResourceRelation(owners.Templates, "template_color_family", "color_family", "template_color_family"),
				storageResourceRelation(owners.Libraries, "library_component_color_family", "color_family", "library_component_color_family"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedColorFamilies },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedNamedColors), "NAMED_COLOR", []contentTreeColumnRef{
				{Column: "COLOR_FAMILY_OI", Kind: "color_family", TargetTable: "COLOR_FAMILY", Role: "named_color_color_family"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedColorFamilies },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			// A message the closure carries without the hierarchy placing it stores its
			// fonts in the same MESSAGE_X_FONT rows.
			messageOwners = append(messageOwners, contentTreeUnenteredMessageOwners(result, owners)...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(messageOwners, "page_font", "font", "message_font"),
				storageResourceRelation(owners.PageTemplates, "page_template_font", "font", "page_template_font"),
				storageResourceRelation(owners.Templates, "template_font", "font", "template_font"),
				storageResourceRelation(owners.Libraries, "library_component_font", "font", "library_component_font"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFonts },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			messageOwners := append([]objectVersion{}, owners.Pages...)
			messageOwners = append(messageOwners, owners.Paragraphs...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(messageOwners, "page_container_label", "container_label", "message_container_label"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedContainerLabels },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_variable", "variable", "library_component_variable_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_rule", "rule", "library_component_rule_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_function", "function", "library_component_function_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_field", "field", "library_component_field_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFields },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_hyperlink", "hyperlink_anchor", "library_component_hyperlink_anchor_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedHyperlinkAnchors },
	},
	{
		lookup: func(s Store, ctx context.Context, _ *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				storageResourceRelation(owners.Libraries, "library_component_internal_role", "internal_role", "library_component_internal_role_reference"),
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedInternalRoles },
	},
	{
		// The fonts and named colours a style sheet's STYLE_USE rows register.
		//
		// A style's bullet font is a second font column on the same row, not a
		// second reference to FONT_OI: a style stores a bullet font in BULLETFONT_OI
		// alone, which is the font style describe reports as that style's bullet font
		// and the one object where-used --kind font names the style sheet for. Reading
		// FONT_OI alone left that font out of the tree.
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedStyleSheets), RelationTable: "STYLE_USE", TargetColumn: "FONT_OI", Kind: "font", TargetTable: "FONT", Role: "style_sheet_font"},
				{Owners: objectRefsToObjectVersions(result.ReferencedStyleSheets), RelationTable: "STYLE_USE", TargetColumn: "BULLETFONT_OI", Kind: "font", TargetTable: "FONT", Role: "style_sheet_bullet_font"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFonts },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedStyleSheets), RelationTable: "STYLE_USE", TargetColumn: "COLOR", Kind: "named_color", TargetTable: "NAMED_COLOR", Role: "style_sheet_named_color"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedNamedColors },
	},
}

// designLayerRuleBound is how many design layers one walk may read before it
// stops claiming it read them all, the same bound the design state's own
// design-wide catalogs use.
const designLayerRuleBound = designmodel.MaxObjectDiscoveryLimit

// contentTreeDesignLayerRules adds the rule a design layer stores to the rules
// this walk carries, for every design layer the design holds rather than only
// the ones a component names.
//
// A design layer's rule is carried by every package of the design, not only the
// packages whose application names that layer. A closure that reached a design
// layer only through a component that names it would publish, for an application
// whose pages name no such layer, a document missing that rule and everything
// the rule calls.
//
// The rules are merged before the dependency closure runs, so the functions and
// variables each rule names follow the same relation reads every other rule's do.
func (s Store) contentTreeDesignLayerRules(ctx context.Context, result *ApplicationContentTree) error {
	if s.readModel == nil {
		return fmt.Errorf("design layer rules require the shared read model")
	}
	mode := designmodel.ModeLatest
	if s.approvedOnly() {
		mode = designmodel.ModeApproved
	}
	layers, _, err := DiscoverObjects(ctx, s.readModel, ObjectDiscoverySpec{
		Kind: "design_layer", Table: "DESIGN_LAYER", NameColumn: "NAME", HasVersion: true, HasStatus: true,
	}, "", string(mode), designLayerRuleBound)
	if err != nil {
		return fmt.Errorf("read the design layers this mode selects: %w", err)
	}
	if len(layers) >= designLayerRuleBound {
		return fmt.Errorf("DESIGN_LAYER holds at least %d rows this mode selects and the bounded read stops there, so the walk cannot claim it read every layer's rule", designLayerRuleBound)
	}
	owners := make([]objectVersion, 0, len(layers))
	for _, layer := range layers {
		if layer.Version == nil {
			continue
		}
		owners = append(owners, objectVersion{OI: layer.OI, Version: *layer.Version})
	}
	refs, err := s.contentTreeColumnRefs(ctx, owners, "DESIGN_LAYER", []contentTreeColumnRef{
		{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "design_layer_rule"},
	})
	if err != nil {
		return err
	}
	result.ReferencedRules = mergeObjectRefs(result.ReferencedRules, refs)
	return nil
}

var contentTreeDesignLayerResourceRefLookups = []contentTreeResourceRefLookup{
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedDesignLayers), "DESIGN_LAYER", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "design_layer_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
}

var contentTreeDependencyResourceRefLookups = []contentTreeResourceRefLookup{
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedVariables), RelationTable: "E_VAR_X_E_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "variable_dependency"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedVariables), RelationTable: "E_VAR_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "variable_function_dependency"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedVariables), "E_VARIABLE", []contentTreeColumnRef{
				{Column: "LOOKUPKEY_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "lookup_key_variable"},
				{Column: "LOOKUPOUT_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "lookup_output_variable"},
				{Column: "PDFPAGENUM_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "pdf_page_number_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, objectRefsToObjectVersions(result.ReferencedVariables), "E_VARIABLE", []contentTreeColumnRef{
				{Column: "VALFUNC_OI", Kind: "function", TargetTable: "EFUNCTION", Role: "variable_validation_function"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedFunctions), RelationTable: "EFUNC_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "function_variable_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedFunctions), RelationTable: "EFUNC_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "function_call_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedFunctions), RelationTable: "EFUNC_X_FILE", Kind: "data_file", TargetTable: "EX_DATAFILE", Role: "function_file_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedDataFiles },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedRules), RelationTable: "LIBRARYRULE_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "rule_variable_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedRules), RelationTable: "LIBRARYRULE_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "rule_function_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions },
	},
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedDataFiles), RelationTable: "EX_DATAFILE_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "data_file_variable_reference"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	// The variables a data file's layout binds.
	//
	// The bindings live in the layout tables: DATAAREA for a record file,
	// XMLAREA for an XML or JSON one, one row per mapped field with the variable
	// it fills in VARIABLE_OI. EX_DATAFILE_X_VAR is read as well.
	//
	// A mapped variable is part of the application, not an outside object it
	// happens to name: a data file attached to an application brings its whole
	// field list into the design, and a package built from the application
	// carries every one of those variables.
	//
	// Owners are both routes to a data file, the same pair snapshotInventories
	// publishes: the application's own attached files and the ones reached
	// through queues, functions, and metadata.
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			dataFiles := append(append([]objectVersion(nil), owners.DataFiles...),
				objectRefsToObjectVersions(result.ReferencedDataFiles)...)
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: dataFiles, RelationTable: "DATAAREA", TargetColumn: "VARIABLE_OI",
					Kind: "variable", TargetTable: "E_VARIABLE", Role: "data_file_record_variable"},
				{Owners: dataFiles, RelationTable: "XMLAREA", TargetColumn: "VARIABLE_OI",
					Kind: "variable", TargetTable: "E_VARIABLE", Role: "data_file_xml_variable"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables },
	},
	// A MESSAGE object the closure carries without the hierarchy placing it still
	// names its rule in its own RULE_OI. A placed page or paragraph gets that column
	// read under its placement, as page_rule or paragraph_rule; this names the rule by
	// the row that stores it. The owners are the message references the other entries
	// here resolved minus the ones the traversal entered, which is how a message
	// reached only from an output queue or a campaign is included: the walk enters
	// only some of the pages, and the rules belong to the messages that are left. The
	// page template such a row names in PGTEMPLATE_OI is read earlier, by
	// contentTreeUnenteredOwnerRefs, because that template's components have to be read
	// before the late-owner round this entry belongs to.
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeColumnRefs(ctx, contentTreeUnenteredMessageOwners(result, owners), "MESSAGE", []contentTreeColumnRef{
				{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "message_rule"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules },
	},
}

// contentTreeLateResourceRefLookups reads the one relation whose owners are known
// only after every other pass has published what that relation names.
//
// OUTDEV_X_PAPER holds the paper slots of a BIN_CONTENTS row: one row per slot, each
// naming the E_PAPERTYPE that slot prints. Those rows are the bin contents' own
// children, and the two readers that serve this relation say so: object describe
// lists the rows under role bin_content_paper_type, and
// `object where-used --kind paper_type` names the bin content under it. The tree
// reaches the bin content through the output device that selected it, so a paper
// no page or message names joins the content tree and the state that pairs with
// a compiled package only through this read.
//
// Position is what makes the read additive, because mergeObjectRefs keeps the first
// entry for an object: this runs after the hierarchy's resolved pointers, the placed
// page's and page template's PAPERTYPE_OI, and the carried message's media, so each
// paper those routes named keeps the role they published.
//
// Moving the read beside the device that selected the bin content renames papers
// that a placed message already publishes as message_paper_type, so it stays in
// the late-owner round instead.
var contentTreeLateResourceRefLookups = []contentTreeResourceRefLookup{
	{
		lookup: func(s Store, ctx context.Context, result *ApplicationContentTree, _ contentTreeResourceOwners) ([]ObjectRef, error) {
			return s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
				{Owners: objectRefsToObjectVersions(result.ReferencedBinContents), RelationTable: "OUTDEV_X_PAPER", Kind: "paper_type", TargetTable: "E_PAPERTYPE", Role: "bin_content_paper_type"},
			})
		},
		target: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedPaperTypes },
	},
}
