package exstream

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// UnusedReference is one stored family that places or references an object. The
// role word is the one `object describe` publishes for that family, and a kind's
// families are the ones `object where-used` reads, so the two commands agree about
// what counts as a use. They do not agree about versions: where-used reports the
// owners the selected mode admits, while this filter counts a reference of any
// stored version, so an object used only by an older owner version is still not
// offered as unused. Nor does every walk publish the family word this list holds:
// a `data_file` owner is reported under the word for its class and a `stylesheet`
// owner under `style_sheet`, because that command labels the route rather than the
// column. Rule is the one kind whose closure is wider than its walk: it holds every
// registration the reference registry records against LIBRARYRULE, so a rule
// owned by a class where-used cannot walk is still not offered as unused.
type UnusedReference struct {
	Role   string `json:"role"`
	Table  string `json:"table"`
	Column string `json:"column"`
	// filter is the stored class term a polymorphic column needs before a row of
	// it names the object. It is not published, because the role word already
	// names the family and a reader that sees only the array cannot apply it.
	filter rowstore.Predicate
}

// unusedKindOrder publishes the kinds this filter answers, in publication order.
// A kind is absent because its reference closure is not established yet: a
// relation this build does not read would turn a used object into an unused one.
// Folder is the one kind whose closure is a membership rather than a use: the rows
// that name a folder are the objects it holds, so the closure answers whether the
// folder is empty, which is the question an administrator cleans up by, while
// `object where-used` still refuses the kind because no row uses a folder.
var unusedKindOrder = []string{"paragraph", "page", "section", "document", "library_component", "function", "rule", "variable", "folder"}

// unusedReferenceFamilies is the closed set per kind. Paragraphs are placed in
// sections, sections are placed in sections or documents, documents are placed
// in applications, and a library component is used through COMPONENT's own
// reference column. A function is used by components, by other functions, by
// variable formulas and validation columns, by rules, by library components, and
// by a page's init and validate columns - the same eight families
// whereUsedFunctionUsers walks. COMPONENT.MANYFUNC_OI is not one of them: it holds
// the OI of the COMPONENT_X_FUNC list, so its number says nothing about a function.
// A page is placed by documents and named by every family pageUsers walks, the
// one list `object describe --kind page` publishes, which pageUnusedReferences
// derives from that walk.
var unusedReferenceFamilies = map[string][]UnusedReference{
	"paragraph": {{Role: WhereUsedPlacement, Table: "SECTION_X_PARA", Column: "REF_OI"}},
	"page":      pageUnusedReferences(),
	"section": {
		{Role: WhereUsedPlacement, Table: "SECTION_X_SECTION", Column: "REF_OI"},
		{Role: WhereUsedPlacement, Table: "DOCUMENT_X_SECTION", Column: "REF_OI"},
	},
	"document": {{Role: WhereUsedPlacement, Table: "APPL_X_DOCUMENT", Column: "REF_OI"}},
	"folder":   folderUnusedReferences(),
	"library_component": {
		{Role: WhereUsedComponent, Table: "COMPONENT", Column: "LIBCOMP_OI"},
	},
	"rule": ruleUnusedReferences(),
	"function": {
		{Role: WhereUsedFunction, Table: "COMPONENT_X_FUNC", Column: "FUNCTION_OI"},
		{Role: WhereUsedFunction, Table: "E_VAR_X_FUNC", Column: "REF_OI"},
		{Role: WhereUsedFunction, Table: "E_VARIABLE", Column: "VALFUNC_OI"},
		{Role: WhereUsedFunction, Table: "LIBRARYRULE_X_FUNC", Column: "REF_OI"},
		{Role: WhereUsedFunction, Table: "EFUNC_X_FUNC", Column: "REF_OI"},
		{Role: WhereUsedFunction, Table: "LIBCOMP_X_FUNC", Column: "REF_OI"},
		{Role: WhereUsedFunction, Table: "MESSAGE", Column: "INIT_FUNCTION_OI"},
		{Role: WhereUsedFunction, Table: "MESSAGE", Column: "VALIDATE_FUNC_OI"},
	},
	"variable": variableUnusedReferences(),
}

// folderUnusedReferences derives the folder closure from the one fact a folder is
// built from: every table the catalog knows that stores a folder link. A row whose
// FOLDER_OI holds a folder's number sits in that folder, so it is one reason the
// folder is not empty, and FOLDER's own FOLDER_OI is the child-folder link, so a
// folder that holds a subfolder is not empty either. The link is one column the
// whole schema shares, so the closure reads the catalog instead of a list of kinds
// that could fall behind the schema, and each family's role names what the
// rows it reads are to the folder: the rows it contains, which is the same fact
// `object describe --kind folder` publishes as contained_rows.
func folderUnusedReferences() []UnusedReference {
	schema := catalog.Current()
	var families []UnusedReference
	for _, table := range schema.Tables() {
		if _, held := table.Column("FOLDER_OI"); !held {
			continue
		}
		families = append(families, UnusedReference{Role: "contained_row", Table: table.Name, Column: "FOLDER_OI"})
	}
	if len(families) == 0 {
		panic("the catalog carries no folder link")
	}
	return families
}

// pageUnusedReferences derives the unused-page closure from the families
// `object where-used` walks, so the two commands cannot answer a page
// differently: the anti-join is the table and column that walk reads, and the
// role is the word it publishes for the owner that family names. The document
// that places the page and the component whose entry message it is are spelled
// here rather than derived, because the walk reads them through their own
// readers - the placement read that carries the page position, and the component
// read that goes through the COMPONENT_X_MESS list - instead of through a
// reference column.
func pageUnusedReferences() []UnusedReference {
	families := []UnusedReference{
		{Role: WhereUsedPlacement, Table: "DOCUMENT_X_MESSAGE", Column: "REF_OI"},
		{Role: WhereUsedComponent, Table: "COMPONENT_X_MESS", Column: "MESSAGE_OI"},
	}
	// The class term comes from the family of the same walk, so the two commands
	// put it on the same column: an object-list item naming another class with a
	// page's number is not a row that names that page.
	return append(families, unusedFamiliesFromUses(pageReferenceFamilies)...)
}

// variableUnusedReferences derives a variable's closure from the registrations the
// reference registry records against E_VARIABLE, the same TableInboundReferences list a rule reads
// against LIBRARYRULE, so a variable named by one of those columns is not offered as
// unused. That list is wider than the owners `object where-used --kind variable`
// walks: the page template's variable list, a data file's layout and auxiliary
// columns, a metadata definition and applied value, an object-list item and a
// package profile all count, so a variable a repository records only there is still
// used. Each family carries the family word `formula`, because every one of them is
// a variable use and no owner class is established for it, matching the one `rule`
// word a rule's registrations carry. The two polymorphic columns are filtered by the
// class E_VARIABLE is registered at, so a row naming another class with a
// variable's number does not count as a use. COMPONENT.MANYVAR_OI is a list pointer,
// not a reference: it holds the OI of the COMPONENT_X_VAR list, so it stays out.
func variableUnusedReferences() []UnusedReference {
	identity, ok := designmodel.KindIdentityForKind(designmodel.KindVariable)
	if !ok || !identity.HasTableNumber {
		panic("E_VARIABLE has no registered table number")
	}
	registered, held := designmodel.TableInboundReferences(identity.Table)
	if !held {
		panic("E_VARIABLE has no registered inbound references")
	}
	families := make([]UnusedReference, 0, len(registered))
	for _, reference := range registered {
		families = append(families, UnusedReference{
			Role: WhereUsedFormula, Table: reference.Table, Column: reference.Column,
			filter: relationTypeFilter(reference.TypeColumn, []int64{int64(identity.TableNumber)}),
		})
	}
	return families
}

// ruleUnusedReferences derives a rule's closure from the registrations the
// reference registry records against LIBRARYRULE. `object where-used --kind rule` walks the owners whose
// rule column it reads; the registrations also count a campaign, a cascading style
// sheet, a library component's own rule column, a recipient profile, an XML layout,
// a resource pack, a package profile and an object-list item, so a rule one of them
// names is not offered as unused. The two polymorphic columns are filtered by the
// class LIBRARYRULE is registered at, so a row naming another class with a
// rule's number does not count as a use.
func ruleUnusedReferences() []UnusedReference {
	identity, ok := designmodel.KindIdentityForKind(designmodel.KindRule)
	if !ok || !identity.HasTableNumber {
		panic("LIBRARYRULE has no registered table number")
	}
	registered, held := designmodel.TableInboundReferences(identity.Table)
	if !held {
		panic("LIBRARYRULE has no registered inbound references")
	}
	families := make([]UnusedReference, 0, len(registered))
	for _, reference := range registered {
		families = append(families, UnusedReference{
			Role: WhereUsedRule, Table: reference.Table, Column: reference.Column,
			filter: relationTypeFilter(reference.TypeColumn, []int64{int64(identity.TableNumber)}),
		})
	}
	return families
}

// UnusedKinds returns the object kinds object list --unused accepts. The kinds
// with a hand-written closure come first, and every kind it answers from a
// declaration follows in name order: the kinds that declare a used-by family, and
// the kinds a `object where-used` walk reads. Both come from the families
// themselves, so a kind `object where-used` answers for is a kind this filter
// answers for and no second list can disagree.
func UnusedKinds() []string {
	kinds := append([]string(nil), unusedKindOrder...)
	declared := append(SupportUsageKinds(), whereUsedKinds...)
	sort.Strings(declared)
	for _, kind := range declared {
		if slices.Contains(unusedKindOrder, kind) || !UnusedKindSupported(kind) {
			continue
		}
		kinds = append(kinds, kind)
	}
	return kinds
}

// UnusedKindSupported reports whether kind has an established reference closure.
func UnusedKindSupported(kind string) bool {
	_, held := unusedReferenceFamiliesFor(kind)
	return held
}

// UnusedReferenceFamilies returns the stored families the filter reads for kind.
func UnusedReferenceFamilies(kind string) ([]UnusedReference, bool) {
	families, held := unusedReferenceFamiliesFor(kind)
	return append([]UnusedReference(nil), families...), held
}

// unusedReferenceFamiliesFor resolves one kind's closure: the hand-written
// closure where a kind has one, then the families its where-used walk reads,
// and otherwise the families its describe command reports as uses. Both commands
// therefore read the same stored rows.
func unusedReferenceFamiliesFor(kind string) ([]UnusedReference, bool) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if families, held := unusedReferenceFamilies[kind]; held {
		return families, true
	}
	if families := unusedWalkedFamilies(kind); len(families) > 0 {
		return families, true
	}
	usage, held := supportUsageForKind(kind)
	if !held {
		return nil, false
	}
	return unusedDeclaredFamilies(usage), true
}

// unusedWalkedFamilies renders the families a where-used walk reads as the
// anti-join this filter reads, so a kind the walk answers for is a kind this filter
// answers for with the same stored rows. The catalog filter drops a column no
// catalog schema carries: PAGETEMPLATE stores no
// STYLESHEET_OI, and the walk reads that family only where the column exists.
func unusedWalkedFamilies(kind string) []UnusedReference {
	return keepCatalogFamilies(unusedFamiliesFromUses(whereUsedWalkedFamilies(kind)))
}

// unusedFolderlessRowIsASystemObject reports whether kind's listing must leave a
// selected row without a folder out of the answer. A variable below OI 500 is a
// system variable, and a folder-less variable is one, so it is not a cleanup
// candidate; no other kind carries that rule, so a folder-less row of any other
// kind sits in the root namespace and is one.
func unusedFolderlessRowIsASystemObject(kind string) bool {
	return strings.EqualFold(strings.TrimSpace(kind), designmodel.KindVariable)
}

// unusedDeclaredFamilies returns the anti-join families this filter reads for a
// kind that has no closure of its own: its declared use families, less the ones the
// catalog does not carry.
func unusedDeclaredFamilies(usage SupportUsage) []UnusedReference {
	return keepCatalogFamilies(declaredUseFamilies(usage))
}

// keepCatalogFamilies drops the families an anti-join cannot name: a table or a
// column the query builder does not know would make the whole listing fail rather
// than answer from the families that exist. The declaration itself is checked
// against the embedded catalog where it is written, so a wrong column name is
// refused rather than a family that quietly disappears.
func keepCatalogFamilies(families []UnusedReference) []UnusedReference {
	schema := catalog.Current()
	kept := make([]UnusedReference, 0, len(families))
	for _, family := range families {
		table, held := schema.Table(family.Table)
		if !held {
			continue
		}
		if _, present := table.Column(family.Column); !present {
			continue
		}
		kept = append(kept, family)
	}
	return kept
}

// unusedFamiliesFromUses renders stored families that hold owner columns and
// relation rows in the anti-join shape this filter reads, keeping the word each
// declaration publishes for the family and the class term a polymorphic column
// carries, so a row that names another class with this number does not count as a
// use.
func unusedFamiliesFromUses(uses []SupportObjectUse) []UnusedReference {
	families := make([]UnusedReference, 0, len(uses))
	for _, use := range uses {
		family := UnusedReference{Role: use.Role, Table: use.Table, Column: use.Column}
		if use.RelationTable != "" {
			family.Table, family.Column = use.RelationTable, firstNonEmpty(use.RelationColumn, "REF_OI")
		}
		family.filter = relationTypeFilter(use.TypeColumn, use.TypeValues)
		families = append(families, family)
	}
	return families
}

// declaredUseFamilies renders one kind's declared families as the anti-join shape
// this filter reads, before any catalog filter. A relation family reads its owner
// column and a column family the column that holds the number; a component family
// reads COMPONENT, a page-frame family PAGEFRAME, and an applied value both lists
// that carry it, because `object describe` and `object where-used` name an owner
// from either one: the metadata list that states the owner table on the row, and
// the page component list that states the owner as a page. Each family keeps the
// word describe publishes it with, and the class term a polymorphic column carries
// stays on the anti-join, so a row that names another class with this number does
// not count as a use.
func declaredUseFamilies(usage SupportUsage) []UnusedReference {
	families := unusedFamiliesFromUses(usage.UsedBy)
	for _, column := range usage.ComponentUsedBy {
		families = append(families, UnusedReference{Role: WhereUsedComponent, Table: "COMPONENT", Column: column})
	}
	for _, frameUse := range usage.LayoutFrameUsedBy {
		families = append(families, UnusedReference{Role: frameUse.Role, Table: "PAGEFRAME", Column: frameUse.Column})
	}
	if usage.AppliedValues {
		families = append(families,
			UnusedReference{Role: WhereUsedMetadata, Table: "OBJECT_X_METADATA", Column: "REF_OI"},
			UnusedReference{Role: "page_component_metadata", Table: "MESSAGE_X_COMPMETA", Column: "REF_OI"})
	}
	return families
}

// DiscoverUnusedObjects lists the identities of one kind that no stored row
// places or references, and whose selected row is not in the Trashcan. The
// reference test reads every stored version, not the version a mode selects: an
// old placement still means an administrator must look before deleting.
func DiscoverUnusedObjects(ctx context.Context, model *designmodel.Model, spec ObjectDiscoverySpec, mode string, limit int) ([]ObjectSummary, []UnusedReference, designmodel.LoadStats, error) {
	families, held := UnusedReferenceFamilies(spec.Kind)
	if !held {
		return nil, nil, designmodel.LoadStats{}, fmt.Errorf("object kind %q has no unused reference families; accepted kinds are %s", spec.Kind, strings.Join(UnusedKinds(), ", "))
	}
	stored := spec.stored()
	for _, family := range families {
		stored.AntiJoin = append(stored.AntiJoin, rowstore.AntiJoin{Table: family.Table, Column: family.Column, Predicate: family.filter})
	}
	// The Trashcan is the object's selected row, not any version of it: a
	// restored object is a later row in an ordinary folder, so it stays a cleanup
	// candidate. The selected row is the one this projection returns (the newest
	// row the mode admits), so the test is a predicate on that row's own folder
	// link.
	//
	// Read as an exclusion of the Trashcan number, the unknown comparison drops a
	// row whose folder link is NULL before one reference row is read, so every kind
	// that stores the link uses the same folder-link test instead
	// (`outsideTrash := folder.IsNull() || folderOI != 2000000001`): a null key is
	// the root namespace and stays a candidate, and a row whose link is the
	// Trashcan number is dropped from the stored key alone, so a repository whose
	// Trashcan folder row is missing answers the same. A walked kind that stores no
	// folder at all (a page template, a design layer, an output queue, a style
	// sheet, a data file) keeps its whole population. A variable is the one kind
	// that keeps the exclusion, because a folder-less variable is a system variable.
	//
	// Only a kind stored in a folder can be in the Trashcan. A font and
	// a message type carry no FOLDER_OI, so the test is not one those listings can
	// state; they are never in a Trashcan.
	//
	// Each term is added to a copy of the spec's predicate, so a family value the
	// caller holds back for a second read keeps its own slices.
	addTerm := func(term rowstore.Term) {
		stored.Predicate = append(append(rowstore.Predicate{}, stored.Predicate...), term)
	}
	if table, held := catalog.Current().Table(spec.Table); held {
		if _, folder := table.Column("FOLDER_OI"); folder {
			trashcan := rowstore.Term{Column: "FOLDER_OI", Values: []rowstore.Value{rowstore.Int32Value(designmodel.TrashcanFolderOI())}}
			if unusedFolderlessRowIsASystemObject(spec.Kind) {
				stored.Exclude = append(append(rowstore.Predicate{}, stored.Exclude...), trashcan)
			} else {
				trashcan.Comparison = rowstore.MatchNotEqual
				addTerm(trashcan)
			}
		}
	}
	// A system identity is not a cleanup candidate: it is a row the administrator
	// did not create.
	if first, held := designmodel.KindFirstUserIdentity(spec.Kind); held {
		addTerm(rowstore.Term{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(first)}, Comparison: rowstore.MatchAtLeast})
	}
	identities, stats, err := model.DiscoverObjects(ctx, stored, "", designmodel.VersionMode(mode), limit)
	if err != nil {
		return nil, nil, stats, err
	}
	return objectSummaries(spec, identities), families, stats, nil
}
