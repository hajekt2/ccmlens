package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Scoping one application's design state down to the documents a reader named.
//
// The whole-application state is the right export for a diff and the wrong one
// for a reader with a context budget: a whole application state is mostly the
// variable list its data files map rather than the wording any document draws.
// One document's slice is far smaller, which is what makes a design readable by
// an agent at all.
//
// # What "the scope" means
//
// A scoped state carries the named documents' node subtrees, the wording those
// subtrees own, and the objects those nodes and their wording reference. The
// reference set is the one `document describe --references` already publishes -
// variables, rules, functions, data files and the data files behind the fields
// those variables map - because a second definition of "what this document uses"
// would be a second answer to a question the CLI already answers. One edge is
// added that a reference list cannot state: a variable's validation function is
// named by the variable's own stored settings, so a function the wording never
// mentions but the variable calls is in scope too.
//
// # What it deliberately leaves out
//
// The application's own inventories are not the scope. A document is not
// affected by the variables of other documents' data files, and carrying them
// would reproduce the size problem the scope exists to remove. The same reason
// keeps a data file's mapped variables out: a data file is in scope because a
// scoped variable is one of its fields, and its body is carried whole, but its
// other fields' variables are not objects of this document.
//
// # A reference is carried even when the application's closure is not
//
// The application's inventory is its own declared inputs, and a document can
// reference an object that inventory does not carry: a variable mapped by many
// data files is a field of all of them, and only the application's own file is in
// its inventory. Filtering the inventory alone would therefore drop exactly the
// objects the reference list promised, so the objects the references name are
// added to the scope from the reference list itself - name, oi, and version - and
// their rows are read afterwards. A data file added that way is carried with its
// identity, format, and paths and declares its mapping body unavailable, because
// that layout belongs to no document's inventory and is hundreds of rows per file.
//
// A reference the repository does not resolve to an identity at all is refused
// rather than dropped: a scope that silently leaves out an object its reference
// list names is the failure this scope exists to prevent.
//
// Nothing is widened on the way: every node and object a scoped state carries is
// one the unscoped state carries too, or one the reference list names, so a
// scope is a restriction of a proven document plus a proven reference list
// rather than a second production path through the repository.

// DocumentReferenceSource is the one read a document scope needs from a
// repository: the reference list `document describe --references` publishes for
// a document. It is an interface so the scope can be built from a stated
// reference list rather than a database, and so the scope does not depend on any
// other part of the store.
type DocumentReferenceSource interface {
	DocumentDescriptionWithReferences(ctx context.Context, name, mode string) (DocumentDescription, error)
}

// DesignStateScope is one application snapshot restricted to named documents,
// with the documents the restriction resolved to.
type DesignStateScope struct {
	// Snapshot is the application snapshot restricted to the named documents:
	// their node subtrees, the wording those subtrees own, and the inventory
	// entries the scope keeps or adds.
	Snapshot  ApplicationSnapshot
	Documents []designstate.Ref
	// ReferencedObjects are the inventory entries this scope added because a
	// scoped document's reference list named them and the application's own
	// closure did not carry them. Their settings, edit times, code bodies, and
	// data-file rows are read after the scope is built, which is what makes the
	// scoped object list equal the reference list.
	ReferencedObjects []ScopedReferenceObject
}

// ScopedReferenceObject is one object a scoped document references that the
// application's own closure does not carry.
type ScopedReferenceObject struct {
	Kind    string
	Name    string
	OI      int64
	Version int64
	// BodyUnavailable marks a data file carried by identity only. Its
	// EX_DATAFILE row and paths are stated and its mapping body is declared
	// unavailable, because a layout the document merely maps is not part of the
	// document's own data-file inventory and runs to thousands of rows.
	BodyUnavailable bool
}

// UnresolvedReferenceError refuses a scope whose reference list names an object
// this repository state does not resolve to an identity.
//
// The export exists to state what the named documents use, so an object the
// reference list names and the document cannot carry is a hole in the answer
// rather than a detail. Dropping it would leave a scoped document that reads as
// complete and is not, which is the failure the whole availability mechanism
// exists to prevent.
type UnresolvedReferenceError struct {
	// Documents are the scoped documents the reference lists came from.
	Documents []string
	// References are the entries, composed for a reader.
	References []string
}

func (e UnresolvedReferenceError) Error() string {
	return fmt.Sprintf("the reference lists of %s name %s, which this repository state does not resolve to an object; "+
		"the scoped document would either drop them or invent them, and both are wrong, so the export is refused",
		strings.Join(e.Documents, ", "), strings.Join(e.References, "; "))
}

// ScopeSnapshotToDocuments restricts a snapshot to the documents a caller
// named.
//
// A name is matched exactly, then case-insensitively, then as a document OI,
// the same three readings the rest of the CLI gives an object name. A name that
// matches nothing is refused with the application's document names, because
// guessing the nearest one would export a document the caller never asked for.
func ScopeSnapshotToDocuments(ctx context.Context, source DocumentReferenceSource,
	snapshot ApplicationSnapshot, reads DesignStateReads, documents []string) (DesignStateScope, error) {

	if len(documents) == 0 {
		return DesignStateScope{}, fmt.Errorf("a document scope needs at least one document")
	}
	resolved, err := resolveScopeDocuments(snapshot, documents)
	if err != nil {
		return DesignStateScope{}, err
	}

	scope := &designStateDocumentScope{
		documents:  resolved,
		objects:    map[string]bool{},
		referenced: map[string]ScopedReferenceObject{},
	}
	scope.collectNodeFacts(snapshot)
	if err := scope.collectReferences(ctx, source, snapshot); err != nil {
		return DesignStateScope{}, err
	}
	scope.collectVariableFunctions(snapshot, reads)
	scope.collectWording(snapshot)
	scope.addReferencedObjects(snapshot)
	if err := scope.refuseUnresolved(); err != nil {
		return DesignStateScope{}, err
	}

	scoped := snapshot
	scoped.Nodes = scope.nodes(snapshot)
	scoped.TextItems = scope.textItems(snapshot)
	scoped.ComposedText = scope.composedText(snapshot)
	scoped.Inventories = scope.inventories(snapshot)
	return DesignStateScope{Snapshot: scoped, Documents: scope.declarations(),
		ReferencedObjects: scope.added}, nil
}

// designStateDocumentScope accumulates the identities a document scope keeps
// while it reads the snapshot.
type designStateDocumentScope struct {
	documents []ApplicationSnapshotNode
	// objects keys the objects this scope keeps by the snapshot's own word for
	// the family and the OI, which is the pair an inventory item carries. The
	// contract's class word is derived later, from the same item, so the scope
	// never has to re-derive it and cannot disagree with the inventory about
	// what a row is.
	objects map[string]bool
	// referenced holds every object a scoped document's reference list names, by
	// the same kind-and-oi key, so the objects the application's inventory does
	// not carry can be added with the identity the list states.
	referenced map[string]ScopedReferenceObject
	// added is what the scope appended to the inventories, in a stable order.
	added []ScopedReferenceObject
	// unresolved is every reference entry with no identity to carry.
	unresolved []string
}

// designStateScopeObjectKey names one object by the snapshot's family word and
// OI. Two families can share a number, so the family is part of the key.
func designStateScopeObjectKey(kind string, oi int64) string {
	return kind + "\x00" + strconv.FormatInt(oi, 10)
}

// resolveScopeDocuments turns the names a caller wrote into the document nodes
// they name.
func resolveScopeDocuments(snapshot ApplicationSnapshot, documents []string) ([]ApplicationSnapshotNode, error) {
	var available []ApplicationSnapshotNode
	for _, node := range snapshot.Nodes {
		if node.Kind == "document" && (node.Name != "" || node.OI != 0) {
			available = append(available, node)
		}
	}
	byName := map[string][]ApplicationSnapshotNode{}
	byLowerName := map[string][]ApplicationSnapshotNode{}
	byOI := map[int64]ApplicationSnapshotNode{}
	for _, node := range available {
		if node.Name != "" {
			byName[node.Name] = append(byName[node.Name], node)
			lower := strings.ToLower(node.Name)
			byLowerName[lower] = append(byLowerName[lower], node)
		}
		if node.OI != 0 {
			byOI[node.OI] = node
		}
	}

	var resolved []ApplicationSnapshotNode
	seen := map[int64]bool{}
	seenName := map[string]bool{}
	for _, requested := range documents {
		name := strings.TrimSpace(requested)
		if name == "" {
			continue
		}
		matches := byName[name]
		if len(matches) == 0 {
			matches = byLowerName[strings.ToLower(name)]
		}
		if len(matches) == 0 {
			if oi, err := strconv.ParseInt(name, 10, 64); err == nil && oi > 0 {
				if node, ok := byOI[oi]; ok {
					matches = []ApplicationSnapshotNode{node}
				}
			}
		}
		switch len(matches) {
		case 0:
			return nil, notFoundf("document %q is not in application %q; it holds %s",
				name, snapshot.Application.Name, scopeDocumentCandidateList(available))
		case 1:
		default:
			return nil, notFoundf("document %q names %d documents of this application, so it is ambiguous; %s",
				name, len(matches), scopeDocumentCandidateList(matches))
		}
		node := matches[0]
		if node.OI != 0 {
			if seen[node.OI] {
				continue
			}
			seen[node.OI] = true
		} else {
			if seenName[node.Name] {
				continue
			}
			seenName[node.Name] = true
		}
		resolved = append(resolved, node)
	}
	if len(resolved) == 0 {
		return nil, fmt.Errorf("a document scope needs at least one document")
	}
	return resolved, nil
}

// scopeDocumentCandidateList names every document the application holds, so a
// refusal tells a reader what it could have asked for.
func scopeDocumentCandidateList(documents []ApplicationSnapshotNode) string {
	labels := make([]string, 0, len(documents))
	for _, node := range documents {
		if node.Name == "" {
			labels = append(labels, fmt.Sprintf("oi %d", node.OI))
			continue
		}
		if node.OI == 0 {
			labels = append(labels, node.Name)
			continue
		}
		labels = append(labels, fmt.Sprintf("%s (oi %d)", node.Name, node.OI))
	}
	sort.Strings(labels)
	if len(labels) == 0 {
		return "no documents"
	}
	return strings.Join(labels, ", ")
}

// inScopePath reports whether a node's path reaches one of the scoped
// documents. The path includes the node itself, so a document node is in its own
// subtree and its ancestors are not.
func (s *designStateDocumentScope) inScopePath(path []SnapshotPathElement) bool {
	for _, element := range path {
		if element.Kind != "document" {
			continue
		}
		for _, document := range s.documents {
			if document.OI != 0 && element.OI == document.OI {
				return true
			}
			if document.OI == 0 && document.Name != "" && element.Name == document.Name {
				return true
			}
		}
	}
	return false
}

// collectNodeFacts records the objects the subtree's own nodes prove: the node
// identities themselves, and the two reference columns a node carries.
func (s *designStateDocumentScope) collectNodeFacts(snapshot ApplicationSnapshot) {
	for _, node := range snapshot.Nodes {
		if !s.inScopePath(node.Path) {
			continue
		}
		if node.OI != 0 {
			s.objects[designStateScopeObjectKey(node.Kind, node.OI)] = true
			if node.Kind == "component" {
				// A component node names the library component it uses; the
				// inventory family for that object is library_component, and the
				// projection pairs the node with that inventory entry.
				s.objects[designStateScopeObjectKey("library_component", node.OI)] = true
			}
		}
		for _, property := range node.Properties {
			switch property.Name {
			case "rule_oi":
				s.addReference("rule", property.Value)
			case "library_component_oi":
				s.addReference("library_component", property.Value)
			}
		}
	}
}

// collectReferences adds the objects `document describe --references` names for
// each scoped document.
//
// The walk is the published one rather than a second reading of the same edges,
// so a scoped state carries exactly what the reference list promises. The entry
// is kept with its name and version as well as its oi: an object the
// application's own closure does not carry is added from this list, and that is
// what makes a variable that several data files map reach the scoped document as
// a field of all of them rather than of the one file the application declares.
func (s *designStateDocumentScope) collectReferences(ctx context.Context, source DocumentReferenceSource,
	snapshot ApplicationSnapshot) error {

	for _, document := range s.documents {
		name := document.Name
		if name == "" {
			name = strconv.FormatInt(document.OI, 10)
		}
		description, err := source.DocumentDescriptionWithReferences(ctx, name, snapshot.Mode)
		if err != nil {
			return fmt.Errorf("read the references of document %q for the scope: %w", name, err)
		}
		for _, reference := range description.References {
			switch reference.Kind {
			case documentReferenceVariable, documentReferenceRule, documentReferenceFunction:
				s.recordReference(ScopedReferenceObject{
					Kind: reference.Kind, Name: reference.Name, OI: reference.OI, Version: reference.Version,
				})
			case documentReferenceDataFile:
				s.recordReference(ScopedReferenceObject{
					Kind: "data_file", Name: dataFileName(reference), OI: reference.OI,
					Version: reference.Version, BodyUnavailable: true,
				})
			case documentReferenceDataField:
				// A field entry names the variable the layout row maps and the
				// data file that owns the row.
				s.recordReference(ScopedReferenceObject{
					Kind: "variable", Name: reference.Name, OI: reference.OI,
				})
				s.recordReference(ScopedReferenceObject{
					Kind: "data_file", Name: dataFileName(reference), OI: reference.DataFileOI,
					Version: reference.DataFileVersion, BodyUnavailable: true,
				})
			default:
				if reference.OI == 0 && reference.Name == "" {
					s.unresolved = append(s.unresolved, reference.Kind+" "+reference.Role)
				}
			}
		}
	}
	return nil
}

// dataFileName names the data file a reference entry reached, falling back to
// the field the entry maps when the entry carries no file name of its own.
func dataFileName(reference DocumentReference) string {
	if reference.Name != "" && reference.Kind == documentReferenceDataFile {
		return reference.Name
	}
	if reference.DataFile != "" {
		return reference.DataFile
	}
	return reference.Name
}

// recordReference keeps one referenced object for the scope, naming it from the
// best entry that reached it: the same object is often named by a field entry
// with no version and a data-file entry with one.
func (s *designStateDocumentScope) recordReference(reference ScopedReferenceObject) {
	if reference.OI == 0 {
		identity := reference.Name
		if identity == "" {
			identity = "an entry with no oi and no name"
		}
		s.unresolved = append(s.unresolved, reference.Kind+" "+identity+" (no oi)")
		return
	}
	s.objects[designStateScopeObjectKey(reference.Kind, reference.OI)] = true
	key := designStateScopeObjectKey(reference.Kind, reference.OI)
	existing, seen := s.referenced[key]
	if seen {
		if existing.Name == "" && reference.Name != "" {
			existing.Name = reference.Name
		}
		if existing.Version == 0 && reference.Version != 0 {
			existing.Version = reference.Version
		}
		existing.BodyUnavailable = existing.BodyUnavailable || reference.BodyUnavailable
		s.referenced[key] = existing
		return
	}
	s.referenced[key] = reference
}

// addReferencedObjects appends the referenced objects the application's own
// closure does not carry, so the scoped inventories state every object its
// reference list names.
func (s *designStateDocumentScope) addReferencedObjects(snapshot ApplicationSnapshot) {
	// The inventory is keyed to the entry, not to its presence: an application's
	// closure lists a variable by OI even when the row behind it never resolved,
	// and such an entry names nothing, so it carries nothing. Treating "listed"
	// as "carried" would turn a reference with no row at all into a silent
	// omission, so the no-name refusal runs before the skip below.
	inventory := map[string]SnapshotInventoryItem{}
	for _, group := range [][]SnapshotInventoryItem{
		snapshot.Inventories.Variables, snapshot.Inventories.Rules,
		snapshot.Inventories.Functions, snapshot.Inventories.Resources,
	} {
		for _, item := range group {
			if item.OI != 0 {
				inventory[designStateScopeObjectKey(item.Kind, item.OI)] = item
			}
		}
	}
	keys := make([]string, 0, len(s.referenced))
	for key := range s.referenced {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		reference := s.referenced[key]
		entry, listed := inventory[key]
		if listed && scopeEntryStatesAClass(entry) {
			// The application's own entry states the object - a name, or a class
			// the contract allows to be nameless - and inventoryEntries carries
			// it with the version its closure resolved.
			continue
		}
		// Nothing has named this object, so there is no row to state it from. The
		// exemptions stop here: a class the contract lets a *producer* publish
		// without a name still needs the row behind it, and a rule the application
		// never listed is not a rule this document can state.
		if reference.Name == "" {
			s.unresolved = append(s.unresolved, reference.Kind+" oi "+
				strconv.FormatInt(reference.OI, 10)+
				" (no repository row names it: the reference list resolves no name, and the application inventory holds no named entry for it)")
			continue
		}
		if listed {
			// The application lists the OI without a name and the reference list
			// names it. The listed entry is the one carried, so one object does
			// not become two; naming it from the reference is a separate change,
			// because it would publish an object the application's closure never
			// resolved.
			continue
		}
		s.added = append(s.added, reference)
	}
}

// scopeEntryStatesAClass reports whether an entry states an object well enough to
// publish: it names the object, or its class is one the contract lets a
// producer publish without a name - a rule, whose label a package composes from
// its owner and which the object itself declares.
func scopeEntryStatesAClass(entry SnapshotInventoryItem) bool {
	if entry.Name != "" {
		return true
	}
	return designStateNamelessObjectType(designstate.ObjectTypeFromLabel(entry.Kind))
}

// refuseUnresolved reports every reference the scope could not state.
func (s *designStateDocumentScope) refuseUnresolved() error {
	if len(s.unresolved) == 0 {
		return nil
	}
	documents := make([]string, 0, len(s.documents))
	for _, document := range s.documents {
		name := document.Name
		if name == "" {
			name = "oi " + strconv.FormatInt(document.OI, 10)
		}
		documents = append(documents, name)
	}
	sort.Strings(documents)
	return UnresolvedReferenceError{Documents: documents, References: uniqueStrings(s.unresolved)}
}

// collectVariableFunctions adds the function a scoped variable's stored
// validation settings call.
//
// A reference list names the functions wording calls, and this is the other way
// a function is reached: the variable's own row names it. Dropping the edge
// would leave a scoped state with a variable whose validation points at nothing.
func (s *designStateDocumentScope) collectVariableFunctions(snapshot ApplicationSnapshot,
	reads DesignStateReads) {

	for _, item := range snapshot.Inventories.Variables {
		if item.OI == 0 || !s.objects[designStateScopeObjectKey("variable", item.OI)] {
			continue
		}
		settings, read := reads.VariableSettings[VariableVersion{OI: item.OI, Version: item.Version}]
		if !read {
			continue
		}
		s.addReference("function", settings.Validation.FunctionOI)
	}
}

// collectWording keeps the decoded wording the scoped subtree owns and records
// the objects its runs reference: the variable a run draws, the font it is drawn
// in, and any named colour it uses.
//
// Ownership is the location the decoder recorded. A library component's wording
// is owned by the component rather than by the document that draws it, so it
// belongs to the scope when that component is placed in the scoped subtree -
// which is the same question as whether the component is in scope at all.
func (s *designStateDocumentScope) collectWording(snapshot ApplicationSnapshot) {
	byOrder := textItemsByOrder(snapshot.TextItems)
	for _, item := range snapshot.TextItems {
		if !s.ownsLocation(item.Location) {
			continue
		}
		s.addRuns(item.Fragment.Runs)
	}
	for _, entry := range snapshot.ComposedText {
		if !s.ownsLocation(entry.Owner) {
			continue
		}
		for _, number := range entry.Order {
			if item, known := byOrder[number]; known {
				s.addRuns(item.Fragment.Runs)
			}
		}
	}
}

// ownsLocation reports whether a decoded payload's owner is inside the scope.
func (s *designStateDocumentScope) ownsLocation(location ContentTextLocation) bool {
	if count := len(location.Libraries); count > 0 {
		return s.objects[designStateScopeObjectKey("library_component", location.Libraries[count-1].OI)]
	}
	if location.Document == nil {
		return false
	}
	for _, document := range s.documents {
		if document.OI != 0 {
			if location.Document.OI == document.OI {
				return true
			}
			continue
		}
		if document.Name != "" && location.Document.Name == document.Name {
			return true
		}
	}
	return false
}

func (s *designStateDocumentScope) addRuns(runs []DecodedContentTextRun) {
	for _, run := range runs {
		if run.VariableOI != 0 {
			s.objects[designStateScopeObjectKey("variable", run.VariableOI)] = true
		}
		fontOI := run.FontOI
		if fontOI == 0 && run.Font != nil {
			fontOI = run.Font.OI
		}
		if fontOI != 0 {
			s.objects[designStateScopeObjectKey("font", fontOI)] = true
		}
		if run.Color != nil && run.Color.NamedColorOI != 0 {
			s.objects[designStateScopeObjectKey("named_color", run.Color.NamedColorOI)] = true
		}
	}
}

// addReference records the object a stored reference column names. The column
// is text in the repository, so an unparsable value names no object rather than
// an object zero.
func (s *designStateDocumentScope) addReference(kind, value string) {
	oi, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || oi == 0 {
		return
	}
	s.objects[designStateScopeObjectKey(kind, oi)] = true
}

func (s *designStateDocumentScope) nodes(snapshot ApplicationSnapshot) []ApplicationSnapshotNode {
	kept := make([]ApplicationSnapshotNode, 0, len(snapshot.Nodes))
	for _, node := range snapshot.Nodes {
		if s.inScopePath(node.Path) {
			kept = append(kept, node)
		}
	}
	return kept
}

func (s *designStateDocumentScope) textItems(snapshot ApplicationSnapshot) []ContentTextItem {
	kept := make([]ContentTextItem, 0, len(snapshot.TextItems))
	for _, item := range snapshot.TextItems {
		if s.ownsLocation(item.Location) {
			kept = append(kept, item)
		}
	}
	return kept
}

// composedText keeps the composed streams whose own composing object is in scope.
//
// A stream names text_items entries, so a scoped document keeps a stream only as
// the projection can still resolve it: an entry the scope drops because its own
// location is outside the document leaves the projection with nothing to render,
// and that is declared rather than silently drawn short. A stream never adds an
// object the document does not otherwise keep.
func (s *designStateDocumentScope) composedText(snapshot ApplicationSnapshot) []ApplicationSnapshotComposedText {
	kept := make([]ApplicationSnapshotComposedText, 0, len(snapshot.ComposedText))
	for _, entry := range snapshot.ComposedText {
		if s.ownsLocation(entry.Owner) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// inventories keeps the inventory entries whose object is in scope, and drops
// the rest.
//
// An application inventory is a closure, not a scope: it holds every variable
// the application's data files map and every rule any of its documents uses. The
// scope keeps the entries its nodes and references prove and nothing else.
func (s *designStateDocumentScope) inventories(snapshot ApplicationSnapshot) ApplicationSnapshotInventories {
	inventories := ApplicationSnapshotInventories{
		Variables: s.inventoryEntries(snapshot.Inventories.Variables),
		Rules:     s.inventoryEntries(snapshot.Inventories.Rules),
		Functions: s.inventoryEntries(snapshot.Inventories.Functions),
		Resources: s.inventoryEntries(snapshot.Inventories.Resources),
	}
	for _, added := range s.added {
		item := SnapshotInventoryItem{Kind: added.Kind, Name: added.Name, OI: added.OI, Version: added.Version}
		switch added.Kind {
		case "variable":
			inventories.Variables = append(inventories.Variables, item)
		case "rule":
			inventories.Rules = append(inventories.Rules, item)
		case "function":
			inventories.Functions = append(inventories.Functions, item)
		default:
			inventories.Resources = append(inventories.Resources, item)
		}
	}
	return inventories
}

func (s *designStateDocumentScope) inventoryEntries(items []SnapshotInventoryItem) []SnapshotInventoryItem {
	kept := make([]SnapshotInventoryItem, 0, len(items))
	for _, item := range items {
		if item.OI == 0 {
			continue
		}
		if !s.objects[designStateScopeObjectKey(item.Kind, item.OI)] {
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

// declarations is the scope as the document states it, in the identity its nodes
// use.
func (s *designStateDocumentScope) declarations() []designstate.Ref {
	documents := make([]designstate.Ref, 0, len(s.documents))
	for _, document := range s.documents {
		documents = append(documents, designstate.Ref{
			ObjectType: designstate.ObjectTypeDocument,
			Name:       document.Name,
			OI:         document.OI,
		})
	}
	return documents
}
