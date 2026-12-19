package exstream

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// ObjectKindClassification identifies how a registered repository object table
// participates in the user-facing Design object model.
type ObjectKindClassification string

// DescriptionEvidence identifies where an object's user-facing description
// comes from: a DXF identity, relational columns only, or no direct DXF form.
type DescriptionEvidence string

const (
	ObjectKindStandaloneObject     ObjectKindClassification = "standalone-object"
	ObjectKindEmbeddedStructure    ObjectKindClassification = "embedded-structure"
	ObjectKindRelation             ObjectKindClassification = "relation"
	ObjectKindContentBoundary      ObjectKindClassification = "content-boundary"
	ObjectKindAdministrativeSystem ObjectKindClassification = "administrative/system"

	DescriptionEvidenceDXFIdentity    DescriptionEvidence = "dxf-identity"
	DescriptionEvidenceRelationalOnly DescriptionEvidence = "relational-only"
	DescriptionEvidenceNoDirectDXF    DescriptionEvidence = "no-direct-dxf"
)

// ObjectKindManifestEntry classifies one table registered as an object family
// by repository coverage. DescribeCommand is set only when the family has a
// direct, user-facing describe surface. A table that holds several published
// kinds lists one command per kind, separated by " / ".
type ObjectKindManifestEntry struct {
	Kind            string                   `json:"kind"`
	Table           string                   `json:"table"`
	Classification  ObjectKindClassification `json:"classification"`
	Rationale       string                   `json:"rationale"`
	DescribeCommand string                   `json:"describe_command,omitempty"`
	Evidence        DescriptionEvidence      `json:"description_evidence"`
}

// DescribeCommandFor returns the command that describes kind. A row that covers
// several kinds carries one command per kind, so a published kind names a
// command a reader can run; a row carrying one command answers for every kind.
func (entry ObjectKindManifestEntry) DescribeCommandFor(kind string) string {
	for _, command := range strings.Split(entry.DescribeCommand, " / ") {
		if command == kind+" describe" {
			return command
		}
	}
	return entry.DescribeCommand
}

// PublishedKinds returns one entry per published kind the row carries. A row
// that names one command per kind publishes each of them under the kind the
// command names, so every entry names a command a shell runs; a row carrying
// one command answers for the row's own kind.
func (entry ObjectKindManifestEntry) PublishedKinds() []ObjectKindManifestEntry {
	commands := strings.Split(entry.DescribeCommand, " / ")
	published := make([]ObjectKindManifestEntry, 0, len(commands))
	for _, command := range commands {
		row := entry
		if len(commands) > 1 {
			row.Kind = strings.TrimSuffix(command, " describe")
		}
		row.DescribeCommand = command
		published = append(published, row)
	}
	return published
}

var objectKindManifest = []ObjectKindManifestEntry{
	identityObjectKind(designmodel.KindApplication, "app describe"),
	identityObjectKind(designmodel.KindDocument, "document describe"),
	identityObjectKind("page_or_paragraph", "page describe / paragraph describe"),
	identityObjectKind(designmodel.KindSection, "section describe"),
	embeddedObjectKind("component", "COMPONENT", "Implementation structure interpreted through its owning page, paragraph, or other design object."),
	relationObjectKind("component_variable_relation", "COMPONENT_X_VAR", "Relation rows connect embedded components to variables and are exposed through their owners."),
	identityObjectKind(designmodel.KindVariable, "variable describe"),
	embeddedObjectKind("variable_default_value", "E_DEFAULT_VALUE", "Default values are described as part of their owning variable."),
	relationalIdentityObjectKind(designmodel.KindRule, "rule describe"),
	identityObjectKind(designmodel.KindLibraryComponent, "librarycomponent describe"),
	identityObjectKind(designmodel.KindFunction, "function describe"),
	identityObjectKind(designmodel.KindFormField, "field describe"),
	standaloneObjectKind("hyperlink_anchor", "HYPERLINK_ANCHOR", "hyperlinkanchor describe"),
	relationalIdentityObjectKind(designmodel.KindEditableProperty, "editableproperty describe"),
	identityObjectKind(designmodel.KindDataFile, "datafile describe"),
	embeddedObjectKind("data_file_layout", "XMLLAYOUT", "Layout rows are described as part of their owning data file."),
	identityObjectKind(designmodel.KindOutputQueue, "outputqueue describe"),
	identityObjectKind(designmodel.KindOutputDevice, "outputdevice describe"),
	identityObjectKind(designmodel.KindBinContent, "bincontent describe"),
	standaloneObjectKind("folder", "FOLDER", "folder describe"),
	embeddedObjectKind("page_frame", "PAGEFRAME", "Page frames are described as part of their owning page."),
	identityObjectKind(designmodel.KindPaperType, "papertype describe"),
	identityObjectKind(designmodel.KindPageTemplate, "pagetemplate describe"),
	identityObjectKind(designmodel.KindMessageTemplate, "template describe"),
	standaloneObjectKind("message_type", "MESSAGETYPE", "messagetype describe"),
	standaloneObjectKind("metadata", "METADATA", "metadata describe"),
	standaloneObjectKind("named_flow", "NAMED_FLOW", "namedflow describe"),
	identityObjectKind(designmodel.KindStylesheet, "stylesheet describe"),
	standaloneRelationalObjectKind("style", "STYLES", "style describe"),
	identityObjectKind(designmodel.KindCascadingStylesheet, "cascadingstylesheet describe"),
	identityObjectKind(designmodel.KindLanguage, "language describe"),
	identityObjectKind(designmodel.KindBannerPage, "bannerpage describe"),
	identityObjectKind(designmodel.KindInserter, "inserter describe"),
	identityObjectKind(designmodel.KindBarcode, "barcode describe"),
	identityObjectKind(designmodel.KindSearchKey, "searchkey describe"),
	identityObjectKind(designmodel.KindDesignLayer, "designlayer describe"),
	identityObjectKind(designmodel.KindNamedColor, "namedcolor describe"),
	standaloneObjectKind("color_family", "COLOR_FAMILY", "colorfamily describe"),
	standaloneRelationalObjectKind("font", "FONT", "font describe"),
	standaloneObjectKind("font_face", "FONTFACE", "fontface describe"),
	identityObjectKind(designmodel.KindCampaign, "campaign describe"),
	standaloneObjectKind("container_label", "CONTAINER_LABEL", "containerlabel describe"),
	standaloneSystemObjectKind(designmodel.KindEmpowerSettings, "object describe --kind empower_settings", "Stored Empower settings owner with its own versioned identity; its twelve owned arrays are read at the exact (OI, VERSION) the mode selects. empower-settings describe needs that pair, so the kind names the shared route a caller can run with a name or an OI."),
	standaloneSystemObjectKind(designmodel.KindLiveTheme, "object describe --kind live_theme", "Stored live theme with its own versioned identity; its LIVE_STYLE rows are read at the exact (OI, VERSION) the mode selects. live-theme describe needs that pair, so the kind names the shared route a caller can run with a name or an OI."),
	standaloneSystemObjectKind(designmodel.KindRegionalSettings, "regional-settings describe", "Typed RegionalSettingsDescription reads stored locale fields; no effective OS defaults are inferred. regional-settings describe is the public stored-fact projection."),
	standaloneSystemObjectKind(designmodel.KindUserEncoding, "encoding describe", "Typed ReadUserEncoding reads headers, exact-version USER_ENCODE_DELTA rows and a referenced BASE_ENCODING; source bytes remain opaque. The description document labels the object encoding, the label that reader publishes."),
	relationObjectKind("user_encoding_delta", "USER_ENCODE_DELTA", "Typed ReadUserEncoding reads exact owner/version deltas in SEQ_NUM order. No stored delta rows are available yet, so its mapping semantics are not established."),
	{
		Kind: "base_encoding", Table: "BASE_ENCODING",
		Classification: ObjectKindContentBoundary, Evidence: DescriptionEvidenceNoDirectDXF,
		Rationale: "Typed ReadUserEncoding reads the referenced base's stored fields and opaque ENCODING_SOURCE bytes; not owned by the user encoding and not a converter implementation.",
	},
}

// standaloneSystemObjectKind classifies a versioned repository-settings family
// that has an identity, a folder and a describe command of its own, but emits no
// element of its own in a DXF export: its stored row, not an exported drawing,
// is the evidence for what it is.
func standaloneSystemObjectKind(kind, describeCommand, rationale string) ObjectKindManifestEntry {
	entry := identityObjectKind(kind, describeCommand)
	entry.Evidence = DescriptionEvidenceNoDirectDXF
	entry.Rationale = rationale
	return entry
}

func identityObjectKind(kind, describeCommand string) ObjectKindManifestEntry {
	identityKind := kind
	if kind == "page_or_paragraph" {
		identityKind = designmodel.KindPage
	}
	identity, ok := designmodel.KindIdentityForKind(identityKind)
	if !ok {
		// An absent identity cannot select a physical table. Every projected
		// public family resolves one.
		return standaloneObjectKind(kind, "", describeCommand)
	}
	return standaloneObjectKind(kind, identity.Table, describeCommand)
}

func relationalIdentityObjectKind(kind, describeCommand string) ObjectKindManifestEntry {
	entry := identityObjectKind(kind, describeCommand)
	entry.Evidence = DescriptionEvidenceRelationalOnly
	return entry
}

func standaloneObjectKind(kind, table, describeCommand string) ObjectKindManifestEntry {
	return ObjectKindManifestEntry{
		Kind:            kind,
		Table:           table,
		Classification:  ObjectKindStandaloneObject,
		Rationale:       "User-facing Design object with an independent identity.",
		DescribeCommand: describeCommand,
		Evidence:        DescriptionEvidenceDXFIdentity,
	}
}

func standaloneRelationalObjectKind(kind, table, describeCommand string) ObjectKindManifestEntry {
	entry := standaloneObjectKind(kind, table, describeCommand)
	entry.Evidence = DescriptionEvidenceRelationalOnly
	return entry
}

func embeddedObjectKind(kind, table, rationale string) ObjectKindManifestEntry {
	return ObjectKindManifestEntry{
		Kind:           kind,
		Table:          table,
		Classification: ObjectKindEmbeddedStructure,
		Rationale:      rationale,
		Evidence:       DescriptionEvidenceNoDirectDXF,
	}
}

func relationObjectKind(kind, table, rationale string) ObjectKindManifestEntry {
	return ObjectKindManifestEntry{
		Kind:           kind,
		Table:          table,
		Classification: ObjectKindRelation,
		Rationale:      rationale,
		Evidence:       DescriptionEvidenceNoDirectDXF,
	}
}

// objectKindForTable names the --kind a caller typed to reach table, read from
// the manifest the object commands list their kinds from, so a message about an
// absent object speaks the vocabulary of the request and not of the schema. A
// table that holds several published kinds names them all.
func objectKindForTable(table string) string {
	var kinds []string
	for _, entry := range objectKindManifest {
		if entry.Classification != ObjectKindStandaloneObject || entry.Table != table {
			continue
		}
		for _, published := range entry.PublishedKinds() {
			kinds = append(kinds, published.Kind)
		}
	}
	if len(kinds) == 0 {
		return strings.ToLower(table)
	}
	return strings.Join(kinds, " or ")
}

// ObjectKindManifest returns a copy of the authoritative object-family
// registry so callers cannot mutate repository coverage behavior.
func ObjectKindManifest() []ObjectKindManifestEntry {
	return append([]ObjectKindManifestEntry(nil), objectKindManifest...)
}
