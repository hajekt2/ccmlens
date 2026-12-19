package exstream

import "strings"

// ModelReadIdentity reports the input a family's typed read needs.
//
// ModelReadIdentityNameOrOI is a name or OI plus a repository mode, so the read
// performs version selection. ModelReadIdentityExact is an (OI, VERSION) pair,
// so the caller states the version and no selection rule runs.
type ModelReadIdentity string

const (
	ModelReadIdentityNameOrOI ModelReadIdentity = "name-or-oi"
	ModelReadIdentityExact    ModelReadIdentity = "exact"
)

// ModelReadFamily records one object family this build reads through the typed
// design model. The inventory is what makes an unsupported request name its
// reason: a family with a typed read is not described through an owner it does
// not have, and it is not unknown.
//
// This is an inventory, not an admission. Describe is the public command that
// reads a family; it is empty only for a family a later change has not wired
// yet, which keeps that refusal explicit instead of guessed. A family can also
// be a discoverable kind the stored model includes: USER_ENCODING, REGIONAL_SETTINGS,
// LIVE_THEME and EMPOWER_SETTINGS are listed here for their typed read and
// listed by `object kinds` for their stored identity.
type ModelReadFamily struct {
	Kind      string
	Table     string
	ModelRead string
	Identity  ModelReadIdentity
	Describe  string
}

var modelReadFamilies = []ModelReadFamily{
	{Kind: "dictionary", Table: "DICTIONARY", ModelRead: "Model.ReadDictionary", Identity: ModelReadIdentityExact, Describe: "dictionary describe"},
	{Kind: "dlf_key", Table: "DLF_KEY", ModelRead: "Model.ReadDLFKey", Identity: ModelReadIdentityExact, Describe: "dlf-key describe"},
	{Kind: "empower_settings", Table: "EMPOWER_SETTINGS", ModelRead: "Model.LoadInteractiveSettings", Identity: ModelReadIdentityExact, Describe: "empower-settings describe"},
	{Kind: "live_action", Table: "LIVE_ACTION", ModelRead: "Model.ReadLiveAuthoring", Identity: ModelReadIdentityExact, Describe: "live-action describe"},
	{Kind: "live_ctoolbar", Table: "LIVE_CTOOLBAR", ModelRead: "Model.ReadLiveAuthoring", Identity: ModelReadIdentityExact, Describe: "live-toolbar describe"},
	{Kind: "live_settings", Table: "LIVE_SETTINGS", ModelRead: "Model.LoadInteractiveSettings", Identity: ModelReadIdentityExact, Describe: "live-settings describe"},
	{Kind: "live_theme", Table: "LIVE_THEME", ModelRead: "Model.ReadLiveAuthoring", Identity: ModelReadIdentityExact, Describe: "live-theme describe"},
	{Kind: "live_uinterface", Table: "LIVE_UINTERFACE", ModelRead: "Model.ReadLiveAuthoring", Identity: ModelReadIdentityExact, Describe: "live-interface describe"},
	{Kind: "regional_settings", Table: "REGIONAL_SETTINGS", ModelRead: "Model.RegionalSettingsDescription", Identity: ModelReadIdentityNameOrOI, Describe: "regional-settings describe"},
	{Kind: "user_encoding", Table: "USER_ENCODING", ModelRead: "Model.UserEncodingDescription", Identity: ModelReadIdentityNameOrOI, Describe: "encoding describe"},
	{Kind: "approval_proc", Table: "APPROVAL_PROC", ModelRead: "Model.ReadApprovalProcess", Identity: ModelReadIdentityExact, Describe: "approval-proc describe"},
	{Kind: "color_table", Table: "COLOR_TABLE", ModelRead: "Model.ReadColorTable", Identity: ModelReadIdentityExact, Describe: "color-table describe"},
	// The design-pack group: one owner row plus the child arrays the catalog
	// links to it by OWNER_OI and OWNER_VERSION. Every one takes an exact
	// (OI, VERSION): this reader applies no name-to-version selection rule to
	// these four tables.
	{Kind: "connector", Table: "CONNECTOR", ModelRead: "Model.ReadConnector", Identity: ModelReadIdentityExact, Describe: "connector describe"},
	{Kind: "recipient_profile", Table: "RECIPIENT_PROFILE", ModelRead: "Model.ReadRecipientProfile", Identity: ModelReadIdentityExact, Describe: "recipient-profile describe"},
	{Kind: "resource_pack", Table: "RESOURCE_PACK", ModelRead: "Model.ReadResourcePack", Identity: ModelReadIdentityExact, Describe: "resource-pack describe"},
	{Kind: "tag_set", Table: "TAG_SET", ModelRead: "Model.ReadTagSet", Identity: ModelReadIdentityExact, Describe: "tag-set describe"},
}

// ModelReadFamilyFor resolves a kind name to its inventory entry. Names are
// matched case-insensitively, the way the discovery surface matches its kinds.
func ModelReadFamilyFor(kind string) (ModelReadFamily, bool) {
	name := strings.ToLower(strings.TrimSpace(kind))
	for _, family := range modelReadFamilies {
		if family.Kind == name {
			return family, true
		}
	}
	return ModelReadFamily{}, false
}
