package exstream

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Where-used role words. Each word names the family of reference that makes the
// queried object used; the role travels down a path so every impact entry says
// how the queried object reaches it.
//
// The words are the same vocabulary the reference readers already publish:
// "rule" and "function" name the relation rows LIBRARYRULE_X_VAR and
// EFUNC_X_VAR, "formula" is the E_VAR_X_* dependency family, "data_file_map" is
// a data-file layout row (XMLAREA or DATAAREA) and "queue" is an output-queue
// field. "text_run" and "component" name the two shapes a component reference
// takes: a variable run and a placed object (library component, field,
// hyperlink anchor, design flow, design layer). "style_sheet" is the column or
// relation row by which a page, page template, message template, message type,
// library component or application applies a style sheet. Hierarchy edges are
// "placement".
const (
	WhereUsedTextRun     = "text_run"
	WhereUsedRule        = "rule"
	WhereUsedFunction    = "function"
	WhereUsedFormula     = "formula"
	WhereUsedDataFileMap = "data_file_map"
	WhereUsedMetadata    = "metadata"
	WhereUsedQueue       = "queue"
	WhereUsedComponent   = "component"
	WhereUsedStyleSheet  = "style_sheet"
	WhereUsedPlacement   = "placement"
)

// whereUsedKinds is the closed set of kinds with a walk of their own, in
// publication order. Every other kind whose describe reports used-by families is
// served too; see WhereUsedKinds.
var whereUsedKinds = []string{
	"variable", "paragraph", "page", "section", "document",
	"library_component", "page_template", "design_layer", "stylesheet",
	"function", "rule", "data_file", "output_queue", "data_field",
}

// WhereUsedKinds returns the object kinds object where-used accepts. The walk
// kinds come first, in publication order, and the kinds served through the
// families their describe reports follow in name order, so what the command
// accepts is derived from the families rather than listed beside them.
func WhereUsedKinds() []string {
	kinds := append([]string(nil), whereUsedKinds...)
	for _, kind := range SupportUsageKinds() {
		if slices.Contains(whereUsedKinds, kind) {
			continue
		}
		kinds = append(kinds, kind)
	}
	return kinds
}

// WhereUsedKindSupported reports whether kind is one object where-used accepts.
func WhereUsedKindSupported(kind string) bool {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if slices.Contains(whereUsedKinds, kind) {
		return true
	}
	_, held := supportUsageForKind(kind)
	return held
}

// maxWhereUsedEntries bounds each emitted list. Every reverse read answers
// completely, so one widely used object can reach a document and an application
// per placement; the walk stops at this many entries per list and says so rather
// than growing without limit with a repository.
//
// An application entry is never the one that gets stopped, because the walk
// reaches an application last and through every document that belongs to it: a
// list that fills with pages, sections and documents would print no application at
// all while the summary beside it counted them. The entries this lets through are
// the applications of one repository and the routes that reach them, so they are
// bounded by the design's application edges while the bound still caps the classes
// that grow with the repository.
var maxWhereUsedEntries = 1000

// WhereUsed is one object's direct users and the transitive impact they lead to.
//
// Direct holds the users the object's describe command already reports. Impact
// holds every section, document and application reachable through them, one
// entry per use family and per route, so a reader can see which document and
// application a change to the object reaches and through what. A terminal user
// whose family has no reverse walk is reported in Direct and not walked.
//
// A data_field query starts from a layout row of a data file rather than from a
// stored object, so Kind is "data_field", Table names the layout table, Object
// is the variable that row maps - the object the walk starts from, and the same
// object `--kind variable` would report - and DataField says which field and
// layout path led there.
type WhereUsed struct {
	Kind      string              `json:"kind"`
	Table     string              `json:"table"`
	Mode      string              `json:"mode"`
	Object    ObjectRef           `json:"object"`
	DataField *WhereUsedDataField `json:"data_field,omitempty"`
	Direct    []WhereUsedUse      `json:"direct,omitempty"`
	Impact    []WhereUsedUse      `json:"impact,omitempty"`
	Unknown   []WhereUsedUnknown  `json:"unknown,omitempty"`
	Summary   WhereUsedSummary    `json:"summary"`
}

// WhereUsedUse is one user of the queried object. Role says how the queried
// object is used on this route; Path is the chain of users between the queried
// object and this entry, nearest first, and is empty for a direct user.
type WhereUsedUse struct {
	Kind           string          `json:"kind"`
	DXFElement     string          `json:"dxf_element,omitempty"`
	Name           string          `json:"name,omitempty"`
	OI             int64           `json:"oi"`
	Version        int64           `json:"version,omitempty"`
	DisplayVersion string          `json:"display_version,omitempty"`
	Status         int64           `json:"status,omitempty"`
	StatusLabel    string          `json:"status_label,omitempty"`
	Role           string          `json:"role"`
	Path           []WhereUsedStep `json:"path,omitempty"`
}

// WhereUsedStep is one intermediate user on a route to an impact entry.
type WhereUsedStep struct {
	Kind           string `json:"kind"`
	DXFElement     string `json:"dxf_element,omitempty"`
	Name           string `json:"name,omitempty"`
	OI             int64  `json:"oi"`
	Version        int64  `json:"version,omitempty"`
	DisplayVersion string `json:"display_version,omitempty"`
}

// WhereUsedUnknown is a user whose own class the repository does not state, so
// the walk cannot say which objects it reaches. It is reported rather than
// dropped, because a silent gap would read as no impact.
type WhereUsedUnknown struct {
	Kind   string `json:"kind"`
	OI     int64  `json:"oi,omitempty"`
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

// WhereUsedSummary counts distinct closure objects by kind. Direct counts the
// distinct used-by entries the walk saw, while sections, documents and
// applications count distinct versions reached, so one application behind four
// documents counts once. Truncated says that a printed list stopped at the
// bound, which lowers the printed entries and not these counts.
type WhereUsedSummary struct {
	Direct       int  `json:"direct" description:"The number of distinct used-by entries the walk reached, so it can exceed the length of the printed direct list when that list stops at the bound; truncated says a list was cut."`
	Sections     int  `json:"sections"`
	Documents    int  `json:"documents"`
	Applications int  `json:"applications"`
	Truncated    bool `json:"truncated"`
}

// AnswerBound reports where this answer's printed lists stopped.
//
// The bound is per list, so the note counts the used-by entries actually
// printed: a direct list cut at 1,000 and an impact list cut at 1,000 answer
// 2,000, and the summary counts beside them stay complete because they count
// what the walk reached rather than what was printed. The noun says which
// entries the number counts, so a reader cannot mistake it for a count of the
// documents or applications the answer also names.
func (w WhereUsed) AnswerBound() (int, string, bool) {
	if !w.Summary.Truncated {
		return 0, "", false
	}
	return len(w.Direct) + len(w.Impact) + len(w.Unknown), "used-by entries", true
}

// whereUsedKindTable returns the repository table a kind is read from. The
// identity registry names most kinds; the rest are read from the table
// their describe families are declared with, because those kinds are not stored
// identities the schema tracks.
func whereUsedKindTable(kind string) string {
	if identity, ok := designmodel.KindIdentityForKind(kind); ok {
		return identity.Table
	}
	return supportUsageTable(kind)
}

// WhereUsed reads one object and walks its users to the sections, documents and
// applications they belong to, in the selected version mode.
func (s Store) WhereUsed(ctx context.Context, kind, name, mode string) (WhereUsed, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if !WhereUsedKindSupported(kind) {
		return WhereUsed{}, fmt.Errorf("object kind %q publishes no used-by family, so it has no where-used answer; kinds with a used-by family are %s", kind, strings.Join(WhereUsedKinds(), ", "))
	}
	if kind == "data_field" {
		return WhereUsed{}, fmt.Errorf("a data field is named by the data file that stores it: use DataFieldWhereUsed, which needs the file as well as the field")
	}
	s = s.WithMode(mode)
	if err := s.whereUsedMessageKind(ctx, kind, name, mode); err != nil {
		return WhereUsed{}, err
	}
	object, err := s.whereUsedObject(ctx, kind, name, mode)
	if err != nil {
		return WhereUsed{}, err
	}
	result := WhereUsed{Kind: kind, Table: whereUsedKindTable(kind), Mode: mode, Object: object}
	reached := newWhereUsedReached()
	if err := s.whereUsedWalk(ctx, kind, object, mode, &result, reached); err != nil {
		return result, err
	}
	sortWhereUsed(&result, reached)
	return result, nil
}

// whereUsedObject selects the one object the command reports. Every kind but a
// document names a support header; DOCUMENT has its own typed loader, which is
// also the one the document describe command uses.
func (s Store) whereUsedObject(ctx context.Context, kind, name, mode string) (ObjectRef, error) {
	if kind == "document" {
		doc, err := s.selectDocument(ctx, name, mode)
		if err != nil {
			return ObjectRef{}, err
		}
		return ObjectRef{
			Role: "document", DXFElement: "document", DXFReference: "document",
			OI: doc.OI, Version: doc.Version, DisplayVersion: doc.DisplayVersion, Name: doc.Name,
			Status: doc.Status, StatusLabel: doc.StatusLabel,
		}, nil
	}
	table := whereUsedKindTable(kind)
	row, err := s.selectNamedRow(ctx, table, name, mode)
	if err != nil {
		return ObjectRef{}, err
	}
	status, statusLabel := rowStatus(table, row)
	return ObjectRef{
		Role:           kind,
		DXFElement:     objectRefDXFElement(kind),
		DXFReference:   objectRefDXFReference(kind),
		OI:             parseInt(row["OI"]),
		Version:        parseInt(row["VERSION"]),
		DisplayVersion: displayVersion(parseInt(row["VERSION"])),
		Name:           objectRefName(row),
		Status:         status,
		StatusLabel:    statusLabel,
	}, nil
}

// whereUsedMessageKind keeps --kind honest for the one table that stores three
// objects: a page or paragraph request must name a row of that class. The class
// check is the one both describes read their row through, so where-used and
// describe answer or refuse the same row the same way.
func (s Store) whereUsedMessageKind(ctx context.Context, kind, name, mode string) error {
	if kind != "paragraph" && kind != "page" {
		return nil
	}
	row, err := s.messageDescriptionColumns(ctx, name, mode)
	if err != nil {
		return err
	}
	return s.messageKindRefusal(ctx, kind, parseInt(row["OI"]), name)
}

// whereUsedWalk is one breadth-first pass over the reverse readers. Each node is
// expanded once per use role, which keeps a cycle, or one object reached by
// several routes in the same family, finite while still reporting every
// distinct section, document and application.
// whereUsedExpansions counts the nodes one walk expanded. It shows that the
// expanded key stops a second expansion of an object and route the level holds
// twice.
var whereUsedExpansions int

func (s Store) whereUsedWalk(ctx context.Context, kind string, object ObjectRef, mode string, result *WhereUsed, reached *whereUsedReached) error {
	level := []whereUsedNode{{kind: kind, ref: object}}
	expanded := map[string]bool{}
	seenDirect := map[string]bool{}
	seenImpact := map[string]bool{}
	for len(level) > 0 {
		// One level is read at once, in the order it is held, so the entries and
		// the published bound land where a node-at-a-time walk put them.
		answers, err := s.whereUsedLevelAnswers(ctx, level, mode)
		if err != nil {
			return err
		}
		var next []whereUsedNode
		for _, current := range level {
			key := current.kind + ":" + strconv.FormatInt(current.ref.OI, 10) + ":" + strconv.FormatInt(current.ref.Version, 10) + ":" + current.role
			if expanded[key] {
				continue
			}
			expanded[key] = true
			whereUsedExpansions++
			answer := answers[whereUsedAnswerKey(current.kind, current.ref.OI)]
			if answer == nil {
				answer = &whereUsedAnswer{}
			}
			for _, unknown := range answer.unknowns {
				unknown.Role = firstNonEmpty(current.role, unknown.Role)
				result.Unknown = appendWhereUsedUnknown(result.Unknown, unknown)
			}
			for _, user := range answer.users {
				// A relation row that names the queried object itself (a recursive
				// function, a self-referencing variable) is not a user of it.
				if sameWhereUsedUser(user.kind, user.ref, kind, object) {
					continue
				}
				role := current.role
				if role == "" {
					role = user.role
				}
				// The route names the users between the queried object and this
				// entry. The queried object itself is not one of them, and a step is
				// only added once the walk has left it.
				path := current.path
				if current.depth > 0 {
					path = append(append([]WhereUsedStep(nil), current.path...), whereUsedStep(current.kind, current.ref))
				}
				entry := whereUsedUse(user.kind, user.ref, role, path)
				entryKey := whereUsedEntryKey(entry)
				directEntry := current.role == ""
				var fresh, stopped bool
				if directEntry {
					fresh, stopped = whereUsedAppend(&result.Direct, seenDirect, entry, entryKey, reached)
					if fresh {
						reached.direct++
					}
				} else {
					_, stopped = whereUsedAppend(&result.Impact, seenImpact, entry, entryKey, reached)
				}
				if stopped {
					result.Summary.Truncated = true
				}
				if s.whereUsedWalks(user.kind) && len(path) < 32 && !sameWhereUsedUser(user.kind, user.ref, current.kind, current.ref) {
					next = append(next, whereUsedNode{kind: user.kind, ref: user.ref, role: role, path: path, depth: current.depth + 1})
				}
			}
		}
		level = next
	}
	return nil
}

// whereUsedAppend adds one entry unless its key is already listed, tallies the
// user into the impact classes either way, and reports whether the entry was new
// and whether the published bound stopped the list. An application entry is
// listed past the bound, the way maxWhereUsedEntries documents, so a bounded
// answer still names every application its counts claim.
func whereUsedAppend(list *[]WhereUsedUse, seen map[string]bool, entry WhereUsedUse, key string, reached *whereUsedReached) (fresh, stopped bool) {
	if seen[key] {
		return false, false
	}
	seen[key] = true
	reached.count(entry)
	if len(*list) >= maxWhereUsedEntries && entry.Kind != "application" {
		return true, true
	}
	*list = append(*list, entry)
	return true, false
}

// whereUsedReached tallies the distinct versions of each impact class the walk
// found, and how many distinct used-by entries it saw directly. The summary
// cannot read the published lists, because those stop at a bound while the walk
// keeps going: an object with hundreds of paragraph users fills the list with
// their sections first, and the documents and applications the same route
// reaches afterwards never enter a list. Counting what the walk saw keeps the
// bound on the lists from turning into an undercount in the counts - including
// the direct count, which names every used-by entry the walk reached and not the
// 1,000 it printed.
type whereUsedReached struct {
	direct       int
	sections     map[string]bool
	documents    map[string]bool
	applications map[string]bool
}

func newWhereUsedReached() *whereUsedReached {
	return &whereUsedReached{sections: map[string]bool{}, documents: map[string]bool{}, applications: map[string]bool{}}
}

func (r *whereUsedReached) count(entry WhereUsedUse) {
	key := strconv.FormatInt(entry.OI, 10) + ":" + strconv.FormatInt(entry.Version, 10)
	switch entry.Kind {
	case "section":
		r.sections[key] = true
	case "document":
		r.documents[key] = true
	case "application":
		r.applications[key] = true
	}
}

// whereUsedUser is one reverse-read answer: the user's class and identity.
type whereUsedUser struct {
	kind string
	ref  ObjectRef
	role string
}

// whereUsedUserRead reads the users of one object of the kind it is registered
// for, in the shape every reverse read of this walk has.
type whereUsedUserRead func(ctx context.Context, oi int64, mode string,
	shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error)

// whereUsedOwnUserRead names the users of a kind whose users this command finds
// on its own - in decoded component content, in a placement relation, or in a
// hierarchy row - rather than in the columns and relation rows the kind's describe
// command declares as its used-by families. This is the only place that names
// those kinds, and both questions the walk asks about a kind come from it: whether
// it can read the kind's users, and whether a used-by entry of that kind is a
// route the walk continues along.
//
// A style sheet is the one class the walk reaches under two words: the command's
// kind word is `stylesheet`, and the families that apply one name the class
// `style_sheet`, so the queried sheet and a sheet reached as a user are the same
// read either way.
func (s Store) whereUsedOwnUserRead(kind string) whereUsedUserRead {
	switch kind {
	case "variable":
		return s.whereUsedVariableUsers
	case "function":
		return s.whereUsedFunctionUsers
	case "rule":
		return s.whereUsedRuleUsers
	case "library_component":
		return func(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
			return s.whereUsedComponentReferenceUsers(ctx, "LIBCOMP_OI", WhereUsedComponent, oi, mode, shared)
		}
	case "page_template":
		return s.whereUsedPageTemplateUsers
	case "design_layer":
		return func(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
			return s.whereUsedComponentReferenceUsers(ctx, designLayerComponentColumn, WhereUsedComponent, oi, mode, shared)
		}
	case "stylesheet", "style_sheet":
		return s.whereUsedStyleSheetUsers
	case "data_file":
		return s.whereUsedDataFileUsers
	case "output_queue":
		return s.whereUsedOutputQueueUsers
	case "paragraph", "page", "section", "document", "message":
		return func(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
			return s.whereUsedHierarchyUsers(ctx, kind, oi, mode, shared)
		}
	}
	return nil
}

// whereUsedUsers reads the users of one object through the readers the
// describe commands run, and labels each with the role family that
// names the reference. A kind with a read of its own uses it; every
// other kind the command answers for names its users in the used-by families its
// describe command declares, read version-filtered the way every family of this
// walk is.
func (s Store) whereUsedUsers(ctx context.Context, kind string, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	if read := s.whereUsedOwnUserRead(kind); read != nil {
		return read(ctx, oi, mode, shared)
	}
	if usage, held := supportUsageForKind(kind); held {
		return s.whereUsedDeclaredUsers(ctx, oi, mode, usage, shared)
	}
	return nil, nil, nil
}

// whereUsedDeclaredUsers names the users of a kind whose users its describe command
// declares: the families describe reports as its used-by entries, read
// version-filtered the way every other family of this walk is. Each entry keeps the
// family word describe publishes it with, so the two answers name the same used-by
// entries and the same families.
func (s Store) whereUsedDeclaredUsers(ctx context.Context, oi int64, mode string, usage SupportUsage, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	if usage.AppliedValues {
		applied, err := s.whereUsedMetadataUsers(ctx, oi, mode)
		if err != nil {
			return nil, nil, err
		}
		users = append(users, applied...)
	}
	if len(usage.UsedBy) > 0 {
		owners, ownerUnknowns, err := s.whereUsedSupportObjects(ctx, oi, usage.UsedBy, shared)
		if err != nil {
			return nil, nil, err
		}
		for _, owner := range owners {
			users = append(users, whereUsedUser{kind: whereUsedSupportKind(owner), ref: owner.ref, role: owner.ref.Role})
		}
		unknowns = append(unknowns, ownerUnknowns...)
	}
	for _, column := range usage.ComponentUsedBy {
		uses, _, err := s.componentUsesByRef(ctx, column, oi, mode, 0)
		if err != nil {
			return nil, nil, err
		}
		uses, err = s.selectedComponentUses(ctx, uses)
		if err != nil {
			return nil, nil, err
		}
		ownerUsers, ownerUnknowns, err := s.whereUsedComponentOwners(ctx, uses, WhereUsedComponent, shared)
		if err != nil {
			return nil, nil, err
		}
		users = append(users, ownerUsers...)
		unknowns = append(unknowns, ownerUnknowns...)
	}
	for _, frameUse := range usage.LayoutFrameUsedBy {
		uses, _, err := s.layoutFrameUsesByRef(ctx, frameUse.Column, frameUse.Role, oi, mode, 0)
		if err != nil {
			return nil, nil, err
		}
		// A frame row belongs to the owner version it was written for, so an owner
		// that stopped naming the object in a later version keeps a row at the older
		// one. Only the placement at the owner version the mode publishes names a user.
		uses, err = s.selectedLayoutFrameUses(ctx, uses)
		if err != nil {
			return nil, nil, err
		}
		// A page frame is placed by a page, a paragraph, a library component or a
		// page template; the resolved owner names which, and the column is the route.
		for _, use := range uses {
			users = append(users, whereUsedUser{
				kind: use.OwnerKind,
				ref: ObjectRef{
					Role: frameUse.Role, DXFElement: use.DXFElement, DXFReference: use.DXFReference,
					OI: use.OwnerOI, Version: use.OwnerVersion, Name: use.OwnerName,
				},
				role: frameUse.Role,
			})
		}
	}
	return users, unknowns, nil
}

// selectedLayoutFrameUses drops the page-frame placements whose owner version is not
// the version the selected mode publishes, the check selectedComponentUses applies to
// a component row. A page frame stores the owner version it belongs to, so a page that
// stopped naming the object in a later version keeps its older row; publishing that
// row would name a user at a version that does not store the reference and would let
// obsolete entries consume the published list bound. A frame row that states no owner
// version has no version to compare, and the row itself is then the placement.
func (s Store) selectedLayoutFrameUses(ctx context.Context, uses []LayoutFrameUse) ([]LayoutFrameUse, error) {
	byTable := map[string][]int64{}
	for _, use := range uses {
		if table := componentOwnerTables.table(use.OwnerTN); table != "" && use.OwnerVersion != 0 {
			byTable[table] = append(byTable[table], use.OwnerOI)
		}
	}
	published := map[string]ObjectRef{}
	for table, ois := range byTable {
		kind := "message"
		switch table {
		case "LIBRARYCOMPONENT":
			kind = "library_component"
		case "PAGETEMPLATE":
			kind = "page_template"
		}
		refs, err := s.whereUsedOwnerRefs(ctx, kind, table, ois)
		if err != nil {
			return nil, err
		}
		for oi, ref := range refs {
			published[whereUsedComponentOwnerKey(table, oi)] = ref
		}
	}
	selected := make([]LayoutFrameUse, 0, len(uses))
	for _, use := range uses {
		table := componentOwnerTables.table(use.OwnerTN)
		if table == "" || use.OwnerVersion == 0 {
			selected = append(selected, use)
			continue
		}
		if ref, held := published[whereUsedComponentOwnerKey(table, use.OwnerOI)]; held && ref.Version == use.OwnerVersion {
			use.OwnerName = firstNonEmpty(use.OwnerName, ref.Name)
			selected = append(selected, use)
		}
	}
	return selected, nil
}

// whereUsedMetadataUsers names the objects that carry a value for one metadata
// declaration: the applied-value list that describe publishes as the declaration's
// used_by_objects. An applied value is the one use family whose owner table the
// row states itself, so its own row decides the class the walk continues from.
func (s Store) whereUsedMetadataUsers(ctx context.Context, oi int64, mode string) ([]whereUsedUser, error) {
	values, _, err := s.metadataAppliedValues(ctx, oi, mode)
	if err != nil {
		return nil, err
	}
	pageValues, err := s.pageComponentMetadataUses(ctx, oi, mode)
	if err != nil {
		return nil, err
	}
	values = append(values, pageValues...)
	users := make([]whereUsedUser, 0, len(values))
	for _, value := range values {
		users = append(users, whereUsedUser{
			kind: value.OwnerKind,
			ref: ObjectRef{
				Role: value.Role, DXFElement: value.OwnerDXFElement, DXFReference: value.OwnerDXFReference,
				OI: value.OwnerOI, Version: value.OwnerVersion, DisplayVersion: value.OwnerDisplayVersion, Name: value.OwnerName,
			},
			role: value.Role,
		})
	}
	return users, nil
}

func (s Store) whereUsedVariableUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	where, err := s.variableUsePartsAt(ctx, oi, mode, 0, shared)
	if err != nil {
		return nil, nil, err
	}
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	applicationOIs, err := s.whereUsedRelationOwners(ctx, "APPL_X_VARIABLE", "REF_OI", oi, "application", "APPLICATION", "", nil)
	if err != nil {
		return nil, nil, err
	}
	applications, err := s.resolveOIs(ctx, "application", "APPLICATION", applicationOIs)
	if err != nil {
		return nil, nil, err
	}
	for _, ref := range applications {
		users = append(users, whereUsedUser{kind: "application", ref: ref, role: WhereUsedPlacement})
	}
	// A run of this variable inside a component is recorded by that component's
	// rows in COMPONENT_X_VAR, and the component whose MANYVAR_OI names that list
	// is the holder: COMPONENT_X_VAR stores no owner table and no owner version, so
	// its OWNER_OI alone cannot say whether the holder is a paragraph, a page, a
	// library component or a page template. The component read behind the describe
	// list already names the owner the COMPONENT row stores, at the version that
	// holds the list, and already applies the mode, so the walk reads those facts
	// from the list instead of resolving the owner number as a paragraph.
	componentOwners := componentUsesOfRunHolders(where.Components)
	componentOwners, err = s.selectedComponentUses(ctx, componentOwners)
	if err != nil {
		return nil, nil, err
	}
	owners, ownerUnknowns, err := s.whereUsedComponentOwners(ctx, componentOwners, WhereUsedTextRun, shared)
	if err != nil {
		return nil, nil, err
	}
	users = append(users, owners...)
	unknowns = append(unknowns, ownerUnknowns...)
	dataFileOIs, err := s.whereUsedRelationOwners(ctx, "EX_DATAFILE_X_VAR", "REF_OI", oi, "data_file", "EX_DATAFILE", "", nil)
	if err != nil {
		return nil, nil, err
	}
	dataFiles, err := s.resolveOIs(ctx, "data_file", "EX_DATAFILE", dataFileOIs)
	if err != nil {
		return nil, nil, err
	}
	for _, ref := range dataFiles {
		users = append(users, whereUsedUser{kind: "data_file", ref: ref, role: WhereUsedDataFileMap})
	}
	// One data file, not one layout row: DATAAREA and XMLAREA can both map the
	// variable, and the layout list already names each file at the version the
	// mode selects, so the walk publishes one user per file and does not multiply
	// by areas. A mapping whose data-file header is missing or stores another
	// version names no file this walk can report; describe keeps publishing it,
	// because the mapping belongs to the variable either way.
	layoutByFile := map[int64]VariableDataFileLayoutUse{}
	for _, use := range where.DataFileLayouts {
		if use.ownerPresent {
			layoutByFile[use.DataFileOI] = use
		}
	}
	layoutFiles := make([]int64, 0, len(layoutByFile))
	for oi := range layoutByFile {
		layoutFiles = append(layoutFiles, oi)
	}
	sort.Slice(layoutFiles, func(i, j int) bool { return layoutFiles[i] < layoutFiles[j] })
	for _, fileOI := range layoutFiles {
		use := layoutByFile[fileOI]
		users = append(users, whereUsedUser{kind: "data_file", ref: ObjectRef{
			Role: "data_file", DXFElement: objectRefDXFElement("data_file"), DXFReference: objectRefDXFReference("data_file"),
			OI: use.DataFileOI, Version: use.DataFileVersion, DisplayVersion: use.DisplayVersion, Name: use.DataFileName,
			Status: use.Status, StatusLabel: use.StatusLabel,
		}, role: WhereUsedDataFileMap})
	}
	for _, use := range where.Metadata {
		if use.MetadataOI != 0 && use.OwnerOI == 0 {
			users = append(users, whereUsedUser{kind: "metadata", ref: ObjectRef{
				Role: "metadata", DXFElement: objectRefDXFElement("metadata"), DXFReference: objectRefDXFReference("metadata"),
				OI: use.MetadataOI, Name: use.MetadataName,
			}, role: WhereUsedMetadata})
			continue
		}
		ownerKind := use.OwnerKind
		if ownerKind == "" || strings.HasPrefix(ownerKind, "metadata_owner") {
			unknowns = append(unknowns, WhereUsedUnknown{Kind: firstNonEmpty(ownerKind, "metadata_owner"), OI: use.OwnerOI,
				Reason: "the metadata owner's table number has no reverse walk"})
			continue
		}
		if table := designmodel.MetadataOwnerTables()[strings.TrimSpace(use.OwnerTN)]; table != "" {
			owner, err := s.whereUsedOwnerRefs(ctx, ownerKind, table, []int64{use.OwnerOI})
			if err != nil {
				return nil, nil, err
			}
			if published, held := owner[use.OwnerOI]; !held || published.Version != use.OwnerVersion {
				continue
			}
		}
		users = append(users, whereUsedUser{kind: ownerKind, ref: ObjectRef{
			Role: ownerKind, DXFElement: use.OwnerDXFElement, DXFReference: use.OwnerDXFReference,
			OI: use.OwnerOI, Version: use.OwnerVersion, DisplayVersion: use.OwnerDisplayVersion, Name: use.OwnerName,
		}, role: WhereUsedMetadata})
	}
	objects, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, variableSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	unknowns = append(unknowns, supportUnknowns...)
	for _, owner := range objects {
		userKind := whereUsedSupportKind(owner)
		users = append(users, whereUsedUser{kind: userKind, ref: owner.ref, role: whereUsedFamily(userKind)})
	}
	formulaOIs, err := s.whereUsedRelationOwners(ctx, "E_VAR_X_E_VAR", "REF_OI", oi, "variable", "E_VARIABLE", "", nil)
	if err != nil {
		return nil, nil, err
	}
	formulaVariables, err := s.resolveOIs(ctx, "variable", "E_VARIABLE", formulaOIs)
	if err != nil {
		return nil, nil, err
	}
	for _, ref := range formulaVariables {
		users = append(users, whereUsedUser{kind: "variable", ref: ref, role: WhereUsedFormula})
	}
	return users, unknowns, nil
}

func (s Store) whereUsedFunctionUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	// A component calls this function in its rows of COMPONENT_X_FUNC.
	// COMPONENT.MANYFUNC_OI is not a second way to say that: it holds the OI of the
	// COMPONENT_X_FUNC list, so matching it against this function's OI names every
	// component whose function-list number happens to equal it.
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	contentUses, _, err := s.componentUsesByRelation(ctx, "COMPONENT_X_FUNC", "FUNCTION_OI", "content_function_reference", oi, mode, 0)
	if err != nil {
		return nil, nil, err
	}
	contentUses, err = s.selectedComponentUses(ctx, contentUses)
	if err != nil {
		return nil, nil, err
	}
	contentUsers, contentUnknowns, err := s.whereUsedComponentOwners(ctx, contentUses, WhereUsedFunction, shared)
	if err != nil {
		return nil, nil, err
	}
	users = append(users, contentUsers...)
	unknowns = append(unknowns, contentUnknowns...)
	support, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, functionSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	unknowns = append(unknowns, supportUnknowns...)
	for _, owner := range support {
		userKind := whereUsedSupportKind(owner)
		users = append(users, whereUsedUser{kind: userKind, ref: owner.ref, role: whereUsedFamily(userKind)})
	}
	return users, unknowns, nil
}

// functionSupportUses names every relation and column that references a function.
func functionSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "variable", Table: "E_VARIABLE", RelationTable: "E_VAR_X_FUNC", Role: "formula_function_variable"},
		{Kind: "variable", Table: "E_VARIABLE", Column: "VALFUNC_OI", Role: "validation_function_variable"},
		{Kind: "rule", Table: "LIBRARYRULE", RelationTable: "LIBRARYRULE_X_FUNC", Role: "rule_function_reference"},
		{Kind: "function", Table: "EFUNCTION", RelationTable: "EFUNC_X_FUNC", Role: "function_call_reference"},
		storageObjectUse("library_component_function", "library_component", "library_component_function_reference"),
		{Kind: "page", Table: "MESSAGE", Column: "INIT_FUNCTION_OI", Role: "page_init_function"},
		{Kind: "page", Table: "MESSAGE", Column: "VALIDATE_FUNC_OI", Role: "page_validate_function"},
	}
}

func (s Store) whereUsedRuleUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	// A component holds a rule of its own in RULE_OI. COMPONENT.MANYRULE_OI holds
	// the OI of the COMPONENT_X_RULE list instead, so the relation read below is
	// what names the components whose rule list contains this rule, and matching
	// the pointer against the rule's OI would name components by their list number.
	components, relationComponents, err := s.whereUsedRuleUseLists(ctx, oi, mode, shared)
	if err != nil {
		return nil, nil, err
	}
	found, foundUnknowns, err := s.whereUsedComponentOwners(ctx, components, WhereUsedRule, shared)
	if err != nil {
		return nil, nil, err
	}
	users = append(users, found...)
	unknowns = append(unknowns, foundUnknowns...)
	contentUsers, contentUnknowns, err := s.whereUsedComponentOwners(ctx, relationComponents, WhereUsedRule, shared)
	if err != nil {
		return nil, nil, err
	}
	users = append(users, contentUsers...)
	unknowns = append(unknowns, contentUnknowns...)
	support, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, ruleSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	unknowns = append(unknowns, supportUnknowns...)
	for _, owner := range support {
		userKind := whereUsedSupportKind(owner)
		users = append(users, whereUsedUser{kind: userKind, ref: owner.ref, role: WhereUsedRule})
	}
	return users, unknowns, nil
}

// whereUsedRuleUseLists reads the two component families that name one rule: the
// component's own RULE_OI column and the COMPONENT_X_RULE list its rows store. A
// walk level reads both families once for every rule it holds, so the lists come
// from the level read when it holds them.
func (s Store) whereUsedRuleUseLists(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]ComponentUse, []ComponentUse, error) {
	if shared != nil && shared.rules != nil {
		one := shared.rules[oi]
		return one.components, one.relationComponents, nil
	}
	components, _, err := s.componentUsesByRef(ctx, "RULE_OI", oi, mode, 0)
	if err != nil {
		return nil, nil, err
	}
	if components, err = s.selectedComponentUses(ctx, components); err != nil {
		return nil, nil, err
	}
	relationComponents, _, err := s.componentUsesByRelation(ctx, "COMPONENT_X_RULE", "RULE_OI", "content_rule_reference", oi, mode, 0)
	if err != nil {
		return nil, nil, err
	}
	if relationComponents, err = s.selectedComponentUses(ctx, relationComponents); err != nil {
		return nil, nil, err
	}
	return components, relationComponents, nil
}

// ruleSupportUses names every relation and column that references a library rule.
func ruleSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "document", Table: "DOCUMENT", Column: "RULE_OI", Role: "document_rule"},
		{Kind: "page", Table: "MESSAGE", Column: "RULE_OI", Role: "page_rule"},
		{Kind: "section", Table: "SECTION", Column: "RULE_OI", Role: "section_rule"},
		{Kind: "data_file", Table: "EX_DATAFILE", Column: "RULE_OI", Role: "data_file_rule"},
		{Kind: "banner_page", Table: "BANNER_PAGE", Column: "RULE_OI", Role: "banner_page_rule"},
		{Kind: "design_layer", Table: "DESIGN_LAYER", Column: "RULE_OI", Role: "design_layer_rule"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "RULE_OI", Role: "output_queue_rule"},
		{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "BREAK_RULE_OI", Role: "output_queue_break_rule"},
		storageObjectUse("library_component_rule", "library_component", "library_component_rule_reference"),
		// A library component keeps a rule of its own in RULE_OI, the column the
		// content tree reads under this role. Without it a rule two library
		// components keep is reported as unused.
		{Kind: "library_component", Table: "LIBRARYCOMPONENT", Column: "RULE_OI", Role: "library_component_rule_direct"},
	}
}

// whereUsedComponentReferenceUsers reads the components that name the object and
// reports their owners. The component's own owner is a page, paragraph, library
// component or page template, and its stored type decides which. A walk level
// that read every object's components in one statement hands them over on the
// shared state; a one-object answer reads its own.
func (s Store) whereUsedComponentReferenceUsers(ctx context.Context, column, role string, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	if shared != nil && shared.componentColumn == column && shared.componentRefs != nil {
		return s.whereUsedComponentOwners(ctx, shared.componentRefs[oi], role, shared)
	}
	uses, _, err := s.componentUsesByRef(ctx, column, oi, mode, 0)
	if err != nil {
		return nil, nil, err
	}
	uses, err = s.selectedComponentUses(ctx, uses)
	if err != nil {
		return nil, nil, err
	}
	return s.whereUsedComponentOwners(ctx, uses, role, shared)
}

// whereUsedPageTemplateUsers reads the one family the page template describe
// command publishes as a use: the MESSAGE rows whose PGTEMPLATE_OI names it. The
// row's own page type decides whether the user is a page or a paragraph, so the
// same reader that names a component owner names this one.
func (s Store) whereUsedPageTemplateUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	support, unknowns, err := s.whereUsedSupportObjects(ctx, oi, pageTemplateSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	return whereUsedFamilyUsers(support, WhereUsedPlacement), unknowns, nil
}

// pageTemplateSupportUses names the one family a page template is used by: the
// MESSAGE rows whose PGTEMPLATE_OI names it.
func pageTemplateSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "page", Table: "MESSAGE", Column: "PGTEMPLATE_OI", Role: WhereUsedPlacement},
	}
}

// whereUsedFamilyUsers names every support owner as a user under one role family,
// keeping the class the owner's own row states.
func whereUsedFamilyUsers(owners []whereUsedSupportOwner, role string) []whereUsedUser {
	users := make([]whereUsedUser, 0, len(owners))
	for _, owner := range owners {
		users = append(users, whereUsedUser{kind: whereUsedSupportKind(owner), ref: owner.ref, role: role})
	}
	return users
}

// whereUsedStyleSheetUsers reads every family the stylesheet describe command
// publishes as a use. A style sheet is applied by a column of the object that
// applies it - a page, a page template, a message template, a message type or a
// library component - and by a row of APPL_X_STYLESHEET for an application.
func (s Store) whereUsedStyleSheetUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	support, unknowns, err := s.whereUsedSupportObjects(ctx, oi, styleSheetSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	return whereUsedFamilyUsers(support, WhereUsedStyleSheet), unknowns, nil
}

// styleSheetSupportUses names every relation and column that applies a style
// sheet.
func styleSheetSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_STYLESHEET", Role: "application_style_sheet"},
		{Kind: "page", Table: "MESSAGE", Column: "STYLESHEET_OI", Role: "page_style_sheet"},
		{Kind: "page_template", Table: "PAGETEMPLATE", Column: "STYLESHEET_OI", Role: "page_template_style_sheet"},
		{Kind: "page_template", Table: "PAGETEMPLATE", Column: "DEFSTYLESHEET_OI", Role: "page_template_default_style_sheet"},
		{Kind: "template", Table: "E_TEMPLATE", Column: "STYLESHEET_OI", Role: "template_style_sheet"},
		{Kind: "template", Table: "E_TEMPLATE", Column: "DEFSTYLESHEET_OI", Role: "template_default_style_sheet"},
		{Kind: "message_type", Table: "MESSAGETYPE", Column: "DEFSTYLESHEET_OI", Role: "message_type_default_style_sheet"},
		{Kind: "library_component", Table: "LIBRARYCOMPONENT", Column: "STYLESHEET_OI", Role: "library_component_style_sheet"},
	}
}

// whereUsedMessageClass answers which class a MESSAGE owner is from the page type
// its own row stores, and it asks the classifier the published design state
// already asks instead of holding a second rule here: MSGPAGETYPE 8 is a
// paragraph, MSGPAGETYPE 0 is the row the stored DXF export writes as
// `<dlg:message>`, and every other code the format's enumeration covers is a page
// arrangement. That contract's class words are the class words this command
// already publishes, so nothing here renames one. A code that enumeration does not
// cover states nothing, and the walk then reports the owner as a message and puts
// the gap in `unknown` - the same thing it does for a component owner with no
// stored page type - rather than claiming a class the row does not state.
func whereUsedMessageClass(pageType int64) (string, bool) {
	return designstate.ObjectTypeForMessagePageType(pageType)
}

// whereUsedComponentOwners reports the owner behind every component use. The
// owner TN is what says whether the component sits on a page or paragraph (both
// MESSAGE), on a library component, or on a page template, so that one column
// decides the class and its own stored page type decides page versus paragraph.
func (s Store) whereUsedComponentOwners(ctx context.Context, uses []ComponentUse, role string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	messageOIs := make([]int64, 0, len(uses))
	for _, use := range uses {
		if componentOwnerKind(use.OwnerTN) == "message" {
			messageOIs = append(messageOIs, use.OwnerOI)
		}
	}
	pageTypes := map[int64]int64(nil)
	if shared != nil {
		pageTypes = shared.pageTypes
	}
	if pageTypes == nil {
		var err error
		if pageTypes, err = s.MessagePageTypes(ctx, messageOIs); err != nil {
			return nil, nil, err
		}
	}
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	seen := map[string]bool{}
	for _, use := range uses {
		kind := componentOwnerKind(use.OwnerTN)
		if strings.HasPrefix(kind, "component_owner") {
			unknowns = append(unknowns, WhereUsedUnknown{Kind: kind, OI: use.OwnerOI, Role: role,
				Reason: "the component owner's table number has no reverse walk"})
			continue
		}
		if kind == "message" {
			pageType, ok := pageTypes[use.OwnerOI]
			switch {
			case !ok:
				kind = "message"
				unknowns = append(unknowns, WhereUsedUnknown{Kind: "message", OI: use.OwnerOI, Role: role,
					Reason: "MESSAGE stores no page type for this component owner, so the walk treats it as both a paragraph and a page"})
			default:
				class, stated := whereUsedMessageClass(pageType)
				if !stated {
					kind = "message"
					unknowns = append(unknowns, WhereUsedUnknown{Kind: "message", OI: use.OwnerOI, Role: role,
						Reason: "MESSAGE stores a page type the stored enumeration does not cover, so the walk cannot name this component owner's class"})
				} else {
					kind = class
				}
			}
		}
		key := kind + ":" + strconv.FormatInt(use.OwnerOI, 10) + ":" + strconv.FormatInt(use.OwnerVersion, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		users = append(users, whereUsedUser{kind: kind, ref: ObjectRef{
			Role: kind, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind),
			OI: use.OwnerOI, Version: use.OwnerVersion, DisplayVersion: displayVersion(use.OwnerVersion), Name: use.OwnerName,
		}, role: role})
	}
	return users, unknowns, nil
}

func (s Store) whereUsedHierarchyUsers(ctx context.Context, kind string, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	var users []whereUsedUser
	var unknowns []WhereUsedUnknown
	switch kind {
	case "paragraph", "page", "message":
		// A MESSAGE row is a paragraph, a page, or the message class.
		// Both placement relations are read because the class word only narrows
		// which relation normally names the row, and a real placement must not
		// be dropped because of it.
		if kind != "page" {
			sections, err := s.sectionObjectUses(ctx, "SECTION_X_PARA", oi, mode, shared)
			if err != nil {
				return nil, nil, err
			}
			for _, use := range sections {
				users = append(users, whereUsedUser{kind: "section", ref: ObjectRef{
					Role: "section", DXFElement: "section", DXFReference: "section",
					OI: use.SectionOI, Version: use.SectionVersion, DisplayVersion: use.DisplayVersion, Name: use.SectionName,
					Status: use.Status, StatusLabel: use.StatusLabel,
				}, role: WhereUsedPlacement})
			}
		}
		if kind != "paragraph" {
			documents, err := s.pageDocumentUses(ctx, oi, mode)
			if err != nil {
				return nil, nil, err
			}
			for _, use := range documents {
				users = append(users, whereUsedUser{kind: "document", ref: ObjectRef{
					Role: "document", DXFElement: "document", DXFReference: "document",
					OI: use.DocumentOI, Version: use.DocumentVersion, DisplayVersion: use.DisplayVersion, Name: use.DocumentName,
					Status: use.Status, StatusLabel: use.StatusLabel,
				}, role: WhereUsedPlacement})
			}
			// A page is used by more than the documents that place it, and the
			// class word does not narrow that either: a MESSAGE row of any page type
			// can store a pointer at it.
			pointed, pointedUnknowns, err := s.pageUsers(ctx, oi, mode, shared)
			if err != nil {
				return nil, nil, err
			}
			users = append(users, pointed...)
			unknowns = append(unknowns, pointedUnknowns...)
		}
	case "section":
		parents, err := s.sectionObjectUses(ctx, "SECTION_X_SECTION", oi, mode, shared)
		if err != nil {
			return nil, nil, err
		}
		for _, use := range parents {
			users = append(users, whereUsedUser{kind: "section", ref: ObjectRef{
				Role: "section", DXFElement: "section", DXFReference: "section",
				OI: use.SectionOI, Version: use.SectionVersion, DisplayVersion: use.DisplayVersion, Name: use.SectionName,
				Status: use.Status, StatusLabel: use.StatusLabel,
			}, role: WhereUsedPlacement})
		}
		documents, err := s.documentObjectUses(ctx, "DOCUMENT_X_SECTION", oi, mode, shared)
		if err != nil {
			return nil, nil, err
		}
		for _, use := range documents {
			users = append(users, whereUsedUser{kind: "document", ref: ObjectRef{
				Role: "document", DXFElement: "document", DXFReference: "document",
				OI: use.DocumentOI, Version: use.DocumentVersion, DisplayVersion: use.DisplayVersion, Name: use.DocumentName,
				Status: use.Status, StatusLabel: use.StatusLabel,
			}, role: WhereUsedPlacement})
		}
	case "document":
		applications, err := s.documentApplications(ctx, oi, mode)
		if err != nil {
			return nil, nil, err
		}
		// documentApplications names each placing application at the version the
		// mode selects, the same version this impact answer reports - including the
		// approved fallback for a WIP-only application.
		for _, use := range applications {
			users = append(users, whereUsedUser{kind: "application", ref: ObjectRef{
				Role: "application", DXFElement: "application", DXFReference: "application",
				OI: use.OI, Version: use.Version, DisplayVersion: use.DisplayVersion, Name: use.Name,
				Status: use.Status, StatusLabel: use.StatusLabel,
			}, role: WhereUsedPlacement})
		}
	}
	return users, unknowns, nil
}

// pageReferenceFamilies names every stored column and relation that points at a
// page besides the document that places it, and it is the one list three answers
// read: `object where-used --kind page` walks every entry here, `object describe
// --kind page` publishes the same entries through pageUsers, and
// `object list --unused --kind page` anti-joins the same table and column
// (see unused.go). Each entry's role word is the one the describe and content-tree
// readers already publish for that column, and the answer publishes that word, so
// the relation that names a page is visible in the use and not only in its class.
// The inserter relation keeps its class word because no reader publishes it.
//
// What may be walked is decided by the class the stored number names, not by the
// table a relation row sits in. The reference registry names the target of every
// column that references another object, and only a column registered at the
// MESSAGE table can name the page an answer is about. The first three families
// are the reverse lists `page describe` prints beside the page it describes: the
// pages and paragraphs whose page flow prints the queried page (the letter
// overflow page every letter flows onto is the everyday case), the document that
// names it as its back page, and the banner page that prints over it. The rest
// are the registry's other MESSAGE pointers: a section's design page, an output
// queue's message, a search key's page, an inserter device's message, a queue's
// five bundle cover and five bundle trailer pages, an application search key's
// page, a recipient profile's cover and data pages, a campaign's teaser, a
// library component's message list and the object-list item that shows the page.
// A page any of them names is used, so `--unused` never lists it. The queue
// labels are the stored "queue bundle cover page" and "queue bundle trailer
// page" marks.
//
// A column registered at another table is not walked even when the catalog knows
// the relation. APPL_X_EMPDESIGN.REF_OI, the interactive view an application shows,
// is registered at CONTAINER_LABEL, so its number names a container label that
// merely shares a page's number: that family would name an application that
// does not use the page. The campaign's message relation is the one family the
// registry does not list; that relation names a MESSAGE row by its own shape.
//
// The families come from the registry, and a given repository need not hold a
// row for each of them.

// objectListMessageClasses are the class numbers an object-list item is
// registered at for a row of the MESSAGE table. OI is unique within MESSAGE,
// so each of them beside a page's number is that page; the same column is
// registered at twelve other classes, and a row whose number names one of those is
// a different object that merely shares the number.
var objectListMessageClasses = []int64{21, 24, 205}

var pageReferenceFamilies = []SupportObjectUse{
	// The owner's own page type says whether this user is a page or a paragraph,
	// because a paragraph stores FLOWTOPAGE_OI the same way a page does.
	{Kind: "page", Table: "MESSAGE", Column: "FLOWTOPAGE_OI", Role: "flow_source_page"},
	{Kind: "document", Table: "DOCUMENT", Column: "BACKPAGE_OI", Role: "document_back_page"},
	{Kind: "banner_page", Table: "BANNER_PAGE", Column: "PAGE_OI", Role: "banner_page_page"},
	{Kind: "section", Table: "SECTION", Column: "DESIGNPAGE_OI", Role: "section_design_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", RelationTable: "OUTPUT_Q_X_MESSAGE", RelationColumn: "REF_OI", Role: "output_queue_message"},
	{Kind: "campaign", Table: "CAMPAIGN", RelationTable: "CAMPAIGN_X_MESSAGE", RelationColumn: "REF_OI", Role: "campaign_message"},
	{Kind: "search_key", Table: "E_LIBSEARCHKEY", Column: "PAGE_OI", Role: "search_key_page"},
	{Kind: "inserter", Table: "INSERT_DEVICE", RelationTable: "INSERT_DEV_X_MSG", RelationColumn: "REF_OI", Role: "inserter"},
	{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_SEARCHKEY", RelationColumn: "PAGE_OI", Role: "application_search_key_page"},
	{Kind: "recipient_profile", Table: "RECIPIENT_PROFILE", Column: "COVER_PAGE_OI", Role: "recipient_profile_cover_page"},
	{Kind: "recipient_profile", Table: "RECIPIENT_PROFILE", Column: "DATA_PAGE_OI", Role: "recipient_profile_data_page"},
	{Kind: "campaign", Table: "CAMPAIGN", Column: "TEASER_OI", Role: "campaign_teaser"},
	{Kind: "library_component", Table: "LIBRARYCOMPONENT", RelationTable: "LIBCOMP_X_MESS", RelationColumn: "REF_OI", Role: "library_component_message"},
	{Kind: "object_list", Table: "OBJECTLIST", RelationTable: "OBJECTLIST_ITEM", RelationColumn: "REF_OI", Role: "object_list_page",
		TypeColumn: "REF_TABLE", TypeValues: objectListMessageClasses},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGTOP1", Role: "output_queue_bundle_cover_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGTOP2", Role: "output_queue_bundle_cover_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGTOP3", Role: "output_queue_bundle_cover_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGTOP4", Role: "output_queue_bundle_cover_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGTOP5", Role: "output_queue_bundle_cover_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGBOT1", Role: "output_queue_bundle_trailer_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGBOT2", Role: "output_queue_bundle_trailer_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGBOT3", Role: "output_queue_bundle_trailer_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGBOT4", Role: "output_queue_bundle_trailer_page"},
	{Kind: "output_queue", Table: "OUTPUT_QUEUE", Column: "OI_BUNDLEPGBOT5", Role: "output_queue_bundle_trailer_page"},
}

// pageUsers is the one list of objects that use a page, and both commands read
// it: `object where-used --kind page` walks every entry and `object describe --kind
// page` publishes the same entries beside the page, so the two answers cannot name
// different users of one page. Each family is read at the owner version the selected
// mode publishes by the same support-owner read the other kinds use.
// A MESSAGE owner from the flow column is published by the class its own row
// stores, so the paragraph that flows onto a page is named a paragraph, the way the
// component walk already names it.
func (s Store) pageUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	// A component names its entry message in its rows of COMPONENT_X_MESS.
	// COMPONENT.MANYMESSAGE_OI is not a second way to say that: like the other
	// COMPONENT_X_* pointers it holds the OI of that list, so the list rows say who
	// holds the message.
	componentUses := []ComponentUse(nil)
	if shared != nil && shared.components != nil {
		componentUses = shared.components[oi]
	} else {
		uses, _, err := s.componentUsesByRelation(ctx, "COMPONENT_X_MESS", "MESSAGE_OI", "content_message_reference", oi, mode, 0)
		if err != nil {
			return nil, nil, err
		}
		if componentUses, err = s.selectedComponentUses(ctx, uses); err != nil {
			return nil, nil, err
		}
	}
	users, unknowns, err := s.whereUsedComponentOwners(ctx, componentUses, WhereUsedComponent, shared)
	if err != nil {
		return nil, nil, err
	}
	owners, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, pageReferenceFamilies, shared)
	if err != nil {
		return nil, nil, err
	}
	unknowns = append(unknowns, supportUnknowns...)
	for _, owner := range owners {
		userKind := whereUsedSupportKind(owner)
		users = append(users, whereUsedUser{kind: userKind, ref: owner.ref, role: owner.ref.Role})
	}
	return users, unknowns, nil
}

func (s Store) whereUsedDataFileUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	users, err := s.whereUsedPlacementUsers(ctx, dataFilePlacementRelations, oi)
	if err != nil {
		return nil, nil, err
	}
	objects, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, dataFileSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	for _, owner := range objects {
		userKind := whereUsedSupportKind(owner)
		users = append(users, whereUsedUser{kind: userKind, ref: owner.ref, role: whereUsedFamily(userKind)})
	}
	return users, supportUnknowns, nil
}

// whereUsedOutputQueueUsers walks the relations the schema registers at
// OUTPUT_QUEUE and the one column that references the queue.
func (s Store) whereUsedOutputQueueUsers(ctx context.Context, oi int64, mode string, shared *whereUsedLevelRead) ([]whereUsedUser, []WhereUsedUnknown, error) {
	users, err := s.whereUsedPlacementUsers(ctx, outputQueuePlacementRelations, oi)
	if err != nil {
		return nil, nil, err
	}
	support, supportUnknowns, err := s.whereUsedSupportObjects(ctx, oi, outputQueueSupportUses(), shared)
	if err != nil {
		return nil, nil, err
	}
	for _, owner := range support {
		users = append(users, whereUsedUser{kind: whereUsedSupportKind(owner), ref: owner.ref, role: owner.ref.Role})
	}
	return users, supportUnknowns, nil
}

// outputQueuePlacementRelations names the two relation rows registered at
// OUTPUT_QUEUE (APPL_X_QUEUE.REF_OI and APPL_SEARCHKEY.OUTPUTQUEUE_OI). The
// application's TC preview pointer and barcode-prefix output are registered at
// OUTDEV, so their numbers name an output device and are not users of this queue:
// reading them here would name applications whose device merely shares a number
// with the queue.
var outputQueuePlacementRelations = []SupportObjectUse{
	{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_X_QUEUE", Role: WhereUsedPlacement},
	{Kind: "application", Table: "APPLICATION", RelationTable: "APPL_SEARCHKEY", RelationColumn: "OUTPUTQUEUE_OI", Role: WhereUsedPlacement},
}

// outputQueueSupportUses names the one column that references an output queue.
func outputQueueSupportUses() []SupportObjectUse {
	return []SupportObjectUse{
		{Kind: "search_key", Table: "E_LIBSEARCHKEY", Column: "OUTPUTQUEUE_OI", Role: "search_key_output_queue"},
	}
}

// designLayerComponentColumn names the one column that places a design layer. A
// design layer has no array of its own, so no MANY*_OI list pointer stands
// between an owner and it, and the registry records exactly this column against
// DESIGN_LAYER.
const designLayerComponentColumn = "DESIGNLAYER_OI"

// designLayerSupportUses states that one column as a use family. It names no owner
// class, because the component row's own type says whether its owner is a page, a
// paragraph, a library component or a page template: the walk resolves the owner
// rather than naming it here.
func designLayerSupportUses() []SupportObjectUse {
	return []SupportObjectUse{{Table: "COMPONENT", Column: designLayerComponentColumn, Role: WhereUsedComponent}}
}

// whereUsedPlacementUsers reads the relation rows that place an object in an
// application and names each application that owns one as a user. Every family
// here names the same owner class, which the first entry states. These relations
// carry no owner version, so the owner read resolves each application to the
// version the selected mode publishes; a placement whose owner the repository no
// longer publishes names no user.
func (s Store) whereUsedPlacementUsers(ctx context.Context, relations []SupportObjectUse, oi int64) ([]whereUsedUser, error) {
	var owners []int64
	for _, relation := range relations {
		found, err := s.whereUsedRelationOwners(ctx, relation.RelationTable, firstNonEmpty(relation.RelationColumn, "REF_OI"), oi,
			relation.Kind, relation.Table, relation.TypeColumn, relation.TypeValues)
		if err != nil {
			return nil, err
		}
		owners = append(owners, found...)
	}
	placed, err := s.resolveOIs(ctx, relations[0].Kind, relations[0].Table, owners)
	if err != nil {
		return nil, err
	}
	users := make([]whereUsedUser, 0, len(placed))
	for _, ref := range placed {
		users = append(users, whereUsedUser{kind: relations[0].Kind, ref: ref, role: relations[0].Role})
	}
	return users, nil
}

// whereUsedWalkedFamilies names every stored family that `object where-used`
// reads for a kind whose users a walk of its own finds: the families the
// level read shares, the placement relations that read resolves to applications,
// and the component column that places a design layer. A kind the shared
// declaration serves answers nil, because its declared families already name
// every family that command reads.
//
// `object list --unused` derives its anti-join from here, so the two commands
// check the same stored rows: a family where-used reads and the filter does not
// would offer an object as one nobody uses while the walk still names its owner.
func whereUsedWalkedFamilies(kind string) []SupportObjectUse {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "page_template":
		return pageTemplateSupportUses()
	case "stylesheet", "style_sheet":
		return styleSheetSupportUses()
	case "design_layer":
		return designLayerSupportUses()
	case "data_file":
		return append(dataFileSupportUses(), dataFilePlacementRelations...)
	case "output_queue":
		return append(outputQueueSupportUses(), outputQueuePlacementRelations...)
	}
	return nil
}

// whereUsedOwnerRefs resolves each owner OI to the version the selected mode
// publishes: the newest stored version in latest mode, the approved version in
// approved mode with the same fallback to the newest version the reference
// header reader applies, so a WIP-only owner keeps its published fallback
// version.
func (s Store) whereUsedOwnerRefs(ctx context.Context, kind, table string, ois []int64) (map[int64]ObjectRef, error) {
	refs, err := s.resolveOIs(ctx, kind, table, ois)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]ObjectRef, len(refs))
	for _, ref := range refs {
		result[ref.OI] = ref
	}
	return result, nil
}

// whereUsedRelationOwners keeps only the owner OIs whose published version carries
// the relation row. A versioned relation stores both columns, so resolving an owner
// OI to a selected version without comparing the stored owner version attributes a
// historical row to a version that never had it. A table without a VERSION column
// stores one row per object, so the relation row is the row and there is no version
// to compare, which is also true for the support owners. A relation
// table that stores no OWNER_VERSION column at all - FONTFACE_X_FONT and
// CONTAINERLBL_X_CSS are two - records one placement per owner the same way, and each
// of them names one class of target, so the row that names the object is the whole
// answer and there is no class term to add. `typeColumn` and `typeValues` are the
// stored class column of a polymorphic relation and the class numbers of the object
// being walked; an empty typeColumn names a relation column that holds one class.
func (s Store) whereUsedRelationOwners(ctx context.Context, relationTable, column string, refOI int64, kind, ownerTable, typeColumn string, typeValues []int64) ([]int64, error) {
	exists, err := s.tableExists(ctx, relationTable)
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("reverse references require the shared read model")
	}
	placements, err := s.tableHasColumn(ctx, relationTable, "OWNER_VERSION")
	if err != nil {
		return nil, err
	}
	if !placements {
		owners, _, err := s.readModel.ReferencingOwners(ctx, relationTable, column, refOI)
		return owners, err
	}
	rows, _, err := s.readModel.RelationOwnerPlacements(ctx, relationTable, column, refOI, relationTypeFilter(typeColumn, typeValues))
	if err != nil {
		return nil, err
	}
	owners := make([]relationOwnerRow, 0, len(rows))
	for _, row := range rows {
		oi, err := designmodel.RelationLong(row["OWNER_OI"])
		if err != nil {
			return nil, fmt.Errorf("%s OWNER_OI: %w", relationTable, err)
		}
		version, err := designmodel.RelationLong(row["OWNER_VERSION"])
		if err != nil {
			return nil, fmt.Errorf("%s OWNER_VERSION: %w", relationTable, err)
		}
		if oi == 0 {
			continue
		}
		owners = append(owners, relationOwnerRow{oi: oi, version: version})
	}
	ois := relationOwnerOIs(owners)
	if len(ois) == 0 {
		return nil, nil
	}
	ownerVersioned, err := s.tableHasColumn(ctx, ownerTable, "VERSION")
	if err != nil {
		return nil, err
	}
	if !ownerVersioned {
		return uniqueInt64s(ois), nil
	}
	return s.whereUsedPublishedRelationOwners(ctx, kind, ownerTable, owners)
}

// relationOwnerRow is one stored relation row's owner pair, kept so the version
// the mode publishes can be compared with the version the row names.
type relationOwnerRow struct{ oi, version int64 }

func relationOwnerOIs(owners []relationOwnerRow) []int64 {
	ois := make([]int64, 0, len(owners))
	for _, owner := range owners {
		ois = append(ois, owner.oi)
	}
	return ois
}

// whereUsedPublishedRelationOwners keeps the owners whose published version is the
// version the relation row names, so a historical relation is not attributed to a
// version that never held it.
func (s Store) whereUsedPublishedRelationOwners(ctx context.Context, kind, ownerTable string, owners []relationOwnerRow) ([]int64, error) {
	published, err := s.whereUsedOwnerRefs(ctx, kind, ownerTable, relationOwnerOIs(owners))
	if err != nil {
		return nil, err
	}
	return ownersAtPublishedVersion(owners, published), nil
}

// ownersAtPublishedVersion keeps the placements whose recorded owner version is
// the version the mode publishes, sorted once per owner.
func ownersAtPublishedVersion(owners []relationOwnerRow, published map[int64]ObjectRef) []int64 {
	kept := map[int64]bool{}
	for _, owner := range owners {
		if ref, held := published[owner.oi]; held && ref.Version == owner.version {
			kept[owner.oi] = true
		}
	}
	result := make([]int64, 0, len(kept))
	for oi := range kept {
		result = append(result, oi)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

// relationTypeFilter is the stored class term of a polymorphic relation column: a
// row naming another class with this number is a different object that shares it,
// so it must not reach the answer.
func relationTypeFilter(typeColumn string, typeValues []int64) rowstore.Predicate {
	if typeColumn == "" {
		return nil
	}
	values := make([]rowstore.Value, 0, len(typeValues))
	for _, value := range typeValues {
		values = append(values, rowstore.Int32Value(int32(value)))
	}
	return rowstore.Predicate{{Column: typeColumn, Values: values}}
}

// whereUsedColumnOwners keeps only the owner OIs whose published version still
// stores the reference in that column. A column loses the referencing row's
// version, so the published row is read back and the column compared. A table
// without a VERSION column stores one row per object - MESSAGETYPE is one - so it
// has no version to compare, and the row that named the object is the row.
func (s Store) whereUsedColumnOwners(ctx context.Context, table, column string, refOI int64, kind string) ([]int64, error) {
	ois, err := s.refObjectOwnerOIs(ctx, table, column, refOI)
	if err != nil || len(ois) == 0 {
		return nil, err
	}
	versioned, err := s.tableHasColumn(ctx, table, "VERSION")
	if err != nil {
		return nil, err
	}
	if !versioned {
		return uniqueInt64s(ois), nil
	}
	published, err := s.whereUsedOwnerRefs(ctx, kind, table, ois)
	if err != nil {
		return nil, err
	}
	versions := map[int64]int64{}
	for oi, ref := range published {
		if ref.Version != 0 {
			versions[oi] = ref.Version
		}
	}
	if len(versions) == 0 {
		return nil, nil
	}
	rows, err := s.rowsByObjectVersion(ctx, table, "OI, VERSION, "+column, versions)
	if err != nil {
		return nil, err
	}
	var result []int64
	for _, oi := range uniqueInt64s(ois) {
		if _, held := versions[oi]; !held {
			continue
		}
		row, found := rows[oi]
		if !found || parseInt(row[column]) != refOI {
			continue
		}
		result = append(result, oi)
	}
	return result, nil
}

// whereUsedSupportOwner is one support-column owner and the class its own row
// says it is. class is filled only for a MESSAGE owner, the one table that stores
// pages, paragraphs and the message class side by side; every other
// owner's class is the class the SupportObjectUse already names for that family.
type whereUsedSupportOwner struct {
	ref   ObjectRef
	class string
	kind  string
}

// whereUsedSupportKind returns the class a support-column owner is: the class its
// row stores for a MESSAGE owner, and for every other owner the class the family
// it was read through names. The class comes from the use and not from the route,
// because a route word can end in the object it reaches rather than start with
// it: E_VARIABLE.VALFUNC_OI is read with the route word
// "validation_function_variable", and deriving the class from that word published
// the variable that names a validation function as a class of its own, which no
// walk follows.
func whereUsedSupportKind(owner whereUsedSupportOwner) string {
	if owner.class != "" {
		return owner.class
	}
	return owner.kind
}

// whereUsedResolveSupportOwner resolves one support-column owner into the ref to
// publish and, for a MESSAGE owner, the class word that replaces the class its
// column names. supportUseOwnerKind answers that class from the page type the
// owner's own row stores, the same answer `object describe` publishes, and a
// MESSAGE row that states no class publishes the message class and returns the
// unknown that names the gap.
func (s Store) whereUsedResolveSupportOwner(ctx context.Context, use SupportObjectUse, ownerOI int64,
	pageTypes map[int64]int64) (whereUsedSupportOwner, *WhereUsedUnknown, error) {
	kind, stated := supportUseOwnerKind(use, ownerOI, pageTypes)
	class := ""
	var unknown *WhereUsedUnknown
	if use.Table == "MESSAGE" {
		class = kind
		if !stated {
			unknown = &WhereUsedUnknown{Kind: "message", OI: ownerOI, Role: use.Role,
				Reason: "MESSAGE states no single page type the stored enumeration covers for this owner, so the walk publishes it as a message and cannot name its class"}
		}
	}
	ref, err := s.lookupObjectRef(ctx, kind, use.Table, use.Role, ownerOI)
	return whereUsedSupportOwner{ref: ref, class: class, kind: kind}, unknown, err
}

// supportObjectOwnerUse is one used-by entry before it is named: the use family
// that reaches it and the object number that stores the reference.
type supportObjectOwnerUse struct {
	use SupportObjectUse
	// useIndex is the position of the use family that reached this entry, kept so a
	// bounded list can spread its entries across families without comparing a use
	// struct that holds a slice.
	useIndex int
	ownerOI  int64
}

// usedByWithinCeiling publishes at most `ceiling` used-by entries of one describe
// answer. When the answer is longer it takes the entries from each use family - each
// role the answer publishes - in turn instead of from the families the reverse walk
// reaches first, so a list that has to stop still names an object of every family
// that stores the reference: the 1,000 entries of a heavily used style sheet would
// otherwise be page uses alone and hide the application uses and the page-template
// uses of the same style sheet. Two roles of one object kind are two families, so
// `page_template_style_sheet` and `page_template_default_style_sheet` each take a
// turn.
func usedByWithinCeiling(owners []supportObjectOwnerUse, ceiling int) ([]supportObjectOwnerUse, bool) {
	if ceiling <= 0 || len(owners) <= ceiling {
		return owners, false
	}
	// The entries arrive grouped by the use that named them, lowest object number
	// first inside each group. One cursor per group spreads the published list and
	// keeps each family's entries in that same order.
	groups := ownerUseGroups(owners)
	next := make([]int, len(groups))
	for i, group := range groups {
		next[i] = group.start
	}
	kept := make([]supportObjectOwnerUse, 0, ceiling)
	for len(kept) < ceiling {
		progressed := false
		for i := range groups {
			if next[i] >= groups[i].end {
				continue
			}
			kept = append(kept, owners[next[i]])
			next[i]++
			progressed = true
			if len(kept) == ceiling {
				break
			}
		}
		if !progressed {
			break
		}
	}
	return kept, true
}

// pageUsersWithinCeiling publishes at most `ceiling` of the users pageUsers reads,
// the bound `object describe --kind page` shares with every other describe used-by
// list. When the answer is longer it takes the entries from each role in turn
// instead of from the roles the reverse walk reaches first, so the list that has to
// stop still names a user of every family that stores the pointer: a page used
// by a thousand sections would otherwise publish sections alone and hide the
// document, output queue and campaign that name the same page.
func pageUsersWithinCeiling(users []whereUsedUser, ceiling int) ([]whereUsedUser, bool) {
	if ceiling <= 0 || len(users) <= ceiling {
		return users, false
	}
	// The entries arrive grouped by the role that named them, lowest object number
	// first inside each role, so one cursor per group spreads the published list.
	groups := []ownerUseGroup{{}}
	for i := 1; i < len(users); i++ {
		if users[i].role == users[i-1].role {
			continue
		}
		groups[len(groups)-1].end = i
		groups = append(groups, ownerUseGroup{start: i})
	}
	groups[len(groups)-1].end = len(users)
	next := make([]int, len(groups))
	for i, group := range groups {
		next[i] = group.start
	}
	kept := make([]whereUsedUser, 0, ceiling)
	for len(kept) < ceiling {
		progressed := false
		for i := range groups {
			if next[i] >= groups[i].end {
				continue
			}
			kept = append(kept, users[next[i]])
			next[i]++
			progressed = true
			if len(kept) == ceiling {
				break
			}
		}
		if !progressed {
			break
		}
	}
	return kept, true
}

type ownerUseGroup struct {
	start int
	end   int
}

// ownerUseGroups marks where each use family's entries start and end in one reverse
// read. A family is one registered use, so it is one published role.
func ownerUseGroups(owners []supportObjectOwnerUse) []ownerUseGroup {
	groups := []ownerUseGroup{{}}
	for i := 1; i < len(owners); i++ {
		if owners[i].useIndex == owners[i-1].useIndex {
			continue
		}
		groups[len(groups)-1].end = i
		groups = append(groups, ownerUseGroup{start: i})
	}
	groups[len(groups)-1].end = len(owners)
	return groups
}

// supportObjectOwnerUses is the one reverse read behind describe's used_by_objects
// and the direct used-by entries `object where-used` publishes. Both the relation
// and the column shape are filtered against the published owner version before an
// entry is named, so a version that stopped storing the reference names nobody and
// every version that still stores it names one, whether or not an older version of
// the same object was reached first. Owners come back in the order the families are
// declared, deduplicated per role.
func (s Store) supportObjectOwnerUses(ctx context.Context, oi int64, uses []SupportObjectUse) ([]supportObjectOwnerUse, error) {
	var owners []supportObjectOwnerUse
	seen := map[string]bool{}
	for index, use := range uses {
		var ownerOIs []int64
		var err error
		if use.RelationTable != "" {
			column := use.RelationColumn
			if column == "" {
				column = "REF_OI"
			}
			ownerOIs, err = s.whereUsedRelationOwners(ctx, use.RelationTable, column, oi, use.Kind, use.Table, use.TypeColumn, use.TypeValues)
		} else {
			ownerOIs, err = s.whereUsedColumnOwners(ctx, use.Table, use.Column, oi, use.Kind)
		}
		if err != nil {
			return nil, err
		}
		for _, ownerOI := range ownerOIs {
			if use.ExcludeSelf && ownerOI == oi {
				continue
			}
			key := use.Role + ":" + strconv.FormatInt(ownerOI, 10)
			if seen[key] {
				continue
			}
			seen[key] = true
			owners = append(owners, supportObjectOwnerUse{use: use, useIndex: index, ownerOI: ownerOI})
		}
	}
	return owners, nil
}

// resolveSupportObjectOwners names the owners one reverse read found. One indexed
// read of MSGPAGETYPE classes every MESSAGE owner, and one batched header read
// names every owner of a table, so naming a thousand paragraph used-by entries
// stays a few queries instead of one per entry. A MESSAGE owner is named by the
// class its own
// row states, through the classifier the published design state uses, so the same
// row the component-owner walk calls a paragraph is not published as a page here,
// and its dxf_element follows the class. A MESSAGE row that states no class is
// published as a message, and the unknown naming that gap is what the where-used
// walk reports; describe has no field for it and publishes the same message class.
func (s Store) resolveSupportObjectOwners(ctx context.Context, owners []supportObjectOwnerUse) ([]whereUsedSupportOwner, []WhereUsedUnknown, error) {
	var messageOIs []int64
	tables := make([]string, 0, len(owners))
	oisByTable := map[string][]int64{}
	kindByTable := map[string]string{}
	for _, one := range owners {
		if one.use.Table == "MESSAGE" {
			messageOIs = append(messageOIs, one.ownerOI)
		}
		if _, held := kindByTable[one.use.Table]; !held {
			tables = append(tables, one.use.Table)
			kindByTable[one.use.Table] = one.use.Kind
		}
		oisByTable[one.use.Table] = append(oisByTable[one.use.Table], one.ownerOI)
	}
	// The header cache is keyed by table and object number, so one batched read per
	// owner table resolves every entry of that table this walk reached.
	for _, table := range tables {
		if err := s.prefetchObjectRefs(ctx, kindByTable[table], table, oisByTable[table]); err != nil {
			return nil, nil, err
		}
	}
	pageTypes, err := s.MessagePageTypes(ctx, messageOIs)
	if err != nil {
		return nil, nil, err
	}
	result := make([]whereUsedSupportOwner, 0, len(owners))
	var unknowns []WhereUsedUnknown
	for _, one := range owners {
		owner, unknown, err := s.whereUsedResolveSupportOwner(ctx, one.use, one.ownerOI, pageTypes)
		if err != nil {
			return result, unknowns, err
		}
		if unknown != nil {
			unknowns = append(unknowns, *unknown)
		}
		result = append(result, owner)
	}
	return result, unknowns, nil
}

// whereUsedSupportObjects is one object's direct used-by entries for the impact
// walk: every owner the reverse read reaches is named, because the walk has to
// follow each one and cannot stop at a published list bound.
func (s Store) whereUsedSupportObjects(ctx context.Context, oi int64, uses []SupportObjectUse, shared *whereUsedLevelRead) ([]whereUsedSupportOwner, []WhereUsedUnknown, error) {
	if shared != nil && shared.support != nil {
		return shared.support[oi], shared.unknowns[oi], nil
	}
	owners, err := s.supportObjectOwnerUses(ctx, oi, uses)
	if err != nil {
		return nil, nil, err
	}
	return s.resolveSupportObjectOwners(ctx, owners)
}

// whereUsedComponentOwnerKey names one component owner. MESSAGE, LIBRARYCOMPONENT
// and PAGETEMPLATE issue object numbers independently, so an owner number alone
// is not an identity: a library component OI can also name a MESSAGE row. Keying
// the published owners by number alone lets whichever table the map walk reaches
// last decide the answer, so one run reports a use and the next run drops it.
func whereUsedComponentOwnerKey(table string, oi int64) string {
	return table + ":" + strconv.FormatInt(oi, 10)
}

// selectedComponentUses drops component uses whose owner version is not the
// published one, and names the owner version it keeps. Column reads carry each
// component row's own owner version; relation reads carry the newest component
// version, which is the published owner version only when the selected version
// still has components. The published header is the owner name of the version that
// survives, so a caller that publishes the owner does not resolve the same row
// twice.
//
// The variable component read calls this too: a run held by an owner version the
// selected mode does not publish names no user, whether the answer is a describe
// list or a where-used impact walk.
func (s Store) selectedComponentUses(ctx context.Context, uses []ComponentUse) ([]ComponentUse, error) {
	ownerDomain, _ := designmodel.RelationOwnerDomainForTable("COMPONENT")
	ownerTables := ownerDomain.Tables()
	byTable := map[string][]int64{}
	for _, use := range uses {
		if table := ownerTables[strings.TrimSpace(use.OwnerTN)]; table != "" {
			byTable[table] = append(byTable[table], use.OwnerOI)
		}
	}
	published := map[string]ObjectRef{}
	for table, ois := range byTable {
		kind := "message"
		switch table {
		case "LIBRARYCOMPONENT":
			kind = "library_component"
		case "PAGETEMPLATE":
			kind = "page_template"
		}
		refs, err := s.whereUsedOwnerRefs(ctx, kind, table, ois)
		if err != nil {
			return nil, err
		}
		for oi, ref := range refs {
			published[whereUsedComponentOwnerKey(table, oi)] = ref
		}
	}
	var selected []ComponentUse
	for _, use := range uses {
		table := ownerTables[strings.TrimSpace(use.OwnerTN)]
		if table == "" {
			selected = append(selected, use)
			continue
		}
		if ref, held := published[whereUsedComponentOwnerKey(table, use.OwnerOI)]; held && ref.Version == use.OwnerVersion {
			use.OwnerName = ref.Name
			selected = append(selected, use)
		}
	}
	return selected, nil
}

// whereUsedWalks reports whether the walk can name the users of a kind, which is
// what decides whether a used-by entry of that kind is a route or the end of one.
// The answer comes from the two declarations the users read goes through and
// from no list of its own: the kinds with a read of this command's own, and every
// kind whose describe command declares a used-by family. A kind neither declares
// has no reverse read, which is the same cause `object where-used` and
// `object list --unused` refuse it on.
//
// So a used-by entry climbs whenever a stored family names its own users, and the
// walk stops only where the repository states no use of it. A campaign names the
// applications of APPL_X_CAMPAIGN and the campaigns that record it as their
// previous campaign, a bin content names the output devices of OUTDEV_X_BINCONT,
// and a barcode names the pages, library components, templates and inserters that
// place one, so a campaign message, a paper type a bin content holds and a font a
// barcode prints reach the applications behind those users the way a page does.
// Every one of those families is one `object describe` publishes as that kind's
// used-by entries, so the walk climbs no edge describe does not name.
//
// An application is the one class the walk reports as a used-by entry and never
// climbs past, because an application is what the answer is about: `app state` is
// written per application, so a route that has reached one has stated the impact.
// The family that declares an application's users is APPL_X_APPL, whose rows name
// the application that holds an application rather than anything that renders the
// queried object. Climbing that edge would name applications whose `app state`
// does not hold the queried object, while the families that climb arrive through
// answers that do. `object where-used --kind application` still answers, because
// the queried object's own users are read whether or not that kind is climbed.
//
// A page template walks: MESSAGE.PGTEMPLATE_OI names the pages and paragraphs that
// place it, so a library component, a variable or a style sheet a template carries
// reaches the template's pages and their documents and applications instead of
// stopping at the template. A design layer walks too: DESIGN_LAYER.RULE_OI names
// the rule it runs and the components that place the layer name its owners, so a
// rule placed on a design layer reaches the pages that place the layer.
//
// Two classes stay terminal because nothing declares a use of them. A font face's
// one family, FONTFACE_X_FONT, is a row of another font: the fonts it names are not
// consumers of the queried font, and an application that holds one of them holds a
// different font that merely shares the face. A message template reached as a user
// is named `template` by the five families that store one, while the class that
// declares its own uses is declared as `message_template`; an object that only a
// template stores still stops there, and the walk says so by publishing the template
// as a used-by entry and no impact past it.
func (s Store) whereUsedWalks(kind string) bool {
	// An application is the destination of a route, not a step in one; see above.
	if kind == "application" {
		return false
	}
	if s.whereUsedOwnUserRead(kind) != nil {
		return true
	}
	_, held := supportUsageForKind(kind)
	return held
}

// whereUsedFamily maps a user's class to the role family the queried object is
// used by. Classes with no dedicated family keep their own word, so the role
// never claims a family the repository does not state.
func whereUsedFamily(kind string) string {
	switch kind {
	case "function":
		return WhereUsedFunction
	case "rule":
		return WhereUsedRule
	case "variable":
		return WhereUsedFormula
	case "data_file":
		return WhereUsedDataFileMap
	case "output_queue":
		return WhereUsedQueue
	case "metadata":
		return WhereUsedMetadata
	case "library_component":
		return WhereUsedTextRun
	case "page_template":
		return WhereUsedPlacement
	case "design_layer":
		return WhereUsedComponent
	case "stylesheet":
		return WhereUsedStyleSheet
	case "section", "document", "page", "paragraph", "application":
		return WhereUsedPlacement
	}
	return kind
}

func whereUsedUse(kind string, ref ObjectRef, role string, path []WhereUsedStep) WhereUsedUse {
	return WhereUsedUse{
		Kind: kind, DXFElement: firstNonEmpty(ref.DXFElement, objectRefDXFElement(kind)),
		Name: ref.Name, OI: ref.OI, Version: ref.Version, DisplayVersion: ref.DisplayVersion,
		Status: ref.Status, StatusLabel: ref.StatusLabel, Role: role, Path: path,
	}
}

func whereUsedStep(kind string, ref ObjectRef) WhereUsedStep {
	return WhereUsedStep{
		Kind: kind, DXFElement: firstNonEmpty(ref.DXFElement, objectRefDXFElement(kind)),
		Name: ref.Name, OI: ref.OI, Version: ref.Version, DisplayVersion: ref.DisplayVersion,
	}
}

// sameWhereUsedUser reports whether two reads name one object version. A
// relation can name its owner, and a function can call itself, so a node must
// not be queued as its own child.
func sameWhereUsedUser(kindA string, a ObjectRef, kindB string, b ObjectRef) bool {
	return kindA == kindB && a.OI == b.OI && a.Version == b.Version
}

func whereUsedEntryKey(entry WhereUsedUse) string {
	var path strings.Builder
	for _, step := range entry.Path {
		path.WriteString(step.Kind)
		path.WriteString(":")
		path.WriteString(strconv.FormatInt(step.OI, 10))
		path.WriteString(":")
		path.WriteString(strconv.FormatInt(step.Version, 10))
		path.WriteString("/")
	}
	return entry.Kind + ":" + strconv.FormatInt(entry.OI, 10) + ":" + strconv.FormatInt(entry.Version, 10) + ":" + entry.Role + ":" + path.String()
}

func appendWhereUsedUnknown(items []WhereUsedUnknown, item WhereUsedUnknown) []WhereUsedUnknown {
	key := item.Kind + ":" + strconv.FormatInt(item.OI, 10) + ":" + item.Role
	for _, held := range items {
		if held.Kind+":"+strconv.FormatInt(held.OI, 10)+":"+held.Role == key {
			return items
		}
	}
	return append(items, item)
}

// sortWhereUsed publishes a stable order: by class, then name compared as
// bytes, then identity, then role, then route. Two runs over one repository
// print the same bytes. The impact counts come from what the walk reached, not
// from the two lists, which a bound can cut short.
func sortWhereUsed(result *WhereUsed, reached *whereUsedReached) {
	sortWhereUsedUses(result.Direct)
	sortWhereUsedUses(result.Impact)
	sort.Slice(result.Unknown, func(i, j int) bool {
		a, b := result.Unknown[i], result.Unknown[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.OI != b.OI {
			return a.OI < b.OI
		}
		return a.Role < b.Role
	})
	result.Summary.Direct = reached.direct
	// A document or application can also be a direct user - a page names its
	// document, a data file names its applications - so the tally covers both
	// lists rather than only the transitive tail, which is why the walk feeds it
	// as it goes instead of reading the finished lists.
	result.Summary.Sections = len(reached.sections)
	result.Summary.Documents = len(reached.documents)
	result.Summary.Applications = len(reached.applications)
}

func sortWhereUsedUses(items []WhereUsedUse) {
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.OI != b.OI {
			return a.OI < b.OI
		}
		if a.Version != b.Version {
			return a.Version < b.Version
		}
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		return whereUsedEntryKey(a) < whereUsedEntryKey(b)
	})
}
