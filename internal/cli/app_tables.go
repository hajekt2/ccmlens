package cli

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func validVersionMode(mode string) bool {
	return mode == "latest" || mode == "approved"
}

func appVersionsTable(items []exstream.ApplicationVersion) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Name,
			intString(item.OI),
			displayVersionString(item.DisplayVersion, item.Version),
			item.StatusLabel,
			countString(item.Status),
			item.FolderOI,
			item.FolderPath,
			item.CheckoutUser,
			item.LastEdited,
		})
	}
	return output.Table{
		Columns: []string{"NAME", "OI", "VERSION", "STATUS", "STATUS_CODE", "FOLDER_OI", "FOLDER_PATH", "CHECKOUT_USER", "LAST_EDITED"},
		Rows:    rows,
	}
}

func appDescriptionTable(value exstream.ApplicationDescription) output.Table {
	app := value.Application
	rows := [][]string{
		{"application", app.Name, intString(app.OI), displayVersionString(app.DisplayVersion, app.Version), app.StatusLabel, app.FolderPath, app.VersionDescription},
		{"approved", app.ApprovedBy, "", "", "", "", app.Approved},
		{"published", app.PublishedBy, "", "", "", "", app.LastPublished},
	}
	if app.DefaultPublishFile != "" {
		rows = append(rows, []string{"default_publish_file", app.DefaultPublishFile, "", "", "", "", ""})
	}
	addProperty := func(name, value string) {
		if value != "" {
			rows = append(rows, []string{"property", name, "", "", "", "", value})
		}
	}
	addProperty("default_locale", displayCodeLabel(app.LocaleOI, app.LocaleName))
	addProperty("document_source", displayCodeLabel(app.DocumentSource, app.DocumentSourceLabel))
	addProperty("break_type", displayCodeLabel(app.BreakType, app.BreakTypeLabel))
	addProperty("weight_units", displayCodeLabel(app.WeightUnits, app.WeightUnitsLabel))
	addProperty("weight_breaks", strings.Join(app.WeightBreaks, ","))
	addProperty("campaign_sorts", strings.Join(app.CampaignSorts, ","))
	addProperty("campaign_ascending", strings.Join(app.CampaignAscending, ","))
	addProperty("page_count_method", displayCodeLabel(app.PageCountMethod, app.PageCountMethodLabel))
	addProperty("allow_must_go", displayCodeLabel(app.AllowMustGo, app.AllowMustGoLabel))
	addProperty("document_footnotes", displayCodeLabel(app.DocumentFootnotes, app.DocumentFootnotesOn))
	addProperty("target_flow", displayCodeLabel(app.TargetFlow, app.TargetFlowLabel))
	addProperty("duplicate_footnotes", displayCodeLabel(app.DuplicateFootnotes, app.DuplicateFootnotesOn))
	addProperty("use_first_queue", displayCodeLabel(app.UseFirstQueue, app.UseFirstQueueLabel))
	addProperty("quickfix_status", displayCodeLabel(app.QuickfixStatus, app.QuickfixStatusLabel))
	addProperty("quickfix_version", app.QuickfixVersion)
	addProperty("resource_pack_oi", app.ResourcePackOI)
	addProperty("cas_template_id", app.CASTemplateID)
	addProperty("banner_counting", displayCodeLabel(app.BannerCounting, app.BannerCountingLabel))
	addProperty("ld_packaging", displayCodeLabel(app.LDPackaging, app.LDPackagingLabel))
	addProperty("einsert_vars", displayCodeLabel(app.EInsertVars, app.EInsertVarsLabel))
	addProperty("bsig_on_menu", displayCodeLabel(app.BSignOnMenu, app.BSignOnMenuLabel))
	addProperty("bsig_history", displayCodeLabel(app.BSignHistory, app.BSignHistoryLabel))
	addProperty("package_all_chars", displayCodeLabel(app.PackageAllChars, app.PackageAllCharsLabel))
	addProperty("end_tags_revert", displayCodeLabel(app.EndTagsRevert, app.EndTagsRevertLabel))
	addProperty("body_size", app.BodySize)
	addProperty("id_size", app.IDSize)
	addProperty("ref_size", app.RefSize)
	addProperty("body_bold", app.BodyBold)
	addProperty("id_bold", app.IDBold)
	addProperty("ref_bold", app.RefBold)
	addProperty("body_italic", app.BodyItalic)
	addProperty("id_italic", app.IDItalic)
	addProperty("ref_italic", app.RefItalic)
	addProperty("tagged_text_oi", app.TaggedTextOI)
	addProperty("live_iv_document_oi", app.LiveIVDocumentOI)
	addProperty("default_form_field_oi", app.DefaultFormFieldOI)
	addProperty("tc_preview_pointer", applicationPreviewPointerValue(app))
	for _, warning := range value.Warnings {
		rows = append(rows, []string{"warning", "unmapped_enum", "", "", "", "", warning})
	}
	for _, ref := range value.VariableRefs {
		rows = append(rows, []string{"variable:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range value.MetadataRefs {
		rows = append(rows, []string{"metadata:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range value.MetadataVariables {
		rows = append(rows, []string{"variable:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", "metadata"})
	}
	for _, ref := range value.ApplicationVars {
		rows = append(rows, []string{"application_variable", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), applicationVariableValue(ref)})
	}
	for _, ref := range value.Documents {
		value := graphObjectValue(ref)
		if ref.SectionCount != 0 {
			value = joinNonEmpty("sections="+intString(ref.SectionCount), value)
		}
		rows = append(rows, []string{"document", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.PageCount), value})
	}
	for _, ref := range value.OutputQueues {
		rows = append(rows, []string{"output_queue", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), graphObjectValue(ref)})
	}
	for _, ref := range value.DataFiles {
		rows = append(rows, []string{"data_file", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), graphObjectValue(ref)})
	}
	for _, ref := range value.StyleSheets {
		rows = append(rows, []string{"style_sheet", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), graphObjectValue(ref)})
	}
	for _, ref := range value.PaperTypes {
		rows = append(rows, []string{"paper_type", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), graphObjectValue(ref)})
	}
	for _, ref := range value.Campaigns {
		rows = append(rows, []string{"campaign", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), graphObjectValue(ref)})
	}
	for _, ref := range value.InteractiveViews {
		rows = append(rows, []string{"interactive_view", ref.Name, intString(firstNonZero(ref.OI, ref.RefOI)), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", boolString(ref.IsDefault)})
	}
	for _, ref := range value.AuthorViews {
		rows = append(rows, []string{"author_view", ref.Name, intString(firstNonZero(ref.OI, ref.RefOI)), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", applicationViewValue(ref)})
	}
	for _, ref := range value.IncludedApps {
		rows = append(rows, []string{"included_application", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", graphObjectValue(ref)})
	}
	for _, ref := range value.IncludedByApps {
		rows = append(rows, []string{"included_by_application", ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, intString(ref.Seq), "dxf_element=" + ref.DXFElement})
	}
	appendApplicationArchiveRows(&rows, value.SearchKeys, value.BarcodePrefixes)
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "FOLDER_PATH", "VALUE"},
		Rows:    rows,
	}
}

func graphSummaryTable(graph exstream.ApplicationGraph) output.Table {
	rows := [][]string{
		{"application", graph.Application.Name, intString(graph.Application.OI), displayVersionString(graph.Application.DisplayVersion, graph.Application.Version), graph.Application.StatusLabel, "", joinNonEmpty(applicationConfigSummary(graph.Application), graphDependencySummary(graph.Summary))},
	}
	for _, item := range graph.Documents {
		value := graphObjectValue(item)
		if item.SectionCount != 0 {
			value = joinNonEmpty("sections="+intString(item.SectionCount), value)
		}
		rows = append(rows, []string{"document", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.PageCount), value})
	}
	for _, item := range graph.OutputQueues {
		rows = append(rows, []string{"output_queue", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.DataFiles {
		rows = append(rows, []string{"data_file", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.Variables {
		rows = append(rows, []string{"variable", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, ref := range graph.VariableRefs {
		rows = append(rows, []string{"variable:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", "application_property"})
	}
	for _, ref := range graph.MetadataRefs {
		rows = append(rows, []string{"metadata:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", ""})
	}
	for _, ref := range graph.MetadataVariables {
		rows = append(rows, []string{"variable:" + ref.Role, ref.Name, intString(ref.OI), displayVersionString(ref.DisplayVersion, ref.Version), ref.StatusLabel, "", "metadata"})
	}
	for _, item := range graph.StyleSheets {
		rows = append(rows, []string{"style_sheet", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.PaperTypes {
		rows = append(rows, []string{"paper_type", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.Campaigns {
		rows = append(rows, []string{"campaign", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.InteractiveViews {
		rows = append(rows, []string{"interactive_view", item.Name, intString(firstNonZero(item.OI, item.RefOI)), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), boolString(item.IsDefault)})
	}
	for _, item := range graph.AuthorViews {
		rows = append(rows, []string{"author_view", item.Name, intString(firstNonZero(item.OI, item.RefOI)), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), applicationViewValue(item)})
	}
	for _, item := range graph.IncludedApps {
		rows = append(rows, []string{"included_application", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), graphObjectValue(item)})
	}
	for _, item := range graph.IncludedByApps {
		rows = append(rows, []string{"included_by_application", item.Name, intString(item.OI), displayVersionString(item.DisplayVersion, item.Version), item.StatusLabel, intString(item.Seq), "dxf_element=" + item.DXFElement})
	}
	appendApplicationArchiveRows(&rows, graph.SearchKeys, graph.BarcodePrefixes)
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "SEQ_OR_PAGES", "VALUE_OR_SECTIONS"},
		Rows:    rows,
	}
}

func graphDependencySummary(summary exstream.ApplicationGraphSummary) string {
	parts := []string{
		"direct_dependencies=" + countString(int64(summary.DirectDependencies)),
		"documents=" + countString(int64(summary.Documents)),
		"output_queues=" + countString(int64(summary.OutputQueues)),
		"data_files=" + countString(int64(summary.DataFiles)),
		"variables=" + countString(int64(summary.Variables)),
	}
	if summary.VariableRefs > 0 {
		parts = append(parts, "variable_refs="+countString(int64(summary.VariableRefs)))
	}
	if summary.Metadata > 0 {
		parts = append(parts, "metadata="+countString(int64(summary.Metadata)))
	}
	if summary.MetadataVariables > 0 {
		parts = append(parts, "metadata_variables="+countString(int64(summary.MetadataVariables)))
	}
	if summary.StyleSheets > 0 {
		parts = append(parts, "style_sheets="+countString(int64(summary.StyleSheets)))
	}
	if summary.PaperTypes > 0 {
		parts = append(parts, "paper_types="+countString(int64(summary.PaperTypes)))
	}
	if summary.Campaigns > 0 {
		parts = append(parts, "campaigns="+countString(int64(summary.Campaigns)))
	}
	if summary.InteractiveViews > 0 {
		parts = append(parts, "interactive_views="+countString(int64(summary.InteractiveViews)))
	}
	if summary.AuthorViews > 0 {
		parts = append(parts, "author_views="+countString(int64(summary.AuthorViews)))
	}
	if summary.IncludedApps > 0 {
		parts = append(parts, "included_applications="+countString(int64(summary.IncludedApps)))
	}
	if summary.IncludedByApps > 0 {
		parts = append(parts, "included_by_applications="+countString(int64(summary.IncludedByApps)))
	}
	if summary.SearchKeys > 0 {
		parts = append(parts, "search_keys="+countString(int64(summary.SearchKeys)))
	}
	if summary.BarcodePrefixes > 0 {
		parts = append(parts, "barcode_prefixes="+countString(int64(summary.BarcodePrefixes)))
	}
	if summary.UnresolvedRefs > 0 {
		parts = append(parts, "unresolved_refs="+countString(int64(summary.UnresolvedRefs)))
	}
	if summary.LifecycleFindings > 0 {
		parts = append(parts, "lifecycle_findings="+countString(int64(summary.LifecycleFindings)))
	}
	return strings.Join(parts, "; ")
}

func appendApplicationArchiveRows(rows *[][]string, searchKeys []exstream.ApplicationSearchKey, prefixes []exstream.ApplicationBarcodePrefix) {
	for _, item := range searchKeys {
		*rows = append(*rows, []string{"search_key", item.Name, "", "", "", intString(item.Seq), applicationSearchKeyValue(item)})
	}
	for _, item := range prefixes {
		name := ""
		oi := item.RefOI
		if item.ContainerLabel != nil {
			name = item.ContainerLabel.Name
			oi = item.ContainerLabel.OI
		}
		*rows = append(*rows, []string{"barcode_prefix", name, intString(oi), "", "", intString(item.Seq), applicationBarcodePrefixValue(item)})
	}
}

func applicationSearchKeyValue(item exstream.ApplicationSearchKey) string {
	parts := []string{"dxf_element=" + item.DXFElement}
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, name+"="+value)
		}
	}
	add("type", displayCodeLabel(item.KeyTypeCode, item.KeyType))
	add("placement", displayCodeLabel(item.PlacementCode, item.Placement))
	add("pdl", displayCodeLabel(item.PDLCode, item.PDL))
	add("method", displayCodeLabel(item.MethodCode, item.Method))
	add("timing", displayCodeLabel(item.TimingCode, item.Timing))
	add("which_pages", displayCodeLabel(item.WhichPagesCode, item.WhichPages))
	add("where_include", displayCodeLabel(item.WhereIncludeCode, item.WhereInclude))
	add("static_value", item.StaticValue)
	parts = append(parts, "not_create_empty="+boolString(item.NotCreateEmpty), "include_banners="+boolString(item.IncludeBanners))
	for _, ref := range []struct {
		name string
		ref  *exstream.ObjectRef
	}{
		{"variable", item.Variable},
		{"page", item.Page},
		{"library_search_key", item.LibrarySearchKey},
		{"output_queue", item.OutputQueue},
	} {
		if ref.ref != nil {
			add(ref.name, objectRefValue(*ref.ref))
		}
	}
	return strings.Join(parts, "; ")
}

func applicationBarcodePrefixValue(item exstream.ApplicationBarcodePrefix) string {
	parts := []string{"default=" + boolString(item.IsDefault)}
	if item.ContainerLabel != nil {
		parts = append(parts, "container_label="+objectRefValue(*item.ContainerLabel))
	}
	if item.OutputDevice != nil {
		parts = append(parts, "output_device="+objectRefValue(*item.OutputDevice))
	}
	return strings.Join(parts, "; ")
}

func applicationConfigSummary(app exstream.ApplicationProperties) string {
	var parts []string
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, name+"="+value)
		}
	}
	add("folder", app.FolderPath)
	add("default_locale", displayCodeLabel(app.LocaleOI, app.LocaleName))
	add("document_source", displayCodeLabel(app.DocumentSource, app.DocumentSourceLabel))
	add("break_type", displayCodeLabel(app.BreakType, app.BreakTypeLabel))
	add("page_count_method", displayCodeLabel(app.PageCountMethod, app.PageCountMethodLabel))
	add("allow_must_go", displayCodeLabel(app.AllowMustGo, app.AllowMustGoLabel))
	add("document_footnotes", displayCodeLabel(app.DocumentFootnotes, app.DocumentFootnotesOn))
	add("target_flow", displayCodeLabel(app.TargetFlow, app.TargetFlowLabel))
	add("use_first_queue", displayCodeLabel(app.UseFirstQueue, app.UseFirstQueueLabel))
	add("ld_packaging", displayCodeLabel(app.LDPackaging, app.LDPackagingLabel))
	add("tc_preview_pointer", applicationPreviewPointerValue(app))
	return strings.Join(parts, "; ")
}

func applicationPreviewPointerValue(app exstream.ApplicationProperties) string {
	if app.TCPreviewPointer != nil {
		return joinNonEmpty(refNameValue(app.TCPreviewPointer.Name, app.TCPreviewPointerOI), objectRefValue(*app.TCPreviewPointer))
	}
	return refNameValue(app.TCPreviewPointerName, app.TCPreviewPointerOI)
}

func joinNonEmpty(values ...string) string {
	var parts []string
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, "; ")
}
