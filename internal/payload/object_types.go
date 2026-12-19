package payload

// objectTypes records TABLECONTROL numbers and package report labels by
// number. A missing table or label is deliberate: repository tables and
// reported catalog classes have different populations. This list is the one
// source of TABLECONTROL numbers; labels come from the package report. Report
// order, public kind aliases, and admission policies stay with callers.
//
// Two numbers have no class-list label and are named here: an E_TEMPLATE row
// maps to TABLECONTROL row 23, and a FORM_FIELD row maps to TABLECONTROL 256.
// The numbers are not inferred from the class names; the table is only what
// the number counts.
var objectTypes = []struct {
	Number             uint32
	Table, ReportLabel string
}{
	{1, "APPLICATION", ""}, {2, "OUTPUT_QUEUE", "Queue"},
	{3, "BANNER_PAGE", "Banner"}, {4, "E_BARCODE", "Barcode"},
	{6, "CAMPAIGN", "Campaign"}, {10, "DOCUMENT", "Document"},
	{11, "FOLDER", ""}, {13, "FONT", "Font"},
	{14, "FONTFACE", "Font Face"}, {15, "EX_DATAFILE", "File"},
	{17, "INSERT_DEVICE", "Inserter"}, {19, "E_LANGUAGE", "Language"},
	{20, "", "Locale"}, {21, "MESSAGE", "Message"},
	{22, "MESSAGETYPE", "Message Type"}, {23, "E_TEMPLATE", "Message Template"},
	{24, "", "Page"}, {26, "E_PAPERTYPE", "Paper Type"},
	{27, "OUTDEV", "Output"}, {30, "LIBRARYRULE", "Rule"},
	{31, "USERTBL", "Design User"}, {32, "GROUPTBL", "Design Group"},
	{35, "E_VARIABLE", "Variable"}, {43, "COMPONENT_X_VAR", ""},
	{44, "COMPONENT_X_RULE", ""}, {75, "", "Image"},
	{83, "", "Jurisdiction"}, {87, "LIBRARYCOMPONENT", "Components"},
	{94, "", "Multiple-up"}, {96, "STYLES", "Style"},
	{97, "STYLE_SHEET", "Style Sheet"}, {107, "E_LIBSEARCHKEY", "Search Key"},
	{117, "APPROVAL_STATE", ""},
	{141, "COLOR_FAMILY", "Color Family"}, {142, "NAMED_COLOR", "Named Colors"},
	{143, "COLOR_TABLE", "Color Table"}, {148, "DESIGN_LAYER", "Design Layer"},
	{151, "BIN_CONTENTS", ""}, {159, "EFUNCTION", "Function"},
	{172, "OBJECTLIST", ""}, {175, "PAGETEMPLATE", "Page Template"},
	{205, "", "Paragraph"}, {206, "SECTION", "Section"},
	{214, "", "Connector"}, {218, "NAMED_FLOW", "Flow Target"},
	{221, "BASE_ENCODING", "Encodings"}, {223, "USER_ENCODING", "Encodings"},
	{229, "LIVE_THEME", "Theme"}, {231, "", "Action"},
	{232, "", "Settings"}, {239, "COMPONENT_X_FUNC", ""},
	{251, "", "View"}, {256, "FORM_FIELD", "Form Field"},
	{260, "METADATA", "Metadata"},
	{267, "", "Dictionary"}, {270, "EDITABLE_PROPERTY", ""},
	{274, "", "DLF Key"}, {308, "", "Toolbar"},
	{315, "", "Recipient Profile"}, {325, "", "Container Design Label"},
	{328, "CASCADING_STYLE", "Cascading Style Sheet"}, {332, "EMPOWER_SETTINGS", "Settings"},
	{358, "", "Design Pack"},
}

// ObjectTypeMappings returns independent lookup maps for repository tables and
// package report labels. Neither map includes the other source's absent names.
func ObjectTypeMappings() (map[string]int, map[uint32]string) {
	numbers, labels := make(map[string]int), make(map[uint32]string)
	for _, object := range objectTypes {
		if object.Table != "" {
			numbers[object.Table] = int(object.Number)
		}
		if object.ReportLabel != "" {
			labels[object.Number] = object.ReportLabel
		}
	}
	return numbers, labels
}
