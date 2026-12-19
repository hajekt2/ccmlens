package exstream

import (
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// SupportUsage is the families that use one object kind: the rows behind the
// used_by_objects list describe publishes, the component columns behind
// used_by_components, and the page-frame columns behind used_by_page_frames.
//
// Table is the kind's own stored table, kept here because seven of these kinds
// are not in the identity registry, so nothing else says where the kind
// is stored.
type SupportUsage struct {
	Table             string
	UsedBy            []SupportObjectUse
	ComponentUsedBy   []string
	LayoutFrameUsedBy []LayoutFrameUseOption
	// AppliedValues names the one kind whose users describe reads through an
	// applied-value list rather than a reference family: a metadata declaration
	// is used by every object that carries a value for it, and no column names
	// the declaration.
	AppliedValues bool
}

// declared reports whether a kind publishes at least one used-by family. It is
// the one reason `object where-used` and `object list --unused` refuse a kind: a
// kind whose describe reports no user has no answer to give.
func (u SupportUsage) declared() bool {
	return len(u.UsedBy) > 0 || len(u.ComponentUsedBy) > 0 || len(u.LayoutFrameUsedBy) > 0 || u.AppliedValues
}

// supportUsageByKind is the one declaration of the use families of every kind
// `object where-used` serves that has no walk of its own. The describe
// commands fill their used-by options from here and the where-used walk reads
// here, so a direct user describe names is a direct user where-used names. A kind
// absent from this table publishes no used-by family, which is the cause both
// commands refuse it on.
var supportUsageByKind = map[string]SupportUsage{
	"application": {Table: "APPLICATION", UsedBy: []SupportObjectUse{
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_APPL", Role: "included_by_application"}}},
	"banner_page": {Table: "BANNER_PAGE", UsedBy: []SupportObjectUse{
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", RelationTable: "OUTPUT_Q_X_BANNER", Role: "output_queue_banner"}}},
	"barcode": {Table: "E_BARCODE", UsedBy: []SupportObjectUse{
		storageObjectUse("page_barcode", "page", "message_barcode"),
		storageObjectUse("library_component_barcode", "library_component", "library_component_barcode"),
		storageObjectUse("page_template_barcode", "page_template", "page_template_barcode"),
		storageObjectUse("template_barcode", "template", "template_barcode"),
		storageObjectUse("inserter_barcode", "inserter", "inserter_barcode")}},
	"bin_content": {Table: "BIN_CONTENTS", UsedBy: []SupportObjectUse{
		{Kind: "output_device", Table: "OUTDEV", RelationTable: "OUTDEV_X_BINCONT", Role: "output_device_bin_content"}}},
	"campaign": {Table: "CAMPAIGN", UsedBy: []SupportObjectUse{
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_CAMPAIGN", Role: "application_campaign"},
		{Kind: "campaign", Table: "CAMPAIGN", Column: "CAMPAIGN_OI", Role: "used_as_previous_campaign"}}},
	"cascading_stylesheet": {Table: "CASCADING_STYLE", UsedBy: []SupportObjectUse{
		{Kind: "container_label", Table: "CONTAINER_LABEL", RelationTable: "CONTAINERLBL_X_CSS", Role: "container_label_cascading_style_sheet"}}},
	"color_family": {Table: "COLOR_FAMILY", UsedBy: []SupportObjectUse{
		{Kind: "named_color", Table: "NAMED_COLOR", Column: "COLOR_FAMILY_OI", Role: "color_family_named_color"},
		storageObjectUse("page_color_family", "page", "page_color_family"),
		storageObjectUse("library_component_color_family", "library_component", "library_component_color_family"),
		storageObjectUse("page_template_color_family", "page_template", "page_template_color_family"),
		storageObjectUse("template_color_family", "template", "template_color_family")}},
	"container_label": {Table: "CONTAINER_LABEL", UsedBy: []SupportObjectUse{
		storageObjectUse("page_container_label", "page", "page_container_label"),
		// The three application columns registered at CONTAINER_LABEL.
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_EMPDESIGN", Role: "application_interactive_view"},
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_COMDESPREV", RelationColumn: "REF_OI", Role: "application_author_view"},
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_BCAPRE", RelationColumn: "REF_OI", Role: "application_barcode_prefix"},
		{Kind: "output_device", Table: "OUTDEV", Column: "CONTAINER_LABEL_OI", Role: "output_device_container_label"}}},
	"editable_property": {Table: "EDITABLE_PROPERTY", UsedBy: []SupportObjectUse{
		{Kind: "document", Table: "DOCUMENT", Column: "EDITABLE_PROP_OI", Role: "document_editable_property"},
		{Kind: "page_or_paragraph", Table: "MESSAGE", Column: "EDITABLE_PROP_OI", Role: "message_editable_property"},
		{Kind: "section", Table: "SECTION", Column: "EDITABLE_PROP_OI", Role: "section_editable_property"}}},
	"font": {Table: "FONT", UsedBy: []SupportObjectUse{
		storageObjectUse("page_font", "page", "page_font"),
		storageObjectUse("library_component_font", "library_component", "library_component_font"),
		storageObjectUse("page_template_font", "page_template", "page_template_font"),
		storageObjectUse("template_font", "template", "template_font"),
		{Kind: "font_face", Table: "FONTFACE", RelationTable: "FONTFACE_X_FONT", Role: "font_face_font"},
		{Kind: "barcode", Table: "E_BARCODE", Column: "FONT_OI", Role: "barcode_font"},
		{Kind: "barcode", Table: "E_BARCODE", Column: "HRIFONT_OI", Role: "barcode_hri_font"},
		{Kind: "style_sheet", Table: "STYLE_SHEET", RelationTable: "STYLE_USE", RelationColumn: "FONT_OI", Role: "style_sheet_font"},
		{Kind: "style_sheet", Table: "STYLE_SHEET", RelationTable: "STYLE_USE", RelationColumn: "BULLETFONT_OI", Role: "style_sheet_bullet_font"}}},
	// Empower settings are used by the output device that opens with them (the one
	// reference registered against EMPOWER_SETTINGS).
	"empower_settings": {Table: "EMPOWER_SETTINGS", UsedBy: []SupportObjectUse{
		{Kind: "output_device", Table: "OUTDEV", Column: "EMPOWERSETTINGS_OI", Role: "output_device_empower_settings"}}},
	"form_field": {Table: "FORM_FIELD", UsedBy: []SupportObjectUse{
		storageObjectUse("library_component_field", "library_component", "library_component_field_reference")}},
	"hyperlink_anchor": {Table: "HYPERLINK_ANCHOR", UsedBy: []SupportObjectUse{
		storageObjectUse("library_component_hyperlink", "library_component", "library_component_hyperlink_anchor_use")}},
	"inserter": {Table: "INSERT_DEVICE", UsedBy: []SupportObjectUse{
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", RelationTable: "OUTQ_X_INSERTER", Role: "output_queue_inserter"}}},
	"language": {Table: "E_LANGUAGE", ComponentUsedBy: []string{"LANGUAGE_OI"},
		LayoutFrameUsedBy: []LayoutFrameUseOption{{Column: "LANGUAGE_OI", Role: "language"}}},
	// A live theme is used by the Interactive settings that select it as their
	// default theme, by the theme list those settings own, and by the default theme
	// each of their group rows stores - the seven entries registered against
	// LIVE_THEME.
	"live_theme": {Table: "LIVE_THEME", UsedBy: []SupportObjectUse{
		{Kind: "empower_settings", Table: "EMPOWER_SETTINGS", Column: "DEFTHEME_OI", Role: "empower_settings_default_theme"},
		{Kind: "empower_settings", Table: "EMPOWER_SETTINGS", RelationTable: "EMSET_X_LDTHM", Role: "empower_settings_theme"},
		{Kind: "empower_settings", Table: "EMPOWER_SETTINGS", RelationTable: "EMSET_X_GROUP", RelationColumn: "DEFTHEME_OI", Role: "empower_settings_group_default_theme"},
		{Kind: "live_settings", Table: "LIVE_SETTINGS", Column: "DEFTHEME_OI", Role: "live_settings_default_theme"},
		{Kind: "live_settings", Table: "LIVE_SETTINGS", RelationTable: "LDSET_X_LDTHM", Role: "live_settings_theme"},
		{Kind: "live_settings", Table: "LIVE_SETTINGS", RelationTable: "LDSET_X_GROUP", RelationColumn: "DEFTHEME_OI", Role: "live_settings_group_default_theme"},
		// A package profile lists objects by number, so the row's class term decides
		// whether that number names a theme at all.
		{Kind: "package_profile", Table: "PKG_PROFILE", RelationTable: "PKG_PROF_OBJECTS", Role: "package_profile_theme",
			TypeColumn: "TABLE_NUM", TypeValues: liveThemeClassTerms()}}},
	"message_template": {Table: "E_TEMPLATE", UsedBy: []SupportObjectUse{
		{Kind: "page", Table: "MESSAGE", Column: "TEMPLATE_OI", Role: "page_message_template"},
		storageObjectUse("page_message_template", "page", "page_message_template")},
		LayoutFrameUsedBy: []LayoutFrameUseOption{{Column: "TEMPLATE_OI", Role: "message_template"}}},
	"message_type": {Table: "MESSAGETYPE", UsedBy: []SupportObjectUse{
		{Kind: "section", Table: "SECTION", Column: "MESSTYPE_OI", Role: "section_message_type"},
		{Kind: "page", Table: "MESSAGE", Column: "MESSAGETYPE_OI", Role: "page_message_type"},
		storageObjectUse("page_message_type", "page", "page_message_type_reference"),
		{Kind: "page_template", Table: "PAGETEMPLATE", Column: "MESSAGETYPE_OI", Role: "page_template_message_type"},
		{Kind: "template", Table: "E_TEMPLATE", Column: "MESSAGETYPE_OI", Role: "template_message_type"}},
		LayoutFrameUsedBy: []LayoutFrameUseOption{{Column: "MESSAGETYPE_OI", Role: "message_type"}}},
	"metadata": {Table: "METADATA", AppliedValues: true},
	"named_color": {Table: "NAMED_COLOR", UsedBy: []SupportObjectUse{
		storageObjectUse("page_named_color", "page", "page_named_color"),
		storageObjectUse("library_component_named_color", "library_component", "library_component_named_color"),
		storageObjectUse("page_template_named_color", "page_template", "page_template_named_color"),
		storageObjectUse("template_named_color", "template", "template_named_color")}},
	"named_flow": {Table: "NAMED_FLOW", ComponentUsedBy: []string{"NAMEDFLOW_OI"},
		LayoutFrameUsedBy: []LayoutFrameUseOption{{Column: "NAMEDFLOW_OI", Role: "named_flow"}}},
	"output_device": {Table: "OUTDEV", UsedBy: []SupportObjectUse{
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "PRINTER_OI", Role: "output_queue_output_device"},
		{Kind: "design_layer", Table: "DESIGN_LAYER", RelationTable: "DESIGN_X_OUTDEV", Role: "design_layer_output_device"},
		// These three columns name this device, not the output queue that shares
		// their number: APPLICATION.TC_PREVIEW_PNTR_OI, APPL_X_BCAPRE.OUTPUT_OI and
		// APPL_X_COMDESPREV.OUTPUT_OI.
		{Kind: "application", Table: "APPLICATION", Column: "TC_PREVIEW_PNTR_OI", Role: "application_tc_preview_pointer"},
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_BCAPRE", RelationColumn: "OUTPUT_OI", Role: "application_barcode_prefix_output_device"},
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_COMDESPREV", RelationColumn: "OUTPUT_OI", Role: "application_author_view_output_device"}}},
	"paper_type": {Table: "E_PAPERTYPE", UsedBy: []SupportObjectUse{
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_PAPERTYPE", Role: "application_paper_type"},
		{Kind: "bin_content", Table: "BIN_CONTENTS", RelationTable: "OUTDEV_X_PAPER", Role: "bin_content_paper_type"},
		{Kind: "page", Table: "MESSAGE", Column: "PAPERTYPE_OI", Role: "page_paper_type"},
		{Kind: "page_template", Table: "PAGETEMPLATE", Column: "PAPERTYPE_OI", Role: "page_template_paper_type"}},
		LayoutFrameUsedBy: []LayoutFrameUseOption{{Column: "PAPERTYPE_OI", Role: "paper_type"}}},
	// A regional setting is used by the application that composes in it and by the
	// system row that states the repository's default - the two references
	// registered against REGIONAL_SETTINGS.
	"regional_settings": {Table: "REGIONAL_SETTINGS", UsedBy: []SupportObjectUse{
		{Kind: "application", Table: "APPLICATION", Column: "LOCALE_OI", Role: "application_locale"},
		{Kind: "system", Table: "SYSTEMTBL", Column: "LOCALE_OI", Role: "system_locale"}}},
	"search_key": {Table: "E_LIBSEARCHKEY", UsedBy: []SupportObjectUse{
		storageObjectUse("page_search_key", "page", "page_search_key"),
		storageObjectUse("library_component_search_key", "library_component", "library_component_search_key"),
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_SEARCHKEY", RelationColumn: "LIBSEARCHKEY_OI", Role: "application_search_key"}}},
	// A user encoding is used by the data file and the output device that read
	// through it and by the variable that imports through it - the columns
	// registered against USER_ENCODING - plus the older file table and the font map
	// the same read checks.
	"user_encoding": {Table: "USER_ENCODING", UsedBy: []SupportObjectUse{
		{Kind: "data_file", Table: "EX_DATAFILE", Column: "USER_ENCODING_OI", Role: "data_file_user_encoding"},
		{Kind: "data_file", Table: "E_DATAFILE", Column: "USER_ENCODING_OI", Role: "data_file_user_encoding"},
		{Kind: "variable", Table: "E_VARIABLE", Column: "IMPORT_ENCODING_OI", Role: "variable_import_encoding"},
		{Kind: "output_device", Table: "OUTDEV", Column: "USER_ENCODING_OI", Role: "output_device_user_encoding"},
		// A font map row belongs to the font face that holds it (catalog FONTMAP1:
		// FONTFACE.OI to FONTMAP.OWNER_OI), so the face is the user it names.
		{Kind: "font_face", Table: "FONTFACE", RelationTable: "FONTMAP", RelationColumn: "USER_ENCODING_OI", Role: "font_face_user_encoding"}}},
	"style": {Table: "STYLES", UsedBy: []SupportObjectUse{
		{Kind: "style_sheet", Table: "STYLE_SHEET", RelationTable: "STYLE_USE", RelationColumn: "STYLE_OI", Role: "style_sheet_style"},
		storageObjectUse("page_style", "page", "page_style_reference"),
		storageObjectUse("library_component_style", "library_component", "library_component_style_reference"),
		storageObjectUse("page_template_style", "page_template", "page_template_style_reference")}},
}

// liveThemeClassTerms names the class term that says a row of the polymorphic
// package-profile object list points at a live theme: the table number the
// catalog carries for LIVE_THEME, which is the term registered as the row filter
// on that column. A profile row that holds another class holds a
// different object that merely shares the theme's number.
func liveThemeClassTerms() []int64 {
	identity, ok := designmodel.KindIdentityForKind(designmodel.KindLiveTheme)
	if !ok || !identity.HasTableNumber {
		panic("LIVE_THEME has no registered table number")
	}
	return []int64{int64(identity.TableNumber)}
}

// supportUsedBy returns the declared used-by families of one kind. A kind with no
// declaration has no used-by list, so asking for one is a defect in this build
// rather than a repository fact, and it fails where the answer is built instead
// of publishing an empty list that reads as no users.
func supportUsedBy(kind string) []SupportObjectUse {
	usage, held := supportUsageByKind[strings.ToLower(strings.TrimSpace(kind))]
	if !held {
		panic("kind " + kind + " declares no used-by family")
	}
	return usage.UsedBy
}

// supportUsageForKind resolves one kind's declared families. A kind without a
// family answers ok=false, and that is the cause both commands refuse it on.
func supportUsageForKind(kind string) (SupportUsage, bool) {
	usage, held := supportUsageByKind[strings.ToLower(strings.TrimSpace(kind))]
	if !held || !usage.declared() {
		return SupportUsage{}, false
	}
	return usage, true
}

// SupportUsageKinds returns, in publication order, the kinds that declare a
// used-by family. A caller derives what it serves from here so no second list of
// kinds can disagree with the families themselves.
func SupportUsageKinds() []string {
	kinds := make([]string, 0, len(supportUsageByKind))
	for kind, usage := range supportUsageByKind {
		if usage.declared() {
			kinds = append(kinds, kind)
		}
	}
	sort.Strings(kinds)
	return kinds
}

// supportUsageTable returns the stored table of a kind that declares a used-by
// family, for the kinds the identity registry does not carry.
func supportUsageTable(kind string) string {
	usage, held := supportUsageByKind[strings.ToLower(strings.TrimSpace(kind))]
	if !held {
		return ""
	}
	return usage.Table
}
