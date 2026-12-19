package exstream

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// whereUsedNode is one object a reverse walk has reached: its class, the route
// word that made the queried object used, and the users between them.
type whereUsedNode struct {
	kind  string
	ref   ObjectRef
	role  string
	path  []WhereUsedStep
	depth int
}

// whereUsedAnswer is the reverse read of one object: its users and the users
// whose own class the repository does not state.
type whereUsedAnswer struct {
	users    []whereUsedUser
	unknowns []WhereUsedUnknown
}

func whereUsedAnswerKey(kind string, oi int64) string {
	return kind + ":" + strconv.FormatInt(oi, 10)
}

// whereUsedLevelRead is what the objects of one walk level share: the support
// owners that name them, which every kind reads through the same families, the
// components whose message list holds any page in the level, the components that
// place any library component or design layer in the level, the components that
// name any rule in the level, the owner placements of any section or document in
// the level, and the page type of every MESSAGE owner those reads reached.
type whereUsedLevelRead struct {
	support         map[int64][]whereUsedSupportOwner
	unknowns        map[int64][]WhereUsedUnknown
	components      map[int64][]ComponentUse
	componentRefs   map[int64][]ComponentUse
	componentColumn string
	variables       map[int64]variableUseParts
	rules           map[int64]whereUsedRuleComponents
	placements      map[string]map[int64][]ownerUse
	pageTypes       map[int64]int64
}

// whereUsedRuleComponents is one rule's two component families: the component
// that keeps the rule in its own RULE_OI column and the component whose
// COMPONENT_X_RULE list holds it.
type whereUsedRuleComponents struct {
	components         []ComponentUse
	relationComponents []ComponentUse
}

// whereUsedOneObjectLevels switches to reading a level one object at a time
// instead of in one batch. Both shapes publish the same answer in the same
// order.
var whereUsedOneObjectLevels = false

// whereUsedLevelAnswers reads the users of every object one walk level holds.
// A level of a heavily used object holds hundreds of pages and thousands of
// rules, and each of them would read every reverse family on its own; the
// families they have in common are read once for the whole level instead.
func (s Store) whereUsedLevelAnswers(ctx context.Context, nodes []whereUsedNode, mode string) (map[string]*whereUsedAnswer, error) {
	byKind := map[string][]int64{}
	kinds := make([]string, 0, len(nodes))
	seen := map[string]bool{}
	for _, node := range nodes {
		key := whereUsedAnswerKey(node.kind, node.ref.OI)
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, held := byKind[node.kind]; !held {
			kinds = append(kinds, node.kind)
		}
		byKind[node.kind] = append(byKind[node.kind], node.ref.OI)
	}
	answers := make(map[string]*whereUsedAnswer, len(seen))
	for _, kind := range kinds {
		if whereUsedOneObjectLevels {
			for _, oi := range byKind[kind] {
				answer, err := s.whereUsedKindAnswers(ctx, kind, []int64{oi}, mode)
				if err != nil {
					return nil, err
				}
				answers[whereUsedAnswerKey(kind, oi)] = answer[oi]
			}
			continue
		}
		read, err := s.whereUsedKindAnswers(ctx, kind, byKind[kind], mode)
		if err != nil {
			return nil, err
		}
		for oi, answer := range read {
			answers[whereUsedAnswerKey(kind, oi)] = answer
		}
	}
	return answers, nil
}

// whereUsedKindAnswers reads the users of many objects of one kind, with the
// families they share read once for the group.
func (s Store) whereUsedKindAnswers(ctx context.Context, kind string, ois []int64, mode string) (map[int64]*whereUsedAnswer, error) {
	shared := &whereUsedLevelRead{}
	var err error
	if uses := whereUsedLevelSupportUses(kind); uses != nil {
		if shared.support, shared.unknowns, err = s.whereUsedSupportOwnersLevel(ctx, ois, uses); err != nil {
			return nil, err
		}
	}
	if kind == "page" || kind == "message" {
		if shared.components, err = s.whereUsedComponentUsesLevel(ctx, ois, mode); err != nil {
			return nil, err
		}
	}
	if column := whereUsedComponentReferenceColumn(kind); column != "" && len(ois) > 1 {
		shared.componentColumn = column
		if shared.componentRefs, shared.pageTypes, err = s.componentUsesByRefLevel(ctx, column, ois, mode); err != nil {
			return nil, err
		}
	}
	if families := whereUsedPlacementFamilies(kind); families != nil && len(ois) > 1 {
		if shared.placements, err = s.whereUsedPlacementsLevel(ctx, families, ois, mode); err != nil {
			return nil, err
		}
	}
	if kind == "variable" {
		if shared.variables, err = s.variableUsePartsLevel(ctx, ois, mode, 0); err != nil {
			return nil, err
		}
	}
	if kind == "rule" {
		if shared.rules, shared.pageTypes, err = s.whereUsedRuleComponentUsesLevel(ctx, ois, mode); err != nil {
			return nil, err
		}
	}
	answers := make(map[int64]*whereUsedAnswer, len(ois))
	for _, oi := range ois {
		users, unknowns, err := s.whereUsedUsers(ctx, kind, oi, mode, shared)
		if err != nil {
			return nil, err
		}
		answers[oi] = &whereUsedAnswer{users: users, unknowns: unknowns}
	}
	return answers, nil
}

// whereUsedLevelSupportUses names the support families a kind reads, so a level
// reads them once for every object it holds. A kind with no support family
// answers nil and is read one object at a time.
//
// A cascading style sheet is named under two spellings, and both must take the
// level read. A caller queries "stylesheet"; the walk reaches the same row as
// the user a font or a style reports, whose kind word is "style_sheet". The
// one-object answer for a sheet reads its eight applying families from the shared
// level state, so a level that spells the kind the way its user does has to ask
// for that same state; without the alias the second spelling would read each
// sheet on its own instead of once per level.
func whereUsedLevelSupportUses(kind string) []SupportObjectUse {
	switch kind {
	case "variable":
		return variableSupportUses()
	case "function":
		return functionSupportUses()
	case "rule":
		return ruleSupportUses()
	case "page_template":
		return pageTemplateSupportUses()
	case "stylesheet", "style_sheet":
		return styleSheetSupportUses()
	case "page", "paragraph", "message":
		return pageReferenceFamilies
	case "data_file":
		return dataFileSupportUses()
	case "output_queue":
		return outputQueueSupportUses()
	}
	if usage, held := supportUsageForKind(kind); held {
		return usage.UsedBy
	}
	return nil
}

// whereUsedRowsNamingAny reads the rows of one relation or owner table that name
// any of the objects, grouped by the object and ordered as a one-object read of
// the same family orders them.
func (s Store) whereUsedRowsNamingAny(ctx context.Context, table, column string, refs []int64, fields []string,
	order []rowstore.OrderTerm, filter rowstore.Predicate) (map[int64][]rowstore.Row, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("reverse references require the shared read model")
	}
	rows, _, err := s.readModel.LongRowsNamingAny(ctx, table, column, refs, fields, order, filter)
	return rows, err
}

// whereUsedFamilyOwnerOIs is one reverse family of a walk level: the owners that
// name any of the objects, grouped by the object. It keeps the shape a one-object
// read has, so a level read publishes the owners a one-object read publishes: a
// relation row that carries the owner version is kept only at the version its row
// names, a relation row without one is the placement itself, and a column family
// is kept only when the published owner row still stores the number.
func (s Store) whereUsedFamilyOwnerOIs(ctx context.Context, use SupportObjectUse, refs []int64) (map[int64][]int64, error) {
	result := make(map[int64][]int64, len(refs))
	table, column := use.Table, use.Column
	if use.RelationTable != "" {
		table, column = use.RelationTable, use.RelationColumn
		if column == "" {
			column = "REF_OI"
		}
	}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return result, err
	}
	hasColumn, err := s.tableHasColumn(ctx, table, column)
	if err != nil || !hasColumn {
		return result, err
	}
	filter := relationTypeFilter(use.TypeColumn, use.TypeValues)
	if use.RelationTable != "" {
		placements, err := s.tableHasColumn(ctx, table, "OWNER_VERSION")
		if err != nil {
			return nil, err
		}
		if !placements {
			rows, err := s.whereUsedRowsNamingAny(ctx, table, column, refs, []string{"OWNER_OI"},
				[]rowstore.OrderTerm{{Column: "OWNER_OI"}}, filter)
			if err != nil {
				return nil, err
			}
			for ref, found := range rows {
				for _, row := range found {
					oi, err := designmodel.RelationLong(row["OWNER_OI"])
					if err != nil {
						return nil, fmt.Errorf("%s OWNER_OI: %w", table, err)
					}
					if oi != 0 {
						result[ref] = append(result[ref], oi)
					}
				}
				result[ref] = uniqueInt64s(result[ref])
			}
			return result, nil
		}
		rows, err := s.whereUsedRowsNamingAny(ctx, table, column, refs, []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"},
			[]rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION", Descending: true}, {Column: "SEQ_NUM"}}, filter)
		if err != nil {
			return nil, err
		}
		ownersByRef := make(map[int64][]relationOwnerRow, len(rows))
		var all []int64
		for ref, found := range rows {
			for _, row := range found {
				oi, err := designmodel.RelationLong(row["OWNER_OI"])
				if err != nil {
					return nil, fmt.Errorf("%s OWNER_OI: %w", table, err)
				}
				version, err := designmodel.RelationLong(row["OWNER_VERSION"])
				if err != nil {
					return nil, fmt.Errorf("%s OWNER_VERSION: %w", table, err)
				}
				if oi != 0 {
					ownersByRef[ref] = append(ownersByRef[ref], relationOwnerRow{oi: oi, version: version})
					all = append(all, oi)
				}
			}
		}
		ownerVersioned, err := s.tableHasColumn(ctx, use.Table, "VERSION")
		if err != nil {
			return nil, err
		}
		if !ownerVersioned {
			for ref, owners := range ownersByRef {
				result[ref] = uniqueInt64s(relationOwnerOIs(owners))
			}
			return result, nil
		}
		published, err := s.whereUsedOwnerRefs(ctx, use.Kind, use.Table, all)
		if err != nil {
			return nil, err
		}
		for ref, owners := range ownersByRef {
			result[ref] = ownersAtPublishedVersion(owners, published)
		}
		return result, nil
	}
	rows, err := s.whereUsedRowsNamingAny(ctx, table, column, refs, []string{"OI"}, []rowstore.OrderTerm{{Column: "OI"}}, nil)
	if err != nil {
		return nil, err
	}
	oisByRef := make(map[int64][]int64, len(rows))
	var all []int64
	for ref, found := range rows {
		for _, row := range found {
			oi, err := designmodel.RelationLong(row["OI"])
			if err != nil {
				return nil, fmt.Errorf("%s OI: %w", table, err)
			}
			if oi != 0 {
				oisByRef[ref] = append(oisByRef[ref], oi)
			}
		}
		oisByRef[ref] = uniqueInt64s(oisByRef[ref])
		all = append(all, oisByRef[ref]...)
	}
	versioned, err := s.tableHasColumn(ctx, table, "VERSION")
	if err != nil {
		return nil, err
	}
	if !versioned {
		return oisByRef, nil
	}
	published, err := s.whereUsedOwnerRefs(ctx, use.Kind, table, all)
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
		return result, nil
	}
	ownerRows, err := s.rowsByObjectVersion(ctx, table, "OI, VERSION, "+column, versions)
	if err != nil {
		return nil, err
	}
	for ref, ois := range oisByRef {
		for _, oi := range ois {
			if _, held := versions[oi]; !held {
				continue
			}
			row, found := ownerRows[oi]
			if !found || parseInt(row[column]) != ref {
				continue
			}
			result[ref] = append(result[ref], oi)
		}
	}
	return result, nil
}

// whereUsedSupportOwnersLevel reads the support owners of every object in a
// level, one family read for the group and one batched header read per table.
func (s Store) whereUsedSupportOwnersLevel(ctx context.Context, refs []int64, uses []SupportObjectUse) (map[int64][]whereUsedSupportOwner, map[int64][]WhereUsedUnknown, error) {
	ownersByRef := make(map[int64][]supportObjectOwnerUse, len(refs))
	seen := make(map[int64]map[string]bool, len(refs))
	for _, ref := range refs {
		seen[ref] = map[string]bool{}
	}
	for index, use := range uses {
		owners, err := s.whereUsedFamilyOwnerOIs(ctx, use, refs)
		if err != nil {
			return nil, nil, err
		}
		for ref, found := range owners {
			for _, ownerOI := range found {
				key := use.Role + ":" + strconv.FormatInt(ownerOI, 10)
				if seen[ref][key] {
					continue
				}
				seen[ref][key] = true
				ownersByRef[ref] = append(ownersByRef[ref], supportObjectOwnerUse{use: use, useIndex: index, ownerOI: ownerOI})
			}
		}
	}
	tables := make([]string, 0, len(uses))
	oisByTable := map[string][]int64{}
	kindByTable := map[string]string{}
	var messageOIs []int64
	for _, ref := range refs {
		for _, one := range ownersByRef[ref] {
			if one.use.Table == "MESSAGE" {
				messageOIs = append(messageOIs, one.ownerOI)
			}
			if _, held := kindByTable[one.use.Table]; !held {
				tables = append(tables, one.use.Table)
				kindByTable[one.use.Table] = one.use.Kind
			}
			oisByTable[one.use.Table] = append(oisByTable[one.use.Table], one.ownerOI)
		}
	}
	for _, table := range tables {
		if err := s.prefetchObjectRefs(ctx, kindByTable[table], table, oisByTable[table]); err != nil {
			return nil, nil, err
		}
	}
	pageTypes, err := s.MessagePageTypes(ctx, messageOIs)
	if err != nil {
		return nil, nil, err
	}
	owners := make(map[int64][]whereUsedSupportOwner, len(refs))
	unknowns := make(map[int64][]WhereUsedUnknown, len(refs))
	for _, ref := range refs {
		for _, one := range ownersByRef[ref] {
			owner, unknown, err := s.whereUsedResolveSupportOwner(ctx, one.use, one.ownerOI, pageTypes)
			if err != nil {
				return nil, nil, err
			}
			if unknown != nil {
				unknowns[ref] = append(unknowns[ref], *unknown)
			}
			owners[ref] = append(owners[ref], owner)
		}
	}
	return owners, unknowns, nil
}

// variableUsePartsLevel reads the describe parts of every variable one walk
// level holds: the component runs that hold a run of it, the data-file mappings
// that map it and the metadata uses that name it. The two families that scale
// with a level are read once for the whole level; a walk level passes bound zero,
// so a one-object read keeps the describe bound it publishes at. The metadata
// uses stay one read per variable: that read resolves the owner version of every
// applied value the selected mode admits, which is a per-owner read the level does
// not share.
func (s Store) variableUsePartsLevel(ctx context.Context, ois []int64, mode string, bound int) (map[int64]variableUseParts, error) {
	if len(ois) == 1 || bound > 0 {
		parts := make(map[int64]variableUseParts, len(ois))
		for _, oi := range ois {
			one, err := s.variableUsePartsOne(ctx, oi, mode, bound)
			if err != nil {
				return nil, err
			}
			parts[oi] = one
		}
		return parts, nil
	}
	components, err := s.variableComponentUsesLevel(ctx, ois)
	if err != nil {
		return nil, err
	}
	layouts, err := s.variableDataFileLayoutUsesLevel(ctx, ois, mode)
	if err != nil {
		return nil, err
	}
	parts := make(map[int64]variableUseParts, len(ois))
	for _, oi := range ois {
		one := variableUseParts{Components: components[oi], DataFileLayouts: layouts[oi]}
		if one.Metadata, one.MetadataTruncated, err = s.variableMetadataUses(ctx, oi, mode, bound); err != nil {
			return nil, err
		}
		parts[oi] = one
	}
	return parts, nil
}

// variableUsePartsOne reads the describe parts of one variable. bound caps each
// list the way describe caps it; the walk passes zero because it has to name
// every user.
func (s Store) variableUsePartsOne(ctx context.Context, oi int64, mode string, bound int) (variableUseParts, error) {
	var one variableUseParts
	var err error
	if one.Components, one.ComponentsTruncated, err = s.variableComponentUses(ctx, oi, bound); err != nil {
		return one, err
	}
	if one.DataFileLayouts, one.DataFileLayoutsTruncated, err = s.variableDataFileLayoutUses(ctx, oi, mode, bound); err != nil {
		return one, err
	}
	one.Metadata, one.MetadataTruncated, err = s.variableMetadataUses(ctx, oi, mode, bound)
	return one, err
}

// whereUsedComponentReferenceColumn names the COMPONENT column a walk kind reads
// its own users from: a library component is placed by the components that hold
// it, and a design layer by the components that hold the layer. Every other kind
// reads its users through its own walk or a declared family instead.
func whereUsedComponentReferenceColumn(kind string) string {
	switch kind {
	case "library_component":
		return "LIBCOMP_OI"
	case "design_layer":
		return designLayerComponentColumn
	}
	return ""
}

// componentUsesByRefLevel reads the components that place any of one walk level's
// objects in one statement, and the page type of every MESSAGE owner that read
// reached. A repository's COMPONENT index may cover only its owner and list
// pointers, not LIBCOMP_OI or DESIGNLAYER_OI, so a statement per object scans the
// whole table; reading one level together avoids that repeated scan.
func (s Store) componentUsesByRefLevel(ctx context.Context, column string, ois []int64, mode string) (map[int64][]ComponentUse, map[int64]int64, error) {
	result := make(map[int64][]ComponentUse, len(ois))
	if len(ois) == 0 {
		return result, nil, nil
	}
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !exists {
		return result, nil, err
	}
	hasColumn, err := s.tableHasColumn(ctx, "COMPONENT", column)
	if err != nil || !hasColumn {
		return result, nil, err
	}
	if s.readModel == nil {
		return nil, nil, fmt.Errorf("component reads require the shared read model")
	}
	tables, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, nil, err
	}
	rows, _, err := s.readModel.ComponentUses(ctx, rowstore.ComponentUsesRequest{
		Column: column, ReferenceOIs: ois, OwnerTables: tables, Approved: mode == "approved",
	})
	if err != nil {
		return nil, nil, err
	}
	found := make([]sourceComponentUseRow, 0, len(rows))
	refs := make([]int64, 0, len(rows))
	for _, row := range rows {
		ref, err := row.Integer("REF_OI", true)
		if err != nil {
			return nil, nil, err
		}
		found = append(found, row)
		refs = append(refs, ref)
	}
	uses, err := s.componentUsesFromRows(ctx, found, refs, false, componentKindForRefColumn(column), column, mode)
	if err != nil {
		return nil, nil, err
	}
	uses, err = s.selectedComponentUses(ctx, uses)
	if err != nil {
		return nil, nil, err
	}
	messageOIs := make([]int64, 0, len(uses))
	for _, use := range uses {
		result[use.referenceOI] = append(result[use.referenceOI], use)
		messageOIs = append(messageOIs, use.OwnerOI)
	}
	pageTypes, err := s.MessagePageTypes(ctx, messageOIs)
	if err != nil {
		return nil, nil, err
	}
	return result, pageTypes, nil
}

// whereUsedPlacementFamily is one owner relation a hierarchy kind reads: the
// relation table, the owner table its OWNER_OI names, and the class word the
// owner is reported under.
type whereUsedPlacementFamily struct {
	relation string
	owner    string
	kind     string
}

// whereUsedPlacementFamilies names the placement relations a hierarchy kind
// reads: a paragraph is placed by a section through SECTION_X_PARA, and a section
// is placed by a parent section and by a document. A page reads its documents
// through DOCUMENT_X_MESSAGE, which carries the placement's own page position and
// number, so that family keeps its one-object read.
func whereUsedPlacementFamilies(kind string) []whereUsedPlacementFamily {
	switch kind {
	case "paragraph", "message":
		return []whereUsedPlacementFamily{{"SECTION_X_PARA", "SECTION", "section"}}
	case "section":
		return []whereUsedPlacementFamily{
			{"SECTION_X_SECTION", "SECTION", "section"},
			{"DOCUMENT_X_SECTION", "DOCUMENT", "document"},
		}
	}
	return nil
}

// whereUsedPlacementsLevel reads the owner placements of every object in one walk
// level, one statement per relation, and resolves every owner they name in one
// batch per owner table. A read per object costs three statements - the
// placement, the owner version the mode selects and the owner header - so reading
// a large population one object at a time repeats them.
//
// The rows keep the order and the duplicate rule of a one-object read: the
// relation's owner pair is compared as one placement and kept once, and an owner
// is published only at the version the selected mode resolves it to, which is the
// check resolveOwnerObjectUses applies.
func (s Store) whereUsedPlacementsLevel(ctx context.Context, families []whereUsedPlacementFamily, ois []int64, mode string) (map[string]map[int64][]ownerUse, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("owner placement reads require the shared read model")
	}
	result := make(map[string]map[int64][]ownerUse, len(families))
	placements := make([]map[int64][]ownerUse, len(families))
	oisByOwnerTable := map[string][]int64{}
	for index, family := range families {
		exists, err := s.tableExists(ctx, family.relation)
		if err != nil {
			return nil, err
		}
		placements[index] = make(map[int64][]ownerUse, len(ois))
		result[family.relation] = nil
		if !exists {
			continue
		}
		rows, err := s.whereUsedRowsNamingAny(ctx, family.relation, "REF_OI", ois, []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"},
			[]rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION", Descending: true}, {Column: "SEQ_NUM"}}, nil)
		if err != nil {
			return nil, err
		}
		for _, ref := range ois {
			seen := map[string]bool{}
			for _, row := range rows[ref] {
				oi, err := designmodel.RelationLong(row["OWNER_OI"])
				if err != nil {
					return nil, fmt.Errorf("%s OWNER_OI: %w", family.relation, err)
				}
				version, err := designmodel.RelationLong(row["OWNER_VERSION"])
				if err != nil {
					return nil, fmt.Errorf("%s OWNER_VERSION: %w", family.relation, err)
				}
				seq, err := designmodel.RelationLong(row["SEQ_NUM"])
				if err != nil {
					return nil, fmt.Errorf("%s SEQ_NUM: %w", family.relation, err)
				}
				key := fmt.Sprintf("%d:%d:%d", oi, version, seq)
				if seen[key] {
					continue
				}
				seen[key] = true
				placements[index][ref] = append(placements[index][ref], ownerUse{OwnerOI: oi, OwnerVersion: version, Seq: seq})
				oisByOwnerTable[family.owner] = append(oisByOwnerTable[family.owner], oi)
			}
		}
	}
	ownersByTable := make(map[string]map[int64]map[string]string, len(families))
	for _, family := range families {
		if _, held := ownersByTable[family.owner]; held {
			continue
		}
		versions, err := s.latestVersions(ctx, family.owner, oisByOwnerTable[family.owner], mode)
		if err != nil {
			return nil, err
		}
		owners, err := s.rowsByObjectVersion(ctx, family.owner, "OI, VERSION, NAME, VERSION_STATUS", versions)
		if err != nil {
			return nil, err
		}
		ownersByTable[family.owner] = owners
	}
	for index, family := range families {
		owners := ownersByTable[family.owner]
		users := make(map[int64][]ownerUse, len(ois))
		for ref, found := range placements[index] {
			for _, item := range found {
				row, held := owners[item.OwnerOI]
				if !held || parseInt(row["VERSION"]) != item.OwnerVersion {
					continue
				}
				item.Name = row["NAME"]
				item.Status = parseInt(row["VERSION_STATUS"])
				users[ref] = append(users[ref], item)
			}
		}
		result[family.relation] = users
	}
	return result, nil
}

// whereUsedComponentUsesLevel reads the components whose message list holds any
// of the pages in one statement.
func (s Store) whereUsedComponentUsesLevel(ctx context.Context, ois []int64, mode string) (map[int64][]ComponentUse, error) {
	result := make(map[int64][]ComponentUse, len(ois))
	for _, table := range []string{"COMPONENT", "COMPONENT_X_MESS"} {
		exists, err := s.tableExists(ctx, table)
		if err != nil || !exists {
			return result, err
		}
	}
	hasColumn, err := s.tableHasColumn(ctx, "COMPONENT_X_MESS", "MESSAGE_OI")
	if err != nil || !hasColumn {
		return result, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("component reads require the shared read model")
	}
	ownerTables, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, err
	}
	facts, _, err := s.readModel.ComponentUses(ctx, rowstore.ComponentUsesRequest{
		RelationTable: "COMPONENT_X_MESS", TargetColumn: "MESSAGE_OI", ReferenceOIs: ois,
		OwnerTables: ownerTables, Approved: mode == "approved",
	})
	if err != nil {
		return nil, err
	}
	rowsByRef := make(map[int64][]sourceComponentUseRow, len(ois))
	for _, fact := range facts {
		// A read of one reference projects no reference column, so every row it
		// returns belongs to the one object that was asked for.
		ref := ois[0]
		if len(ois) > 1 {
			if ref, err = fact.Integer("REF_OI", true); err != nil {
				return nil, err
			}
		}
		rowsByRef[ref] = append(rowsByRef[ref], fact)
	}
	for _, oi := range ois {
		uses, err := s.componentUsesFromRows(ctx, rowsByRef[oi], nil, true, "content_message_reference", "COMPONENT_X_MESS.MESSAGE_OI", mode)
		if err != nil {
			return nil, err
		}
		uses, err = s.selectedComponentUses(ctx, uses)
		if err != nil {
			return nil, err
		}
		result[oi] = uses
	}
	return result, nil
}

// whereUsedRuleComponentUsesLevel reads the two component families that name any
// of the rules one walk level holds - COMPONENT.RULE_OI and the COMPONENT_X_RULE
// list - in one statement each for the whole level, and resolves the page type of
// every MESSAGE owner they reach in one read.
func (s Store) whereUsedRuleComponentUsesLevel(ctx context.Context, ois []int64, mode string) (map[int64]whereUsedRuleComponents, map[int64]int64, error) {
	result := make(map[int64]whereUsedRuleComponents, len(ois))
	direct, err := s.ruleComponentUsesLevel(ctx, ois, mode, false)
	if err != nil {
		return nil, nil, err
	}
	relation, err := s.ruleComponentUsesLevel(ctx, ois, mode, true)
	if err != nil {
		return nil, nil, err
	}
	var messageOIs []int64
	for _, oi := range ois {
		one := whereUsedRuleComponents{components: direct[oi], relationComponents: relation[oi]}
		result[oi] = one
		// A component owner is a MESSAGE row, a library component or a page
		// template, and only the number says which, so every owner is offered to
		// the page type read: it answers for the owners that store one.
		for _, uses := range [][]ComponentUse{one.components, one.relationComponents} {
			for _, use := range uses {
				messageOIs = append(messageOIs, use.OwnerOI)
			}
		}
	}
	pageTypes, err := s.MessagePageTypes(ctx, messageOIs)
	if err != nil {
		return nil, nil, err
	}
	return result, pageTypes, nil
}

// ruleComponentUsesLevel reads one rule component family for every object in a
// level. relation names the COMPONENT_X_RULE list read; its absence reads the
// RULE_OI column a component keeps a rule of its own in.
func (s Store) ruleComponentUsesLevel(ctx context.Context, ois []int64, mode string, relation bool) (map[int64][]ComponentUse, error) {
	result := make(map[int64][]ComponentUse, len(ois))
	table, column := "COMPONENT", "RULE_OI"
	if relation {
		table = "COMPONENT_X_RULE"
	}
	exists, err := s.componentRuleFamilyExists(ctx, table, column)
	if err != nil || !exists {
		return result, err
	}
	owners, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("rule component uses require the shared read model")
	}
	rows, _, err := s.readModel.LibraryRuleComponentUses(ctx, ois, column, relation, owners, designmodel.VersionMode(mode), 0, false)
	if err != nil {
		return nil, err
	}
	kind, columnName := "rule_ref", column
	if relation {
		kind, columnName = "content_rule_reference", "COMPONENT_X_RULE.RULE_OI"
	}
	// One pass names the owner of every use in the level: resolving, selecting and
	// reading the owner headers per rule is what the level read exists to avoid, so
	// the uses are resolved as one set and split back by the rule each row names.
	var found []sourceComponentUseRow
	var refs []int64
	for _, oi := range ois {
		for _, row := range rows[oi] {
			found = append(found, row)
			refs = append(refs, oi)
		}
	}
	uses, err := s.componentUsesFromRows(ctx, found, refs, relation, kind, columnName, mode)
	if err != nil {
		return nil, err
	}
	uses, err = s.selectedComponentUses(ctx, uses)
	if err != nil {
		return nil, err
	}
	for _, use := range uses {
		result[use.referenceOI] = append(result[use.referenceOI], use)
	}
	return result, nil
}

// componentRuleFamilyExists reports whether the repository stores one rule
// component family: the table, and the column that names the rule.
func (s Store) componentRuleFamilyExists(ctx context.Context, table, column string) (bool, error) {
	for _, name := range []string{"COMPONENT", table} {
		exists, err := s.tableExists(ctx, name)
		if err != nil || !exists {
			return false, err
		}
	}
	return s.tableHasColumn(ctx, table, column)
}
