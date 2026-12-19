package catalog

import "github.com/hajekt2/ccmlens/internal/payload"

// Table identity is shared format knowledge; versioning remains repository policy.
var tableNumbers, _ = payload.ObjectTypeMappings()

// counterOnlyTables are the tables whose format class keeps a TABLECONTROL
// counter that the catalog lists under no table number: the locale (class 20).
// The catalog resolves the number to the table, but the table carries no
// TableNumber, so every kind rule keyed on one is unchanged.
var counterOnlyTables = map[string]int{"REGIONAL_SETTINGS": 20}

// These are the version-less object tables. Other OI-keyed tables have unknown
// object versioning.
var versionlessTables = map[string]struct{}{
	"FOLDER": {}, "SYSTEMTBL": {}, "USERTBL": {}, "GROUPTBL": {},
	"OBJECTLIST": {}, "APPROVAL_STATE": {}, "COLOR_FAMILY": {},
	"CONTAINER_LABEL": {}, "FONT": {}, "FONTFACE": {},
	"HYPERLINK_ANCHOR": {}, "INTERACTIVE_ROLE": {}, "JURISDICTION": {},
	"MESSAGETYPE": {}, "METADATA": {}, "NAMED_FLOW": {}, "STYLES": {},
	"PKG_PROFILE": {}, "PREVIEW_DEFAULT": {}, "EVENT_LOG": {},
	"EAM_LOG": {}, "BASE_ENCODING": {}, "U_LANGUAGE_SCRIPT": {},
}
