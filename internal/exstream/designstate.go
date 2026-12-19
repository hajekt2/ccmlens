package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// The repository's projection onto the canonical design-state contract, so that
// a repository state and a compiled package can be compared in one vocabulary.
// See docs/design-state-contract.md.
//
// It lives here rather than in internal/cli because it is a domain-layer
// projection of a source model onto a shared contract, with no command, no flag
// and no rendering in it. The package side has the symmetric seam in
// internal/pub/designstate.go, and the commands above them keep flag parsing,
// depth selection and table rendering.
//
// # What it reads
//
// It projects ApplicationSnapshot plus the indexed repository reads the
// snapshot traversal deliberately does not fetch, which the caller supplies as
// DesignStateReads. The snapshot is the same deterministic model app report
// renders and app diff compares, and it carries identity, the ordered
// hierarchy, named inventories, decoded wording, and the decode accounting for
// every payload row it touched. No CONTENT decoder runs here.
//
// # Absence is declared, not inferred
//
// Everything this build cannot fill is named in the document's own availability
// list, at document scope where the limit is the reader's and at object scope
// where it varies per object. An unknown payload slice that reached a diff as
// "unchanged" is the failure the whole contract exists to prevent.

// DesignStateReads are the indexed repository reads a design state needs beyond
// the snapshot.
//
// They are one struct rather than five positional parameters because they are
// one thing - what a caller had to go back to the store for - and because a
// caller that omits one is making a statement about the document it produces:
// a nil map is not "no reads yet" but "this document states nothing here", and
// the projection declares that rather than leaving an empty member behind.
//
// Codes is read only at detailed depth. The others are read at both, because an
// object's class, its settings and its edit time are identity rather than
// content.
type DesignStateReads struct {
	// PageTypes is MESSAGE.MSGPAGETYPE for the OIs DesignStateMessageOIs names.
	// The snapshot names such a row by the route it arrived on - page from a
	// document, paragraph from a section, message from an inventory, view from a
	// preview relation - and the contract needs the class the format gives it,
	// which only that column carries. See designstate.ObjectTypeForMessagePageType.
	PageTypes map[int64]int64
	// VariableSettings, DataFiles, LastEdits and Codes are the four indexed reads
	// keyed by the versions the matching DesignState*Versions helper returns.
	VariableSettings map[VariableVersion]VariableSettings
	DataFiles        map[DataFileVersion]DataFileSettings
	// LastEdits carries the families that cannot state a last edit beside the
	// timestamps themselves, because an absent key means two different things
	// and only one of them is this build's gap.
	LastEdits LastEdits
	Codes     map[RepositoryObjectVersion]RepositoryCode
	// RuleNames holds the label of every unnamed rule this document carries whose
	// owner edges resolve to exactly one label, composed the way a package stores
	// it. See Store.RuleLabels. A rule absent from the map stays unnamed and keeps
	// declaring why; a nil map says the caller never asked, which is a different
	// statement again.
	RuleNames map[int64]string
	// SupportCatalogs holds the repository's languages and regional settings.
	// They are read at both depths, because a language's identity and its name
	// are not content, and they are the one inventory in this document that is
	// the repository's rather than the application's: a design composes in a
	// language whether or not the application references it, and a package
	// carries all of them. See designStateSupportCatalogs in
	// designstate_support_catalogs.go for the evidence and the mode rule.
	SupportCatalogs []SnapshotInventoryItem
}

// ReadDesignState fetches the indexed reads a design state needs beyond the
// snapshot.
//
// It is one function because there is one right answer to what a repository
// design state reads, and both the app state command and the app diff command
// call it. Two spellings of one read set is how a document produced by one
// command comes to state something a document produced by the other does not -
// a data file declaring itself unread on one path alone reads as a repository
// that says nothing about its data files rather than as a caller that forgot
// to ask.
//
// Code is fetched only at detailed depth, because it is content. The other four
// are fetched at both depths, because they are identity.
func ReadDesignState(ctx context.Context, store Store, snapshot ApplicationSnapshot,
	depth designstate.Depth) (DesignStateReads, error) {
	if store.readModel == nil {
		return DesignStateReads{}, fmt.Errorf("design-state settings require the shared read model")
	}
	var reads DesignStateReads
	var err error
	if reads.PageTypes, err = store.MessagePageTypes(ctx, DesignStateMessageOIs(snapshot)); err != nil {
		return DesignStateReads{}, err
	}
	if reads.SupportCatalogs, err = store.designStateSupportCatalogs(ctx, snapshot.Mode); err != nil {
		return DesignStateReads{}, err
	}
	if reads.VariableSettings, _, err = VariableSettingsByVersion(ctx, store.readModel,
		DesignStateVariableVersions(snapshot)); err != nil {
		return DesignStateReads{}, err
	}
	if reads.DataFiles, err = store.DataFileSettingsByVersion(ctx,
		DesignStateDataFileVersions(snapshot)); err != nil {
		return DesignStateReads{}, err
	}
	objectVersions := DesignStateObjectVersions(snapshot, reads.SupportCatalogs)
	if reads.LastEdits, err = store.LastEditByObject(ctx, objectVersions); err != nil {
		return DesignStateReads{}, err
	}
	reads.Codes = map[RepositoryObjectVersion]RepositoryCode{}
	if depth.Detailed() {
		if reads.Codes, err = store.CodeByObject(ctx, objectVersions); err != nil {
			return DesignStateReads{}, err
		}
	}
	// Rule labels are identity, like the page types and the edit times, so they
	// are read at both depths. The read is bounded by the rules that need it:
	// a named rule already carries its label, and an application with no
	// unnamed rule runs no query at all.
	if unnamed := designStateUnnamedRuleOIs(snapshot); len(unnamed) > 0 {
		if reads.RuleNames, err = store.RuleLabels(ctx, unnamed, designStateRuleLabelScope(snapshot)); err != nil {
			return DesignStateReads{}, err
		}
	} else {
		reads.RuleNames = map[int64]string{}
	}
	return reads, nil
}

// designStateUnnamedRuleOIs lists the rule ois this document will carry
// without a stored name - the inline rules LIBRARYRULE does not name, whose
// label has to be composed from an owner edge instead.
func designStateUnnamedRuleOIs(snapshot ApplicationSnapshot) []int64 {
	var ois []int64
	for _, item := range snapshot.Inventories.Rules {
		if item.Name == "" && item.OI != 0 {
			ois = append(ois, item.OI)
		}
	}
	return uniqueInt64s(ois)
}

// designStateRuleLabelScope works out which rows a composed rule label may
// name its owner by: the pages, paragraphs and messages this document places,
// the page templates its closure references, and the library components its
// closure uses. See RuleLabelScope for why the component-owner resolution
// needs those populations and nothing wider.
func designStateRuleLabelScope(snapshot ApplicationSnapshot) RuleLabelScope {
	scope := RuleLabelScope{
		MessageOIs:          map[int64]bool{},
		PageTemplateOIs:     map[int64]bool{},
		LibraryComponentOIs: map[int64]bool{},
	}
	for _, oi := range DesignStateMessageOIs(snapshot) {
		scope.MessageOIs[oi] = true
	}
	for _, node := range snapshot.Nodes {
		if node.OI == 0 {
			continue
		}
		switch node.Kind {
		case "view":
			if designStateNodeProperty(node.Properties, "target_table") == "PAGETEMPLATE" {
				scope.PageTemplateOIs[node.OI] = true
			}
		case "component":
			// A component node with an OI names the library component it uses.
			scope.LibraryComponentOIs[node.OI] = true
		}
	}
	for _, item := range snapshot.Inventories.Resources {
		if item.OI == 0 {
			continue
		}
		switch item.Kind {
		case "page_template":
			scope.PageTemplateOIs[item.OI] = true
		case "library_component":
			scope.LibraryComponentOIs[item.OI] = true
		}
	}
	return scope
}

// NewDesignState projects one application snapshot onto the shared contract.
//
// The result is normalized, which is what makes two documents built from the
// same repository byte-identical whatever order the projection happened to
// accumulate in. It is not validated: a caller that is about to write the
// document validates it, and designstate.Encode validates anyway.
//
// The source's mode is taken from the snapshot rather than from the caller, so
// a stored document says which repository state it describes rather than
// leaving a reader to infer it from a timestamp.
func NewDesignState(snapshot ApplicationSnapshot, reads DesignStateReads,
	source designstate.Source, depth designstate.Depth, toolVersion string) designstate.DesignState {

	source.Mode = snapshot.Mode
	subject := designstate.Identity{
		ObjectType: designstate.ObjectTypeApplication,
		Name:       snapshot.Application.Name,
		OI:         snapshot.Application.OI,
		Version:    designstate.VersionFromHundredths(snapshot.Application.Version),
	}
	state := designstate.New(source, subject, depth, designstate.CoverageBoth, toolVersion)

	projection := newDesignStateProjection(depth, snapshot, reads)
	projection.addInventories(snapshot.Inventories, reads.SupportCatalogs)
	state.Nodes = projection.addNodes(snapshot.Nodes)
	if depth.Detailed() {
		projection.addText(snapshot.TextItems)
		projection.addComposedText(snapshot.ComposedText, snapshot.TextItems)
	}
	state.Objects = projection.objects()
	state.Availability = projection.documentAvailability()
	designstate.Normalize(&state)
	return state
}

// DesignStateMessageOIs lists the OIs this document will have to classify
// against MESSAGE.
//
// Only rows that come from that table are asked about, because OI spaces are
// per table and asking about a PAGETEMPLATE row's OI would find an unrelated
// MESSAGE row with the same number. The three routes into the table are a page
// or paragraph placed in the hierarchy, a preview view whose own target table
// says MESSAGE, and a bare reference the resource inventory carries.
func DesignStateMessageOIs(snapshot ApplicationSnapshot) []int64 {
	var ois []int64
	for _, node := range snapshot.Nodes {
		if node.OI == 0 {
			continue
		}
		switch node.Kind {
		case "page", "paragraph":
			ois = append(ois, node.OI)
		case "view":
			if designStateNodeProperty(node.Properties, "target_table") == "MESSAGE" {
				ois = append(ois, node.OI)
			}
		}
	}
	for _, item := range snapshot.Inventories.Resources {
		if item.Kind == "message" && item.OI != 0 {
			ois = append(ois, item.OI)
		}
	}
	return ois
}

func designStateNodeProperty(properties []SnapshotProperty, name string) string {
	for _, property := range properties {
		if property.Name == name {
			return property.Value
		}
	}
	return ""
}

// designStateProjection accumulates the objects the snapshot proves, and the
// reasons a field could not be filled, while the walk runs.
//
// Absence is declared, not inferred, so every place the projection cannot fill
// something records why here rather than leaving an empty member behind. An
// unknown payload slice that reached a diff as "unchanged" is the failure the
// whole contract exists to prevent.
type designStateProjection struct {
	depth designstate.Depth
	// keys keeps first-seen order for reproducibility while building; the
	// contract's own order is imposed by designstate.Normalize.
	keys    []string
	byKey   map[string]*designStateObject
	names   map[string]map[int64]string
	missing map[string]string
	// pageTypes is MESSAGE.MSGPAGETYPE per OI, the column that says which of the
	// three classes that table holds a row belongs to.
	pageTypes map[int64]int64
	// viewTargets is the target table of each preview view, by OI. A view is a
	// role rather than a class: the object behind it is a Message row or a Page
	// Template row, and only its own target table says which, because the two
	// tables number their objects independently.
	viewTargets map[int64]string
	// variableSettings is the settings row of every variable version this
	// document reaches, read in bulk before the walk. A version absent from it
	// is a variable whose row was not read, which the object declares rather
	// than publishing as a variable with no settings.
	variableSettings map[VariableVersion]VariableSettings
	// variableVersionByOI is one version per named variable OI, the same rows
	// the settings population covers. A rule's condition names its variable by
	// OI alone, and rendering that condition needs the one fact the settings
	// row carries: the type that decides how the compared literal is spelled.
	variableVersionByOI map[int64]int64
	// dataFileSettings is the EX_DATAFILE row and its bounded mapping reads for
	// every data file identity this document names. A missing pair is declared
	// on that object's data_file member, not as a document-wide absence.
	dataFileSettings map[DataFileVersion]DataFileSettings
	// lastEdits and codes contain only exact rows returned by the repository
	// population reads. Their presence is tracked separately from an empty value
	// so a missing row can be declared on its own object. lastEdits also carries
	// the families whose table has no EDIT_LASTEDITED column, which is what lets
	// an absent timestamp be declared as the source's limit rather than as this
	// build's.
	lastEdits    LastEdits
	codes        map[RepositoryObjectVersion]RepositoryCode
	metadataRead bool
	// ruleNames holds the composed label of every unnamed rule this read could
	// name. A nil map says the caller never fetched labels, which is a
	// different statement from having fetched them and resolved none.
	ruleNames map[int64]string
}

// designStateObject is one accumulating object and what the projection learned
// about the parts of it that could not be produced.
type designStateObject struct {
	object designstate.Object
	// accounting is the decode accounting of the payload rows this object owns.
	// A partial or unknown row means the wording emitted for it is incomplete,
	// which has to reach the document as an availability declaration.
	accounting ContentPayloadAccounting
	// codeConditionUnavailable states why one rule's condition columns could
	// not be rendered into the body they state, when they could not be. An
	// empty value means the rule published its logic or genuinely stores none,
	// both of which speak for themselves; a filled one becomes the reason on
	// the object's code declaration.
	codeConditionUnavailable string
	// codeFixupUnavailable is a refusal to repair persisted name references,
	// not an empty body or a comparable copy of the raw source column.
	codeFixupUnavailable string
	// The two font flags record a run that named a font whose repository row did
	// not resolve. They are separate because authored and composed wording are
	// separate streams and can contain different runs.
	textFontRowUnresolved     bool
	composedFontRowUnresolved bool
	// unknownRunKind records a run kind the contract has no word for. The run
	// is not emitted and the object's wording is declared incomplete, rather
	// than a word being invented for it.
	unknownRunKind bool
	// blocksUnavailable records a text slice whose runs were available but
	// whose paragraph layout was not. It is separate from the generic payload
	// accounting because the decoder can state a body and its block status as
	// separate facts.
	blocksUnavailable bool
	// textUnavailable bounds an authored paragraph whose drawing tree could
	// not be resolved, independently of its successfully decoded body rows.
	textUnavailable string
	// textBoxKeys are the payload rows whose wording is already attached, so a
	// row reached again through a second placement does not attach it twice.
	textBoxKeys map[string]bool
	// settingsRead records that the population read returned this variable's
	// row. It is not the same as having produced a value: a variable whose row
	// was read and stores nothing any format enumeration names has no settings
	// and no declaration, while one whose row was never read declares them
	// unavailable.
	settingsRead bool
	// dataFileRead records that EX_DATAFILE returned this data file's exact
	// version. It is separate from DataFile being non-nil because the row may
	// legitimately contain no mappings.
	dataFileRead        bool
	dataFileUnavailable []designstate.FieldAvailability
	// repositoryObject is the source table and exact row behind this object.
	// lastEditChecked and codeChecked mean the corresponding population read was
	// applied, even when it returned no value.
	repositoryObject RepositoryObjectVersion
	lastEditChecked  bool
	lastEditRead     bool
	codeChecked      bool
	codeUnavailable  bool
	// settingsUnavailable records individual E_VARIABLE columns the schema did
	// not return. An empty value in a returned column is handled as a source
	// value; only these missing columns are not-decoded.
	settingsUnavailable []designstate.FieldAvailability
	textBoxes           []designstate.TextBox
	// composedText is the composed stream of this object,
	// and composedUnavailable is why there is none. Both are set only for an
	// owner whose stored form is a composition; every other object leaves the
	// member absent and undeclared, which is what says the question does not
	// arise for it.
	composedText        *designstate.TextBox
	composedUnavailable string
	// composedBlocksUnavailable is composed_text's own blocksUnavailable: a
	// composed box whose runs were read and whose paragraph layout was not.
	composedBlocksUnavailable bool
	// composedBlocksUnavailableReason names the structure behind
	// composedBlocksUnavailable where it is not an unread box.
	composedBlocksUnavailableReason string
}

func newDesignStateProjection(depth designstate.Depth, snapshot ApplicationSnapshot,
	reads DesignStateReads) *designStateProjection {

	viewTargets := map[int64]string{}
	for _, node := range snapshot.Nodes {
		if node.Kind == "view" && node.OI != 0 {
			viewTargets[node.OI] = designStateNodeProperty(node.Properties, "target_table")
		}
	}
	// One version per named variable OI, first seen wins: the same filter
	// DesignStateVariableVersions applies, so every version indexed here has a
	// settings row in the population read. A rule's condition rendering looks
	// its variable up here by OI alone, which is all the CONDVAROI column names.
	variableVersionByOI := map[int64]int64{}
	for _, item := range snapshot.Inventories.Variables {
		if item.OI == 0 || item.Name == "" {
			continue
		}
		if _, seen := variableVersionByOI[item.OI]; !seen {
			variableVersionByOI[item.OI] = item.Version
		}
	}
	return &designStateProjection{
		depth:               depth,
		byKey:               map[string]*designStateObject{},
		names:               map[string]map[int64]string{},
		missing:             map[string]string{},
		pageTypes:           reads.PageTypes,
		viewTargets:         viewTargets,
		variableSettings:    reads.VariableSettings,
		variableVersionByOI: variableVersionByOI,
		dataFileSettings:    reads.DataFiles,
		lastEdits:           reads.LastEdits,
		codes:               reads.Codes,
		// A caller that asked for neither edit times nor code did not read this
		// object family at all, which is a different statement from having read it
		// and found nothing. The objects declare the first and stay silent about
		// the second.
		metadataRead: reads.LastEdits.ByObject != nil || reads.Codes != nil,
		ruleNames:    reads.RuleNames,
	}
}

// objectTypeFor names an object's class from the word the snapshot reached it
// by and the identity behind it.
//
// The snapshot's word is the object's role in the traversal, which is the right
// vocabulary for a hierarchy and the wrong one for an inventory paired by
// identity: the same MESSAGE row is a page under a document, a paragraph under
// a section, a message in a resource list, and a view under a preview relation.
// Naming an object by its route would give one design object two words across
// the two sources, so here the route decides only where to look and the stored
// classification decides the word.
//
// A row the classification cannot reach keeps the traversal's word. That is
// honest: it is what this build knows, and inventing a class for a row it never
// read would be the guess the contract exists to avoid.
func (p *designStateProjection) objectTypeFor(kind string, oi int64) string {
	switch kind {
	case "page", "paragraph", "message":
		if objectType, ok := p.messageObjectType(oi); ok {
			return objectType
		}
	case "view":
		switch p.viewTargets[oi] {
		case "PAGETEMPLATE":
			return designstate.ObjectTypePageTemplate
		case "MESSAGE":
			if objectType, ok := p.messageObjectType(oi); ok {
				return objectType
			}
		}
	case "component":
		// A component node carries the OI of the library component it uses, so
		// a component node with an OI names that library component and pairs
		// with the library_component inventory entry for the same OI. A
		// component node without one is inline content of its parent and keeps
		// the neutral word.
		if oi != 0 {
			return designstate.ObjectTypeLibraryComponent
		}
	}
	return designstate.ObjectTypeFromLabel(kind)
}

func (p *designStateProjection) messageObjectType(oi int64) (string, bool) {
	pageType, known := p.pageTypes[oi]
	if !known {
		return "", false
	}
	return designstate.ObjectTypeForMessagePageType(pageType)
}

// object returns the accumulator for one identity, creating it on first sight.
func (p *designStateProjection) object(objectType, name string, oi, version int64) *designStateObject {
	key := designStateObjectKey(objectType, name, oi)
	if existing, ok := p.byKey[key]; ok {
		return existing
	}
	created := &designStateObject{object: designstate.Object{
		Identity: designstate.Identity{ObjectType: objectType, Name: name, OI: oi, Version: version},
	}}
	p.byKey[key] = created
	p.keys = append(p.keys, key)
	return created
}

// designStateObjectKey keys an object by OI where it has one, because the OI is
// the pairing key and two names for one OI are one object under a rename. An
// object with no OI can only be keyed by name.
func designStateObjectKey(objectType, name string, oi int64) string {
	if oi != 0 {
		return objectType + "\x00" + strconv.FormatInt(oi, 10)
	}
	return objectType + "\x00name:" + name
}

func (p *designStateProjection) recordName(objectType string, oi int64, name string) {
	if oi == 0 || name == "" {
		return
	}
	if p.names[objectType] == nil {
		p.names[objectType] = map[int64]string{}
	}
	p.names[objectType][oi] = name
}

// reference builds a reference to another object, naming it from the inventory
// when the inventory holds it. A reference that could not be named still
// carries its OI, and the path it could not fill is declared once for the
// document rather than per run.
func (p *designStateProjection) reference(objectType string, oi int64, fallbackName, unnamedPath string) designstate.Ref {
	name := fallbackName
	if name == "" {
		name = p.names[objectType][oi]
	}
	if name == "" && unnamedPath != "" {
		p.missing[unnamedPath] = "a reference at this path did not resolve to a repository row, so it carries its oi and no name"
	}
	return designstate.Ref{ObjectType: objectType, Name: name, OI: oi}
}

// addInventories records the application's named variable, rule, and resource
// inventories, including campaigns, bin contents and inserters carried by the
// snapshot resource inventory. It runs first because it is also the name index
// every reference below resolves against.
//
// An inventory entry whose OI resolved to no repository row has no name, and no
// object is emitted for it: a reference with no target is not an object this
// state can describe, and inventing a name for one is the guess this repository
// does not make.
//
// Every entry is named before any object is projected, and the two passes are
// not an optimization. A reference resolves its name from that index, and one
// object reads another by OI: a variable states its validation function as a
// VALFUNC_OI, so the function's inventory entry has to be indexed before the
// variable's settings are built. Naming one group as it is reached would leave
// the references to every class that comes later in the list unnamed, and each
// of those would fill the same not-decoded declaration.
func (p *designStateProjection) addInventories(inventories ApplicationSnapshotInventories,
	supportCatalogs []SnapshotInventoryItem) {
	groups := [][]SnapshotInventoryItem{
		inventories.Variables, inventories.Rules, inventories.Functions, inventories.Resources,
		supportCatalogs,
	}
	for _, group := range groups {
		for _, item := range group {
			objectType := p.objectTypeFor(item.Kind, item.OI)
			p.recordName(objectType, item.OI, p.inventoryName(objectType, item))
		}
	}
	for _, group := range groups {
		for _, item := range group {
			objectType := p.objectTypeFor(item.Kind, item.OI)
			name := p.inventoryName(objectType, item)
			if name == "" && !designStateNamelessObjectType(objectType) {
				continue
			}
			object := p.object(objectType, name, item.OI, designstate.VersionFromHundredths(item.Version))
			p.attachRepositoryMetadata(object, item.Kind, item.OI, item.Version, nil)
			if item.Status != "" && !hasDesignStateProperty(object.object.Properties, "status") {
				object.object.Properties = append(object.object.Properties,
					designstate.Property{Name: "status", Value: item.Status})
			}
			// An approved read that could only fill this entry from an
			// unapproved version says so on the object. The version and the
			// status are already here; without the mark a reader would have to
			// infer the difference between "this application uses a WIP
			// object" and "this application's approved state does not exist",
			// and it is the second that fails an Exstream package build.
			if item.ApprovedVersionMissing && !hasDesignStateProperty(object.object.Properties, "approved_version_missing") {
				object.object.Properties = append(object.object.Properties,
					designstate.Property{Name: "approved_version_missing", Value: "true"})
			}
			p.addVariableSettings(object, item)
			p.addDataFile(object, item)
		}
	}
}

// designStateSupportCatalogValuesPath is the object member a language's and a
// regional setting's stored values would reach: the property bag, which is where
// an open set of stored columns goes.
const designStateSupportCatalogValuesPath = "properties"

// designStateSupportCatalogValues is the declaration a language or a regional
// setting carries for the values this document does not state, and nothing for
// any other class.
//
// The reduction is the projection's, not the repository's: `language describe`
// and `regional-settings describe` report the stored formatting and calendar
// columns of both classes, and a package carries none of them, so projecting
// them on this side alone would not make them comparable and would only look as
// though it had.
func designStateSupportCatalogValues(objectType string) []designstate.FieldAvailability {
	switch objectType {
	case designstate.ObjectTypeLanguage, designstate.ObjectTypeLocale:
		return []designstate.FieldAvailability{{
			Path:  designStateSupportCatalogValuesPath,
			State: designstate.NotDecoded,
			Reason: "the " + objectType + " catalog read states identity, version and lifecycle only, " +
				"so the stored formatting and calendar values behind this object are not in this document",
		}}
	}
	return nil
}

// inventoryName is the name an inventory entry gives both the index and its own
// object's identity.
//
// A rule the designer never named still has a label, if one of its
// owner edges resolves to exactly one. Deciding it here - before the object
// exists - makes the label the object's identity, so every reference to the
// rule resolves to it and a diff pairs by name as well as by oi.
func (p *designStateProjection) inventoryName(objectType string, item SnapshotInventoryItem) string {
	name := item.Name
	if name == "" && objectType == designstate.ObjectTypeRule && p.ruleNames != nil {
		name = p.ruleNames[item.OI]
	}
	return name
}

// designStateNamelessObjectType reports whether an inventory item of this class
// is worth emitting without a name.
//
// The guard it relaxes exists because an object with neither an OI nor a name is
// not an object at all. A rule has an OI, and the OI is the pairing key, so the
// name is not what makes it identifiable - it is only what makes it readable.
//
// Rules are the class that needs this. A designer's reusable rule is named and
// most rules are not: the rest are inline rules attached to one place rather than
// shared. Skipping them would drop every unnamed rule object a package
// publishes, and with them every rule body, which is the thing an operator most
// wants compared before a deployment.
func designStateNamelessObjectType(objectType string) bool {
	return objectType == designstate.ObjectTypeRule
}

// addNodes projects the ordered hierarchy and the objects it places.
//
// A node with no OI is a position rather than a separate object - an inline
// component belongs to the paragraph that draws it - so it appears in nodes and
// contributes no object. Emitting one would put an object with no identity into
// an inventory that is paired by identity.
//
// A node's identity carries the object's class, not the role the walk reached it
// by; the role is the node's position in the tree and the properties it carries.
// One design object therefore reads the same everywhere it appears - in nodes,
// in the paths beneath it, and in objects - which is what lets a consumer follow
// a node to the object it places.
func (p *designStateProjection) addNodes(nodes []ApplicationSnapshotNode) []designstate.Node {
	projected := make([]designstate.Node, 0, len(nodes))
	for _, node := range nodes {
		objectType := p.objectTypeFor(node.Kind, node.OI)
		version := p.nodeVersion(node.Kind, node.OI, node.Version)
		projected = append(projected, designstate.Node{
			Order: node.Order,
			Identity: designstate.Identity{
				ObjectType: objectType, Name: node.Name, OI: node.OI, Version: version,
			},
			Seq:        node.Seq,
			Path:       p.designStatePath(node.Path),
			Properties: designStateProperties(node.Properties),
		})
		if node.OI == 0 || node.Name == "" {
			continue
		}
		p.recordName(objectType, node.OI, node.Name)
		object := p.object(objectType, node.Name, node.OI, version)
		p.attachRepositoryMetadata(object, node.Kind, node.OI, node.Version, node.Properties)
		if len(object.object.Properties) == 0 {
			object.object.Properties = designStateProperties(node.Properties)
		}
		if object.accounting.PayloadRows == 0 {
			object.accounting = node.Accounting
		}
	}
	return projected
}

func (p *designStateProjection) designStatePath(elements []SnapshotPathElement) []designstate.PathElement {
	path := make([]designstate.PathElement, 0, len(elements))
	for _, element := range elements {
		path = append(path, designstate.PathElement{
			ObjectType: p.objectTypeFor(element.Kind, element.OI),
			Name:       element.Name,
			OI:         element.OI,
			Version:    p.nodeVersion(element.Kind, element.OI, element.Version),
			Seq:        element.Seq,
		})
	}
	return path
}

// nodeVersion uses a paired inventory object's version when a placement names
// a library component; the snapshot's version belongs to the placing owner.
// Both nodes and their path elements use this lookup.
func (p *designStateProjection) nodeVersion(kind string, oi, version int64) int64 {
	objectType := p.objectTypeFor(kind, oi)
	if objectType == designstate.ObjectTypeLibraryComponent && oi != 0 {
		if object, ok := p.byKey[designStateObjectKey(objectType, "", oi)]; ok {
			return object.object.Identity.Version
		}
	}
	return designstate.VersionFromHundredths(version)
}

func designStateProperties(properties []SnapshotProperty) []designstate.Property {
	if len(properties) == 0 {
		return nil
	}
	out := make([]designstate.Property, 0, len(properties))
	for _, property := range properties {
		out = append(out, designstate.Property{Name: property.Name, Value: property.Value})
	}
	return out
}

func hasDesignStateProperty(properties []designstate.Property, name string) bool {
	for _, property := range properties {
		if property.Name == name {
			return true
		}
	}
	return false
}

// addText attaches decoded wording to the object that owns it, at detailed
// depth only.
//
// Text boxes are numbered within their object rather than carrying the
// snapshot's global ordinal, so an edit to one object does not renumber
// another's boxes and show up in a diff as a change to both.
//
// # One placement's worth of wording, however many placements there are
//
// The snapshot lists one text item per decoded payload row per placement, so a
// paragraph used in several sections arrives once per section with identical
// wording each time. Its accounting is already counted once - the snapshot
// dedupes rows there - and an object's wording has to be counted once for the
// same reason: it is one object's text, not one per place it is drawn. A box
// whose payload row and rendered content are already attached to this object is
// therefore skipped.
//
// The package reader collapses repeats the same way and for the same reason,
// which is what keeps the two sources' wording comparable at all: a package
// stores the same text box more than once and internal/pub attaches each
// distinct rendering to its owner once.
// designStateOrphanTextReason explains a decoded slice that could not be
// attached to any object. It is the fail-closed case: nothing about the design
// is wrong, but the objects that do carry wording would look complete if the
// slice were simply dropped.
const designStateOrphanTextReason = "wording was decoded for an owner this document could not name, so it could not be attached to an object"

// A repository states the composed stream, and states it per object.
//
// The wording of a COMPTYPE 14 library component and the drawing-tree edge a
// text component declares are both read, so the reconstruction reproduces the
// package's own composed stream on its paired pages.
//
// What remains is per object and named where it is found: an owner whose stream
// this build cannot prove declares it on that owner, with the condition that
// stopped it, and the owners beside it publish theirs. See content_composed.go
// for the rule and for every condition that withholds a stream.

func (p *designStateProjection) addText(items []ContentTextItem) {
	for _, item := range items {
		objectType, name, oi, ok := p.designStateTextOwner(item.Location)
		if !ok {
			p.missing[designstate.ObjectPath(designstate.PathText)] = designStateOrphanTextReason
			continue
		}
		object, known := p.byKey[designStateObjectKey(objectType, name, oi)]
		if !known {
			if name == "" {
				name = p.names[objectType][oi]
			}
			if name == "" {
				// Wording was decoded for an owner this document cannot name,
				// so there is nothing to attach it to. Dropping it quietly
				// would leave the objects that do carry wording looking
				// complete.
				p.missing[designstate.ObjectPath(designstate.PathText)] = designStateOrphanTextReason
				continue
			}
			object = p.object(objectType, name, oi, 0)
			p.attachRepositoryMetadata(object, objectType, oi, 0, nil)
		}
		runs := p.designStateRuns(object, item.Fragment.Runs, false)
		blocks := designStateBlocks(reportedSlice(item.Fragment.Blocks))
		if len(reportedSlice(item.Fragment.Blocks)) > 0 && len(blocks) == 0 {
			object.blocksUnavailable = true
		}
		if len(runs) > 0 && len(blocks) == 0 && item.Fragment.Blocks.Status != "decoded" {
			object.blocksUnavailable = true
		}
		if len(runs) == 0 && len(blocks) == 0 {
			continue
		}
		key := designStateTextBoxKey(item, runs, blocks)
		if object.textBoxKeys[key] {
			continue
		}
		if object.textBoxKeys == nil {
			object.textBoxKeys = map[string]bool{}
		}
		object.textBoxKeys[key] = true
		object.textBoxes = append(object.textBoxes,
			designstate.TextBox{Order: int64(len(object.textBoxes) + 1), Blocks: blocks, Runs: runs})
	}
}

// composedComponentGroupType is COMPTYPE 37, the component group whose member
// bodies carry a paragraph table of their own. See composedGroupBlocksReason.
const composedComponentGroupType = 37

// composedGroupBlocksReason explains why a composition that draws a component
// group's member bodies has no comparable paragraph block list.
//
// A group that declares no child edge draws its members itself, so the member
// bodies are the wording the composition draws, and a package stores them in
// its own flattened copy of the drawing. The two sources do not state that copy
// alike: a group body's start_indent differs in the package, and a bullet the
// repository stores on an empty paragraph becomes the next paragraph's in the
// package. The block list is therefore a fact the two sources state at
// different fidelity, and only the wording is compared.
const composedGroupBlocksReason = "the composition draws a component group's member bodies, whose paragraph " +
	"table is stored in a copy of its own, so the block list is not a fact both sources state alike " +
	"and only the wording is compared"

// composedUnresolvedOrderReason is the document's own failure: a composed stream
// names text_items entries, and a document that dropped the item an owner draws
// cannot render that owner's wording.
const composedUnresolvedOrderReason = "a text item the composed stream names is absent from this document, so the " +
	"wording it draws cannot be rendered"

// addComposedText attaches an ordered drawing stream to its owner: authored
// text for a paragraph tree, composed_text for a page.
//
// # One box, and the two collapses inside it
//
// A package publishes one owner's composition as a single flattened box: the
// runs of every text box the wrapper reached, in composition order, and the
// paragraph blocks of every one of them, each list collapsed against itself so
// a repeated box is carried once. internal/pub's textBoxCollapse is that rule
// and this is the same rule on the other side, because two sources that
// collapsed differently would disagree about a repetition rather than about
// wording.
//
// The collapse runs on the projected runs and blocks rather than on the stored
// payload, so it compares the values a diff will compare. It is per rendering
// and not per component, which is what makes a page's own "  " and a library
// component's identical "  " one run: the composition draws two boxes that are
// the same box, and the package carries one.
//
// Page compositions keep the two independently collapsed lists. Paragraph
// trees match the package's whole-box rule: after a complete run list repeats,
// its later box contributes no blocks either. Distinct styles and individual
// repeated runs remain real wording, not duplicate boxes.
func (p *designStateProjection) addComposedText(entries []ApplicationSnapshotComposedText, items []ContentTextItem) {
	// A composed stream names text_items entries, so the wording and the fonts
	// this projection renders for it come from the one copy the snapshot holds.
	byOrder := textItemsByOrder(items)
	for _, entry := range entries {
		objectType, name, oi, ok := p.designStateTextOwner(entry.Owner)
		if !ok {
			continue
		}
		object, known := p.byKey[designStateObjectKey(objectType, name, oi)]
		if !known {
			if name == "" {
				name = p.names[objectType][oi]
			}
			if name == "" {
				continue
			}
			object = p.object(objectType, name, oi, 0)
			p.attachRepositoryMetadata(object, objectType, oi, 0, nil)
		}
		authored := entry.Owner.Paragraph != nil
		if authored {
			// Paragraph slots, not COMPONENT sequence, select the stored tree.
			// Replace the unordered row projection; never leave a fallback on a
			// failed tree walk that would appear complete to a comparison.
			object.textBoxes = nil
			object.blocksUnavailable = false
			object.textUnavailable = entry.OrderReason
		}
		if entry.OrderReason != "" {
			if !authored {
				object.composedUnavailable = entry.OrderReason
			}
			continue
		}
		drawn := make([]ContentTextItem, 0, len(entry.Order))
		for _, number := range entry.Order {
			item, known := byOrder[number]
			if !known {
				drawn = nil
				break
			}
			drawn = append(drawn, item)
		}
		if drawn == nil {
			if authored {
				object.textUnavailable = composedUnresolvedOrderReason
			} else {
				object.composedUnavailable = composedUnresolvedOrderReason
			}
			continue
		}
		box := designstate.TextBox{Order: 1}
		blocksUnavailable := false
		groupBody := false
		seenRuns := map[string]bool{}
		seenBlocks := map[string]bool{}
		for _, item := range drawn {
			if item.ComponentType == composedComponentGroupType {
				groupBody = true
			}
			runs := p.designStateRuns(object, item.Fragment.Runs, !authored)
			blocks := designStateBlocks(reportedSlice(item.Fragment.Blocks))
			// The same check addText makes, against the composed stream's own
			// fragments. A composed box whose paragraph layout was not read
			// leaves the flat block list short, and the list is one sequence, so
			// one incomplete box makes the whole of it incomplete.
			if len(reportedSlice(item.Fragment.Blocks)) > 0 && len(blocks) == 0 {
				blocksUnavailable = true
			}
			if len(runs) > 0 && len(blocks) == 0 && item.Fragment.Blocks.Status != "decoded" {
				blocksUnavailable = true
			}
			if len(runs) > 0 {
				if authored && seenRuns[designStateRunsSignature(runs)] {
					// Match the packaged first complete rendering of a box,
					// not a deduplication of individual words or paragraphs.
					continue
				}
				if key := designStateRunsSignature(runs); !seenRuns[key] {
					seenRuns[key] = true
					box.Runs = append(box.Runs, runs...)
				}
			}
			if len(blocks) > 0 {
				if key := designStateBlocksSignature(blocks); !seenBlocks[key] {
					seenBlocks[key] = true
					box.Blocks = append(box.Blocks, blocks...)
				}
			}
		}
		if authored {
			object.blocksUnavailable = blocksUnavailable
		} else {
			object.composedBlocksUnavailable = blocksUnavailable || groupBody
			if groupBody {
				object.composedBlocksUnavailableReason = composedGroupBlocksReason
			}
		}
		if len(box.Runs) == 0 && len(box.Blocks) == 0 {
			continue
		}
		if authored {
			object.textBoxes = []designstate.TextBox{box}
		} else {
			object.composedText = &box
		}
	}
}

// designStateRunsSignature and designStateBlocksSignature identify one box's
// rendering for the composed collapse. They are the same members
// designStateTextBoxKey writes, without the payload-row prefix: which component
// drew a box is exactly what the composition does not distinguish.
func designStateRunsSignature(runs []designstate.TextRun) string {
	return designstate.RunsSignature(runs, true)
}

func designStateBlocksSignature(blocks []designstate.ParagraphBlock) string {
	return designstate.BlocksSignature(blocks, true)
}

// designStateTextBoxKey identifies one of an object's text boxes.
//
// The first three members are what the snapshot's own payload row key holds
// beyond the owner, which is constant across an object: the language the box is
// written for, the component that draws it, and that component's type. They are
// enough on their own for a paragraph or a library component, where one row
// carries one box.
//
// A page's row carries every box the page draws, so those share all three and
// the rendering is what separates them. Two byte-identical boxes of one owner
// therefore collapse into one. That is the same collapse the package reader
// already makes - internal/pub attaches each distinct rendering to its owner
// once, because a package stores the same box more than once - so the two
// sources answer alike rather than disagreeing about a repetition neither of
// them can attribute.
func designStateTextBoxKey(item ContentTextItem, runs []designstate.TextRun,
	blocks []designstate.ParagraphBlock) string {
	var key strings.Builder
	key.WriteString(strconv.FormatInt(item.LanguageOI, 10))
	key.WriteByte(0)
	key.WriteString(strconv.FormatInt(item.ComponentSeq, 10))
	key.WriteByte(0)
	key.WriteString(strconv.FormatInt(item.ComponentType, 10))
	key.WriteString(designstate.RunsSignature(runs, false))
	for _, block := range blocks {
		key.WriteByte(0)
		key.WriteString(block.Align)
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.StartIndent, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.EndIndent, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.TextIndent, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.SpaceBefore, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.SpaceAfter, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.SpaceBetween, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.LineHeight, 10))
		key.WriteByte(1)
		key.WriteString(block.LineSpacing)
		key.WriteByte(1)
		key.WriteString(block.ListType)
		key.WriteByte(1)
		key.WriteString(block.Unit)
		if block.Numbering == nil {
			key.WriteByte(0)
			continue
		}
		key.WriteByte(1)
		key.WriteString(block.Numbering.Type)
		key.WriteByte(1)
		key.WriteString(block.Numbering.CountMode)
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.Numbering.Value, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.Numbering.Counter, 10))
		key.WriteByte(1)
		key.WriteString(strconv.FormatInt(block.Numbering.Level, 10))
	}
	return key.String()
}

// designStateTextOwner names the object a decoded payload belongs to, by the
// same rule the snapshot uses to attribute decode accounting to a node, so an
// object's wording and its accounting are attributed to the same identity.
//
// The owner's class comes from the same classification every other identity in
// this document uses, so wording lands on the object rather than beside it: a
// page's wording reaches a page and a paragraph's a paragraph, whether the row
// was reached through a document, a section, a preview view, or a campaign.
func (p *designStateProjection) designStateTextOwner(location ContentTextLocation) (string, string, int64, bool) {
	if count := len(location.Libraries); count > 0 {
		owner := location.Libraries[count-1]
		return designstate.ObjectTypeLibraryComponent, owner.Name, owner.OI, owner.OI != 0
	}
	if location.Paragraph != nil {
		return p.objectTypeFor("paragraph", location.Paragraph.OI),
			location.Paragraph.Name, location.Paragraph.OI, location.Paragraph.OI != 0
	}
	if location.Message != nil {
		// A campaign's messages are the message class of the MESSAGE table,
		// and the same classifier every other surface uses names that class; the
		// inventory entry for the object is already here, so its wording lands on
		// it rather than becoming an orphan.
		return p.objectTypeFor("message", location.Message.OI),
			location.Message.Name, location.Message.OI, location.Message.OI != 0
	}
	if location.Page != nil {
		kind := "page"
		if location.OwnerKind == "view_page" {
			kind = "view"
		}
		return p.objectTypeFor(kind, location.Page.OI),
			location.Page.Name, location.Page.OI, location.Page.OI != 0
	}
	return "", "", 0, false
}

// designStateRuns projects one decoded fragment's runs.
//
// A block break is a paragraph boundary rather than wording, and paragraph
// boundaries are projected separately by designStateBlocks. It is still
// dropped here exactly as the package reader drops it: both sides emit literal
// and variable runs and nothing else in the runs array.
//
// A variable run carries the reference and no text. The stored text on a
// variable run is the designer's sample value, and reporting a sample as wording
// would make the two sources disagree on every variable run about something that
// is not wording at all.
func (p *designStateProjection) designStateRuns(object *designStateObject,
	runs []DecodedContentTextRun, composed bool) []designstate.TextRun {

	projected := make([]designstate.TextRun, 0, len(runs))
	for _, run := range runs {
		item := designstate.TextRun{}
		switch run.Kind {
		case "block-break":
			continue
		case designstate.RunLiteral:
			item.Kind = designstate.RunLiteral
			item.Text = run.StoredText
		case designstate.RunVariable:
			item.Kind = designstate.RunVariable
			item.Variable = refPointer(p.reference(designstate.ObjectTypeVariable, run.VariableOI,
				run.VariableName, designstate.ObjectPath(designstate.PathText)+"[].runs[].variable.name"))
		default:
			// A run kind the contract has no word for is not renamed into one
			// of the two it does have. The run is dropped and the object's
			// wording is declared incomplete.
			object.unknownRunKind = true
			continue
		}
		item.Font = p.designStateFont(object, run, composed)
		item.Color = p.designStateColor(run.Color)
		projected = append(projected, item)
	}
	if len(projected) == 0 {
		return nil
	}
	return projected
}

// designStateBlocks projects the block layout the repository decoder already
// attached to the snapshot fragment. A block without a decoded layout is not
// turned into an empty block: its absence remains the fragment's unavailable
// fact and the owning object declares it below.
func designStateBlocks(blocks []DecodedContentTextBlock) []designstate.ParagraphBlock {
	projected := make([]designstate.ParagraphBlock, 0, len(blocks))
	for _, block := range blocks {
		if block.Layout == nil {
			continue
		}
		layout := block.Layout
		item := designstate.ParagraphBlock{
			Align:        layout.TextAlign,
			StartIndent:  layout.StartIndent,
			EndIndent:    layout.EndIndent,
			TextIndent:   layout.TextIndent,
			SpaceBefore:  layout.SpaceBefore,
			SpaceAfter:   layout.SpaceAfter,
			SpaceBetween: layout.SpaceBetween,
			LineHeight:   layout.LineHeight,
			LineSpacing:  layout.LineSpacing,
			ListType:     layout.ListType,
			Unit:         layout.Unit,
		}
		if layout.ListType != "none" {
			item.Numbering = &designstate.ParagraphNumbering{
				Type: layout.NumberType, CountMode: layout.NumberCountMode,
				Value: int64Value(layout.NumberValue), Counter: int64Value(layout.NumberCounter),
				Level: int64Value(layout.NumberLevel),
			}
		}
		projected = append(projected, item)
	}
	return projected
}

func int64Value(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func refPointer(ref designstate.Ref) *designstate.Ref { return &ref }

// designStateFont resolves the font a run is drawn in. The repository resolves
// the FONT row, so a design document normally fills every member; a run that
// named a font whose row did not resolve keeps the reference and declares the
// resolved members unavailable on that object.
//
// Decoration comes from the run's own style flags rather than from the FONT
// row. The DXF text-decoration attribute is written from the same flags word,
// while the FONT row's underline and strike-through columns are a designer-side
// default that does not reach the composed text, so a run can be underlined where
// the row says none.
func (p *designStateProjection) designStateFont(object *designStateObject,
	run DecodedContentTextRun, composed bool) *designstate.Font {

	oi := run.FontOI
	if oi == 0 && run.Font != nil {
		oi = run.Font.OI
	}
	if oi == 0 && run.Font == nil {
		return nil
	}
	refPath := designstate.PathRunFontRef
	if composed {
		refPath = designstate.PathComposedRunFontRef
	}
	font := &designstate.Font{
		Ref: p.reference(designstate.ObjectTypeFont, oi, "", designstate.ObjectPath(refPath)+".name"),
	}
	if run.Font == nil {
		if composed {
			object.composedFontRowUnresolved = true
		} else {
			object.textFontRowUnresolved = true
		}
		return font
	}
	font.Family = run.Font.Family
	font.PointSizePT = run.Font.PointSizePT
	font.Style = run.Font.FontStyle
	font.Weight = run.Font.FontWeight
	font.Decoration = run.Decoration
	if font.Decoration == "" {
		font.Decoration = "none"
	}
	return font
}

// designStateColor hands the decoded colour to the contract's colour
// constructors, which is what makes the kind select exactly one member. Setting
// the kind from the decoder and then filling whichever member happened to be
// non-nil would let a decoder that produced an rgb kind beside CMYK channels
// write a document the contract says cannot exist.
//
// A named colour is a reference to an object. A repository run that states one
// and carries no OI leaves the reference out and declares the path, rather than
// reporting a colour whose identity nothing can resolve.
func (p *designStateProjection) designStateColor(color *DecodedContentColor) *designstate.Color {
	if color == nil {
		return nil
	}
	switch {
	case color.RGB != nil:
		return designstate.NewRGBColor(color.RGB.Red, color.RGB.Green, color.RGB.Blue)
	case color.CMYK != nil:
		return designstate.NewCMYKColor(color.CMYK.Cyan, color.CMYK.Magenta,
			color.CMYK.Yellow, color.CMYK.Black)
	case color.Kind == designstate.ColorNamed && color.NamedColorOI != 0:
		return designstate.NewNamedColor(refPointer(p.reference(designstate.ObjectTypeNamedColor,
			color.NamedColorOI, "", designstate.ObjectPath(designstate.PathRunNamedColor)+".name")))
	case color.Kind == designstate.ColorNamed:
		p.missing[designstate.ObjectPath(designstate.PathRunNamedColor)] =
			"the run states a named colour and carries no reference to the colour object"
		return designstate.NewNamedColor(nil)
	default:
		// A kind the contract has no constructor for is not published as a bare
		// kind with nothing under it. The run reports no colour and the object's
		// wording carries the absence.
		return nil
	}
}

// objects finishes each accumulated object: it attaches the wording and the
// declarations that belong to that object rather than to the document.
func (p *designStateProjection) objects() []designstate.Object {
	finished := make([]designstate.Object, 0, len(p.keys))
	for _, key := range p.keys {
		accumulated := p.byKey[key]
		object := accumulated.object
		object.Text = accumulated.textBoxes
		if accumulated.composedText != nil {
			object.ComposedText = []designstate.TextBox{*accumulated.composedText}
		}
		object.Availability = p.objectAvailability(accumulated)
		finished = append(finished, object)
	}
	return finished
}

// objectAvailability declares what could not be produced for one object.
//
// Decode accounting is the load-bearing one. The snapshot counts, per owner,
// how many CONTENT payload rows decoded, how many decoded partly, and how many
// did not decode at all. An object with a partial or unknown row has wording
// this build could not read in full, and the slices that did decode are still
// emitted as evidence - but the path is declared, so a diff reports the wording
// as not-comparable instead of reporting agreement between two documents where
// one of them never read the bytes.
func (p *designStateProjection) objectAvailability(accumulated *designStateObject) []designstate.FieldAvailability {
	var entries []designstate.FieldAvailability
	// A variable's settings are identity-and-settings data rather than content,
	// so they are carried at both depths and declared at both depths. The
	// population read covers every variable this document names, so an object
	// reaching here without a row is one whose E_VARIABLE row the read did not
	// return, and an undeclared absence there would say the variable holds no
	// settings at all.
	if accumulated.object.Identity.ObjectType == designstate.ObjectTypeVariable && !accumulated.settingsRead {
		entries = append(entries, designstate.FieldAvailability{
			Path: "variable_settings", State: designstate.NotDecoded,
			Reason: "no E_VARIABLE row was read for this variable at the version this document names, so none of its settings were produced",
		})
	} else {
		entries = append(entries, accumulated.settingsUnavailable...)
	}
	// A language and a regional setting are named from a catalog that states
	// identity, version and lifecycle only, so the formatting and calendar values
	// the same rows store are not in this document. Saying so is what keeps a diff
	// honest: a package carries none of those values either, and a document that
	// left them undeclared would read as agreement about content neither side
	// compared.
	entries = append(entries, designStateSupportCatalogValues(accumulated.object.Identity.ObjectType)...)
	// A rule the designer never named has no name to publish, and the package
	// still shows one, so the difference has to be explained rather than
	// reported. The package's label is composed from the rule's owner, and this
	// build walks the same owner edges where they resolve:
	// the document, section, queue, data-file, design-layer, page/paragraph and
	// library-component relations each compose their own word (see
	// Store.RuleLabels). What is left here is the residue: a rule whose only owner
	// edges are ambiguous - two owners of one family, or an owner OI both MESSAGE
	// and PAGETEMPLATE answer - stays unnamed and declares it, because naming one
	// on a guess would pair objects that are not the same object.
	if accumulated.object.Identity.ObjectType == designstate.ObjectTypeRule &&
		accumulated.object.Identity.Name == "" {
		entries = append(entries, designstate.FieldAvailability{
			Path: "identity.name", State: designstate.NotDecoded,
			Reason: "this rule stores no name - LIBRARYRULE names only the reusable ones - and none of its owner edges " +
				"resolves to one label this build can reproduce; a package composes the label from the rule's owner at build time",
		})
	}
	if accumulated.object.Identity.ObjectType == designstate.ObjectTypeDataFile && !accumulated.dataFileRead {
		entries = append(entries, designstate.FieldAvailability{
			Path: "data_file", State: designstate.NotDecoded,
			Reason: "no EX_DATAFILE row was read for this data-file version, so its format, paths, and mappings were not produced",
		})
	}
	entries = append(entries, accumulated.dataFileUnavailable...)
	// An object with no timestamp is two different facts, and the read tells them
	// apart. A repository FONT row carries no EDIT_LASTEDITED column at all - it
	// is the family with no edit metadata and no version - so a font that was never
	// absent from the read still cannot state when it was last edited. Declaring
	// that as a decoder gap would hold the comparison to a standard the source cannot
	// meet.
	if accumulated.lastEditChecked && !accumulated.lastEditRead {
		entry := designstate.FieldAvailability{
			Path: "last_edit", State: designstate.NotDecoded,
			Reason: "no edit metadata row was read for this object at the version this document names, so its last edit timestamp was not produced",
		}
		if table := accumulated.repositoryObject.Table; !p.lastEdits.CanCarryLastEdit(table) {
			entry.State = designstate.NotInSource
			entry.Reason = "the repository's " + table + " table has no EDIT_LASTEDITED column, so no object of that family can state when it was last edited"
		}
		entries = append(entries, entry)
	}
	if !p.depth.Detailed() {
		return entries
	}
	if accumulated.codeConditionUnavailable != "" {
		entries = append(entries, designstate.FieldAvailability{
			Path: "code", State: designstate.NotDecoded,
			Reason: accumulated.codeConditionUnavailable,
		})
	}
	if accumulated.codeFixupUnavailable != "" {
		entries = append(entries, designstate.FieldAvailability{
			Path: "code", State: designstate.NotDecoded,
			Reason: accumulated.codeFixupUnavailable,
		})
	}
	if accumulated.codeChecked && accumulated.codeUnavailable {
		entries = append(entries, designstate.FieldAvailability{
			Path: "code", State: designstate.NotDecoded,
			Reason: "the repository code row or its declared arguments were not read for this object, so its source body was not produced",
		})
	}
	accounting := accumulated.accounting
	if accounting.Unknown > 0 || accounting.Partial > 0 || accumulated.unknownRunKind || accumulated.textUnavailable != "" {
		reason := accumulated.textUnavailable
		if reason == "" {
			reason = designStateAccountingReason(accounting, accumulated.unknownRunKind)
		}
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathText, State: designstate.NotDecoded,
			Reason: reason,
		})
		if accumulated.composedText != nil {
			// The same unread rows bound both answers. A composed stream built
			// over a payload row that did not decode in full is missing wording
			// as surely as the owner's own text is, and publishing it undeclared
			// beside a declared text would say the composition is the more
			// complete of the two.
			entries = append(entries, designstate.FieldAvailability{
				Path: designstate.PathComposedText, State: designstate.NotDecoded,
				Reason: designStateAccountingReason(accounting, accumulated.unknownRunKind),
			})
		}
	}
	if accumulated.composedUnavailable != "" {
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathComposedText, State: designstate.NotDecoded,
			Reason: accumulated.composedUnavailable,
		})
	} else if accumulated.composedText == nil &&
		(accumulated.object.Identity.ObjectType == designstate.ObjectTypePage ||
			accumulated.object.Identity.ObjectType == designstate.ObjectTypePageTemplate) {
		// A composing class with no reconstruction entry is not proof of an
		// empty composition. The content-owner walk may not have reached the row,
		// as with a flow-target page that is in the application closure but not
		// placed directly in a document. Leaving the path undeclared would claim
		// the empty value is real.
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathComposedText, State: designstate.NotDecoded,
			Reason: "no composed stream entry was produced for this page, so this read did not establish whether its composition is empty",
		})
	}
	if accumulated.blocksUnavailable && accumulated.accounting.Unknown == 0 && accumulated.accounting.Partial == 0 && !accumulated.unknownRunKind {
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathTextBlocks, State: designstate.NotDecoded,
			Reason: "the text runs were decoded but one text slice carried no complete paragraph block layout",
		})
	}
	if accumulated.composedText != nil && accumulated.composedBlocksUnavailable &&
		accumulated.accounting.Unknown == 0 && accumulated.accounting.Partial == 0 && !accumulated.unknownRunKind {
		reason := accumulated.composedBlocksUnavailableReason
		if reason == "" {
			reason = "the composed runs were decoded but one box of the composed stream carried no complete paragraph block layout"
		}
		entries = append(entries, designstate.FieldAvailability{
			Path: designstate.PathComposedTextBlocks, State: designstate.NotDecoded,
			Reason: reason,
		})
	}
	if accumulated.textFontRowUnresolved {
		entries = append(entries,
			designstate.FieldAvailability{Path: designstate.PathRunFont, State: designstate.NotDecoded,
				Reason: "a run names a font whose repository FONT row did not resolve, so its family, size, style, weight, and decoration are unread"},
			designstate.FieldAvailability{Path: designstate.PathRunFontRef, State: designstate.Available,
				Reason: "the reference itself is read from the run"})
	}
	if accumulated.composedFontRowUnresolved {
		entries = append(entries,
			designstate.FieldAvailability{Path: designstate.PathComposedRunFont, State: designstate.NotDecoded,
				Reason: "a composed run names a font whose repository FONT row did not resolve, so its family, size, style, weight, and decoration are unread"},
			designstate.FieldAvailability{Path: designstate.PathComposedRunFontRef, State: designstate.Available,
				Reason: "the reference itself is read from the composed run"})
	}
	return entries
}

func designStateAccountingReason(accounting ContentPayloadAccounting, unknownRunKind bool) string {
	var parts []string
	if accounting.Unknown > 0 {
		parts = append(parts, strconv.Itoa(accounting.Unknown)+" of "+
			strconv.Itoa(accounting.PayloadRows)+" payload rows did not decode")
	}
	if accounting.Partial > 0 {
		parts = append(parts, strconv.Itoa(accounting.Partial)+" of "+
			strconv.Itoa(accounting.PayloadRows)+" payload rows decoded only in part")
	}
	if unknownRunKind {
		parts = append(parts, "a decoded run carries a kind this contract has no word for")
	}
	return strings.Join(parts, "; ") + ", so this object's wording is incomplete"
}

// documentAvailability declares what this projection cannot fill for any
// object, and what a repository cannot carry at all.
//
// The list is written here rather than derived, because each entry is a
// statement about this build that a reader is entitled to see the reason for.
// Depth is deliberately not restated: a standard-depth document carries no
// wording and no code, and depth on the envelope already says so.
//
// variable_settings is not among the broad declarations. The whole group
// is read in bulk for the document's variable population, so what is declared
// there is the handful of members with no E_VARIABLE column behind them, named
// one by one in variableSettingsUnavailable.
func (p *designStateProjection) documentAvailability() []designstate.FieldAvailability {
	entries := []designstate.FieldAvailability{
		{Path: "source.format_generation", State: designstate.NotInSource,
			Reason: "a container generation is a property of a package file; a repository has none"},
		{Path: designstate.ObjectPath(designstate.PathObjectOwner), State: designstate.NotDecoded,
			Reason: "this projection carries an object's placement in nodes[].path, which is ordered and exact; the repository's owning folder relation is a separate read this command does not make"},
		{Path: designstate.ObjectPath(designstate.PathObjectContains), State: designstate.NotDecoded,
			Reason: "nodes[] places every child in order, so contains would be a second representation of the same edges"},
	}
	entries = append(entries, variableSettingsUnavailable()...)
	for _, path := range sortedKeys(p.missing) {
		entries = append(entries, designstate.FieldAvailability{
			Path: path, State: designstate.NotDecoded, Reason: p.missing[path],
		})
	}
	return entries
}

func sortedKeys(set map[string]string) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
