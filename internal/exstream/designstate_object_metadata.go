package exstream

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// DesignStateObjectVersions lists the exact source rows behind the objects the
// projection can emit. It deliberately includes every named inventory and
// hierarchy node, not only code-bearing objects: last_edit is an ordinary
// object member, and an OI is meaningful only together with its source table.
//
// The support catalogs arrive separately because they are the repository's
// inventory rather than the application's, but they are rows like any other:
// a language and a regional setting store their own edit time, so leaving them
// out would publish every one of them as never edited.
func DesignStateObjectVersions(snapshot ApplicationSnapshot,
	supportCatalogs []SnapshotInventoryItem) []RepositoryObjectVersion {
	var objects []RepositoryObjectVersion
	for _, group := range [][]SnapshotInventoryItem{
		snapshot.Inventories.Variables, snapshot.Inventories.Rules,
		snapshot.Inventories.Functions, snapshot.Inventories.Resources, supportCatalogs,
	} {
		for _, item := range group {
			// The same nameless-class rule the projection applies. A rule with no
			// name is still a row with a body, and skipping it here would emit the
			// object and leave its code unread.
			if item.OI == 0 || (item.Name == "" && !designStateNamelessObjectType(designstate.ObjectTypeFromLabel(item.Kind))) {
				continue
			}
			if object := designStateRepositoryObjectVersion(item.Kind, item.OI, item.Version, nil); object.Table != "" {
				objects = append(objects, object)
			}
		}
	}
	for _, node := range snapshot.Nodes {
		if node.OI == 0 || node.Name == "" {
			continue
		}
		if object := designStateRepositoryObjectVersion(node.Kind, node.OI, node.Version, node.Properties); object.Table != "" {
			objects = append(objects, object)
		}
	}
	return objects
}

// designStateRepositoryObjectVersion maps the snapshot's route label to the
// table whose row owns the object's identity. MESSAGE is the one table with
// three contract classes, while a view supplies its target table explicitly.
func designStateRepositoryObjectVersion(kind string, oi, version int64,
	properties []SnapshotProperty) RepositoryObjectVersion {
	table := ""
	switch kind {
	case "page", "paragraph", "message":
		table = "MESSAGE"
	case "view":
		table = designStateNodeProperty(properties, "target_table")
	case "component":
		if oi != 0 {
			table = "LIBRARYCOMPONENT"
		}
	}
	if table == "" {
		objectType := designstate.ObjectTypeFromLabel(kind)
		if mapped, ok := designStateContractWordTables[objectType]; ok {
			return RepositoryObjectVersion{Table: mapped, OI: oi, Version: version}
		}
		switch objectType {
		case designstate.ObjectTypePage, designstate.ObjectTypeParagraph, designstate.ObjectTypeMessage:
			table = "MESSAGE"
		case designstate.ObjectTypeLibraryComponent:
			table = "LIBRARYCOMPONENT"
		default:
			for _, entry := range ObjectKindManifest() {
				if entry.Kind == "page_or_paragraph" {
					continue
				}
				if designstate.ObjectTypeFromLabel(entry.Kind) == objectType {
					table = entry.Table
					break
				}
			}
		}
	}
	return RepositoryObjectVersion{Table: strings.ToUpper(table), OI: oi, Version: version}
}

// designStateContractWordTables names the tables of the classes where the
// contract's word and the repository's own word for one object differ.
//
// The contract speaks the package's class label, because that is the word both
// sources have to meet on - a package stores "Style Sheet", "Container Design",
// "Queue" - while ObjectKindManifest speaks the repository's, which grew from
// the table names. Matching them by ObjectTypeFromLabel therefore fails for
// these classes, and the failure is quiet: the object still pairs, and only
// its edit metadata goes missing, which reads as an object the repository says
// was never edited. BIN_CONTENTS likewise uses the package label "Bin Contents"
// while the repository kind is bin_content.
var designStateContractWordTables = map[string]string{
	"queue":            "OUTPUT_QUEUE",
	"bin_contents":     "BIN_CONTENTS",
	"style_sheet":      "STYLE_SHEET",
	"cascading_style":  "CASCADING_STYLE",
	"container_design": "CONTAINER_LABEL",
	// Banner is this class rather than the manifest's banner_page, and without
	// the entry a banner page pairs while the state says it was never edited, even
	// though BANNER_PAGE stores last_edited and the package carries the value for it.
	"banner": "BANNER_PAGE",
	// A flow target is a named flow to the repository, and the two words come from
	// different sources on purpose: the state speaks the package's class so the two
	// documents pair, and only the table says whose row owns the identity. Without
	// the entry the objects still appear and every one reports no edit metadata -
	// NAMED_FLOW stores EDIT_LASTEDITED and no VERSION, so its objects are named by
	// object id and name alone.
	"flow_target": "NAMED_FLOW",
	// A locale is the package's word for a regional settings row. The repository
	// names the class regional_settings after its table and the package names it
	// Locale after its own class, so without the entry every locale a document
	// carries would report no edit metadata even though REGIONAL_SETTINGS stores it.
	"locale": "REGIONAL_SETTINGS",
}

func (p *designStateProjection) attachRepositoryMetadata(object *designStateObject,
	kind string, oi, version int64, properties []SnapshotProperty) {
	if oi == 0 {
		return
	}
	repositoryObject := designStateRepositoryObjectVersion(kind, oi, version, properties)
	if repositoryObject.Table == "" {
		return
	}
	if object.repositoryObject.Table == "" {
		object.repositoryObject = repositoryObject
	} else {
		repositoryObject = object.repositoryObject
	}
	if !p.metadataRead {
		return
	}
	if !object.lastEditChecked {
		object.lastEditChecked = true
		if lastEdit, ok := p.lastEdits.ByObject[repositoryObject]; ok {
			object.lastEditRead = true
			object.object.LastEdit = lastEdit
		}
	}
	if !p.depth.Detailed() || object.codeChecked || !isRepositoryCodeTable(repositoryObject.Table) {
		return
	}
	object.codeChecked = true
	stored, ok := p.codes[repositoryObject]
	if ok && stored.UnavailableReason != "" {
		object.codeFixupUnavailable = stored.UnavailableReason
		return
	}
	if !ok || !stored.ArgumentsRead {
		object.codeUnavailable = true
		return
	}
	// A rule with no stored body has not lost its logic: the repository stores
	// it as the condition columns instead. A LIBRARYRULE row can store bodies,
	// conditions, or neither; a row that states neither carries no compiled body in
	// the package. Rendering the condition gives those rules the same reconstructed
	// body a package reconstructs from its compiled form, which is what makes them
	// comparable; see designstate_rule_condition.go.
	if object.object.Identity.ObjectType == designstate.ObjectTypeRule && stored.Text == "" {
		body, reason := p.ruleConditionBody(stored.Condition)
		switch {
		case body != "":
			object.object.Code = &designstate.Code{
				Origin: designstate.CodeReconstructed,
				Text:   body,
			}
			return
		case !stored.ConditionRead:
			// The columns were not read at all, so an empty rendering proves
			// nothing about what the row stores.
			object.codeConditionUnavailable = "this rule stores no body, and its row's CONDBIT, CONDVALUE, CONDVAROI " +
				"and DEFAULTINCLUDE columns were not part of this read, so its logic could not be rendered"
		case reason != "":
			object.codeConditionUnavailable = reason
		}
		return
	}
	if stored.Text == "" && len(stored.Arguments) == 0 {
		return
	}
	object.object.Code = &designstate.Code{
		Origin:    designstate.CodeStoredSource,
		Text:      stored.Text,
		Arguments: stored.Arguments,
	}
}

func isRepositoryCodeTable(table string) bool {
	switch strings.ToUpper(strings.TrimSpace(table)) {
	case "E_VARIABLE", "LIBRARYRULE", "EFUNCTION":
		return true
	default:
		return false
	}
}
