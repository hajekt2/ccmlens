package exstream

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) componentRefsForOwner(ctx context.Context, ownerOI int64, ownerTN string) ([]ComponentRef, error) {
	ownerVersion, err := s.latestComponentOwnerVersion(ctx, ownerOI, ownerTN)
	if err != nil || ownerVersion == 0 {
		return nil, err
	}
	return s.componentRefsForOwnerVersion(ctx, ownerOI, ownerVersion, ownerTN)
}

func (s Store) pageContentComponents(ctx context.Context, oi, version int64, maxDepth int) ([]ContentComponent, error) {
	if oi == 0 || version == 0 {
		return nil, nil
	}
	refs, err := s.componentRefsForOwnerVersion(ctx, oi, version, "21")
	if err != nil {
		return nil, err
	}
	return s.contentComponents(ctx, refs, 0, 0, maxDepth, map[string]bool{})
}

func (s Store) componentRefsForOwnerVersion(ctx context.Context, ownerOI, ownerVersion int64, ownerTN string) ([]ComponentRef, error) {
	items, err := s.componentRefsForOwnerVersions(ctx, []componentRefOwner{{OI: ownerOI, Version: ownerVersion, TN: ownerTN}})
	if err != nil {
		return nil, err
	}
	return items[0], nil
}

type componentRefOwner struct {
	OI           int64
	Version      int64
	TN           string
	ParagraphSeq int64
	// Group is the document a batched prefetch read this owner for. Every map an
	// enrichment builds is per document, as every per-document path builds one per
	// document, so a batch that spans documents must not merge them. Zero means the
	// caller reads one document, as every per-document path does.
	Group int64
}

func (s Store) componentRefsForOwnerVersions(ctx context.Context, owners []componentRefOwner) ([][]ComponentRef, error) {
	result := make([][]ComponentRef, len(owners))
	if len(owners) == 0 {
		return result, nil
	}
	rawByOwner := map[string][]ComponentRef{}
	pendingByKey := map[string]componentRefOwner{}
	if s.cache != nil {
		if s.cache.componentRefs == nil {
			s.cache.componentRefs = map[string][]ComponentRef{}
		}
	}
	for _, owner := range owners {
		key := componentOwnerVersionCacheKey(owner.OI, owner.Version, owner.TN)
		if s.cache != nil {
			if cached, ok := s.cache.componentRefs[key]; ok {
				rawByOwner[key] = cloneComponentRefs(cached)
				continue
			}
		}
		pendingByKey[key] = owner
	}
	pending := make([]componentRefOwner, 0, len(pendingByKey))
	for _, owner := range pendingByKey {
		pending = append(pending, owner)
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].OI != pending[j].OI {
			return pending[i].OI < pending[j].OI
		}
		if pending[i].Version != pending[j].Version {
			return pending[i].Version < pending[j].Version
		}
		return pending[i].TN < pending[j].TN
	})
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		chunk := pending[start:end]

		keys := make([]rowstore.ComponentInventoryOwner, 0, len(chunk))
		for _, owner := range chunk {
			keys = append(keys, rowstore.ComponentInventoryOwner{OI: owner.OI, Version: owner.Version, TN: owner.TN})
		}
		facts, _, err := s.readModel.ComponentInventory(ctx, keys)
		if err != nil {
			return nil, err
		}
		items := componentRefsFromRows(facts)
		groups := make(map[string]int64, len(chunk))
		for _, owner := range chunk {
			if owner.Group != 0 {
				groups[componentOwnerVersionCacheKey(owner.OI, owner.Version, owner.TN)] = owner.Group
			}
		}
		if err := s.enrichComponentRefs(ctx, items, groups); err != nil {
			return nil, err
		}
		for _, item := range items {
			key := componentOwnerVersionCacheKey(item.OwnerOI, item.Version, item.OwnerTN)
			rawByOwner[key] = append(rawByOwner[key], item)
		}
		if s.cache != nil {
			for _, owner := range chunk {
				key := componentOwnerVersionCacheKey(owner.OI, owner.Version, owner.TN)
				s.cache.componentRefs[key] = cloneComponentRefs(rawByOwner[key])
			}
		}
	}
	for index, owner := range owners {
		key := componentOwnerVersionCacheKey(owner.OI, owner.Version, owner.TN)
		result[index] = cloneComponentRefs(rawByOwner[key])
		for itemIndex := range result[index] {
			result[index][itemIndex].ParagraphSeq = owner.ParagraphSeq
		}
	}
	return result, nil
}

// componentRefNameTargets is the one place the reference columns that the
// enrichers resolve by name are listed, beside the kind and table each is read
// from. enrichComponentRef walks them one item at a time; prefetchComponentRefNames
// walks the same list across a whole batch of items so each table is read once.
//
// ManyRuleOI and ManyFuncOI are absent because they name no object to read: each
// holds the OI of a COMPONENT_X_RULE or COMPONENT_X_FUNC list, and the rules and
// functions a component holds come from the rows of that list
// (componentContentRuleFindings and componentContentFunctionFindings).
var componentRefNameTargets = []struct {
	kind   string
	table  string
	column func(ComponentRef) string
}{
	{"language", "E_LANGUAGE", func(item ComponentRef) string { return item.LanguageOI }},
	{"component", "LIBRARYCOMPONENT", func(item ComponentRef) string { return item.LibraryCompOI }},
	{"message", "MESSAGE", func(item ComponentRef) string { return item.ManyMessageOI }},
	{"design_layer", "DESIGN_LAYER", func(item ComponentRef) string { return item.DesignLayerOI }},
	{"named_flow", "NAMED_FLOW", func(item ComponentRef) string { return item.NamedFlowOI }},
	{"field", "FORM_FIELD", func(item ComponentRef) string { return item.ManyFieldOI }},
}

// prefetchComponentRefNames resolves every named reference the enrichers below
// reach for, one read per table for the whole batch instead of one per item.
//
// lookupNameByOI and lookupObjectRef both answer from s.cache.objectRefs under
// the same TABLE:OI key prefetchObjectRefs fills, so filling it here is all
// that is needed - the enrichers need no change and stop reaching the wire.
func (s Store) prefetchComponentRefNames(ctx context.Context, items []ComponentRef) error {
	byTable := map[string][]int64{}
	order := make([]int, 0, len(componentRefNameTargets))
	for index, target := range componentRefNameTargets {
		if _, seen := byTable[target.table]; !seen {
			order = append(order, index)
		}
		for i := range items {
			if oi := parseInt(target.column(items[i])); oi != 0 {
				byTable[target.table] = append(byTable[target.table], oi)
			}
		}
	}
	for _, index := range order {
		target := componentRefNameTargets[index]
		if err := s.prefetchObjectRefs(ctx, target.kind, target.table, byTable[target.table]); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) enrichComponentRefs(ctx context.Context, items []ComponentRef, groups map[string]int64) error {
	var relationOIs []int64
	var ruleOIs []int64
	for i := range items {
		if oi := parseInt(items[i].ManyVarOI); oi != 0 {
			relationOIs = append(relationOIs, oi)
		}
		if oi := parseInt(items[i].RuleOI); oi != 0 {
			ruleOIs = append(ruleOIs, oi)
		}
	}
	if err := s.prefetchComponentVariableUses(ctx, relationOIs); err != nil {
		return err
	}
	if err := s.prefetchLibraryRules(ctx, ruleOIs); err != nil {
		return err
	}
	if err := s.prefetchComponentRefNames(ctx, items); err != nil {
		return err
	}
	// Enrichment memoizes one name per OI, so the batch mirrors the map boundaries
	// a per-document read has: it starts a new map wherever that path would - when
	// the document changes, and after the same number of owners per map the
	// per-document path chunks by. The owner order is the per-document order, so
	// both cut the items the same way and a batched read holds at most the names a
	// per-document read would hold at one time.
	if len(items) == 0 {
		return nil
	}
	stride := s.batchSize()
	sort.SliceStable(items, func(i, j int) bool {
		gi, gj := groups[componentOwnerVersionCacheKey(items[i].OwnerOI, items[i].OwnerVersion, items[i].OwnerTN)], groups[componentOwnerVersionCacheKey(items[j].OwnerOI, items[j].OwnerVersion, items[j].OwnerTN)]
		if gi != gj {
			return gi < gj
		}
		if items[i].OwnerOI != items[j].OwnerOI {
			return items[i].OwnerOI < items[j].OwnerOI
		}
		if items[i].OwnerVersion != items[j].OwnerVersion {
			return items[i].OwnerVersion < items[j].OwnerVersion
		}
		return items[i].OwnerTN < items[j].OwnerTN
	})
	lookups := newComponentRefEnrichment()
	group := groups[componentOwnerVersionCacheKey(items[0].OwnerOI, items[0].OwnerVersion, items[0].OwnerTN)]
	owners := map[string]bool{}
	for i := range items {
		key := componentOwnerVersionCacheKey(items[i].OwnerOI, items[i].OwnerVersion, items[i].OwnerTN)
		if g := groups[key]; g != group {
			lookups, group, owners = newComponentRefEnrichment(), g, map[string]bool{}
		}
		if !owners[key] {
			if len(owners) >= stride {
				lookups, owners = newComponentRefEnrichment(), map[string]bool{}
			}
			owners[key] = true
		}
		if err := s.enrichComponentRef(ctx, &items[i], lookups); err != nil {
			return err
		}
	}
	return nil
}

func newComponentRefEnrichment() *componentRefEnrichment {
	return &componentRefEnrichment{
		languageNames:         map[int64]string{},
		ruleNames:             map[int64]string{},
		variableUses:          map[int64]ComponentFinding{},
		libraryComponentNames: map[int64]string{},
		messageNames:          map[int64]string{},
		designLayerNames:      map[int64]string{},
		namedFlowNames:        map[int64]string{},
		fieldNames:            map[int64]string{},
	}
}

type componentRefEnrichment struct {
	languageNames         map[int64]string
	ruleNames             map[int64]string
	variableUses          map[int64]ComponentFinding
	libraryComponentNames map[int64]string
	messageNames          map[int64]string
	designLayerNames      map[int64]string
	namedFlowNames        map[int64]string
	fieldNames            map[int64]string
}

func (s Store) enrichComponentRef(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	if err := s.enrichComponentRefLanguage(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefRule(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefVariable(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefLibraryComponent(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefMessage(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefDesignLayer(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefNamedFlow(ctx, item, lookups); err != nil {
		return err
	}
	if err := s.enrichComponentRefField(ctx, item, lookups); err != nil {
		return err
	}
	item.Structure = componentStructure(*item)
	return nil
}

func (s Store) enrichComponentRefLanguage(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	oi := parseInt(item.LanguageOI)
	if oi == 0 {
		if strings.TrimSpace(item.LanguageOI) == "0" {
			item.LanguageName = "Default"
		}
		return nil
	}
	if name, ok := lookups.languageNames[oi]; ok {
		item.LanguageName = name
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "E_LANGUAGE", oi)
	if err != nil {
		return err
	}
	lookups.languageNames[oi] = name
	item.LanguageName = name
	return nil
}

func (s Store) enrichComponentRefRule(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	ruleOI := parseInt(item.RuleOI)
	if ruleOI == 0 {
		return nil
	}
	if name, ok := lookups.ruleNames[ruleOI]; ok {
		item.RuleName = name
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "LIBRARYRULE", ruleOI)
	if err != nil {
		return err
	}
	lookups.ruleNames[ruleOI] = name
	item.RuleName = name
	return nil
}

func (s Store) enrichComponentRefVariable(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	variableOI := parseInt(item.ManyVarOI)
	if variableOI == 0 {
		return nil
	}
	if variableUse, ok := lookups.variableUses[variableOI]; ok {
		item.ManyVarTargetOI = variableUse.OI
		item.ManyVarName = variableUse.Name
	} else {
		variableUse, err := s.lookupComponentVariableUse(ctx, variableOI)
		if err != nil {
			return err
		}
		lookups.variableUses[variableOI] = variableUse
		item.ManyVarTargetOI = variableUse.OI
		item.ManyVarName = variableUse.Name
	}
	if item.ManyVarName == "" && item.ManyVarTargetOI != 0 {
		name, err := s.lookupNameByOI(ctx, "E_VARIABLE", item.ManyVarTargetOI)
		if err != nil {
			return err
		}
		item.ManyVarName = name
	}
	return nil
}

func (s Store) enrichComponentRefLibraryComponent(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	libraryComponentOI := parseInt(item.LibraryCompOI)
	if libraryComponentOI == 0 {
		return nil
	}
	if name, ok := lookups.libraryComponentNames[libraryComponentOI]; ok {
		item.LibraryCompName = name
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "LIBRARYCOMPONENT", libraryComponentOI)
	if err != nil {
		return err
	}
	lookups.libraryComponentNames[libraryComponentOI] = name
	item.LibraryCompName = name
	return nil
}

func (s Store) enrichComponentRefMessage(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	messageOI := parseInt(item.ManyMessageOI)
	if messageOI == 0 {
		return nil
	}
	if name, ok := lookups.messageNames[messageOI]; ok {
		item.ManyMessageName = name
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "MESSAGE", messageOI)
	if err != nil {
		return err
	}
	lookups.messageNames[messageOI] = name
	item.ManyMessageName = name
	return nil
}

func (s Store) enrichComponentRefDesignLayer(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	designLayerOI := parseInt(item.DesignLayerOI)
	if designLayerOI == 0 {
		return nil
	}
	if name, ok := lookups.designLayerNames[designLayerOI]; ok {
		item.DesignLayerName = name
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "DESIGN_LAYER", designLayerOI)
	if err != nil {
		return err
	}
	lookups.designLayerNames[designLayerOI] = name
	item.DesignLayerName = name
	return nil
}

func (s Store) enrichComponentRefNamedFlow(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	namedFlowOI := parseInt(item.NamedFlowOI)
	if namedFlowOI == 0 {
		return nil
	}
	if name, ok := lookups.namedFlowNames[namedFlowOI]; ok {
		item.NamedFlowName = name
		item.NamedFlowResolved = true
		return nil
	}
	name, err := s.lookupNameByOI(ctx, "NAMED_FLOW", namedFlowOI)
	if err != nil {
		return err
	}
	lookups.namedFlowNames[namedFlowOI] = name
	item.NamedFlowName = name
	if strings.TrimSpace(name) != "" {
		item.NamedFlowResolved = true
	}
	return nil
}

func (s Store) enrichComponentRefField(ctx context.Context, item *ComponentRef, lookups *componentRefEnrichment) error {
	fieldOI := parseInt(item.ManyFieldOI)
	if fieldOI == 0 {
		return nil
	}
	if name, ok := lookups.fieldNames[fieldOI]; ok {
		item.ManyFieldKind = "field"
		item.ManyFieldName = name
		item.ManyFieldResolved = true
		return nil
	}
	field, err := s.lookupObjectRef(ctx, "field", "FORM_FIELD", "field_ref", fieldOI)
	if err != nil {
		return err
	}
	if field.OI != 0 {
		name := field.Name
		if strings.TrimSpace(name) == "" {
			name = "anonymous-field"
		}
		lookups.fieldNames[fieldOI] = name
		item.ManyFieldKind = "field"
		item.ManyFieldName = name
		item.ManyFieldResolved = true
	}
	return nil
}

// componentUsesByRef reads the components that point at an object through one
// of COMPONENT's reference columns, at every owner version the selected mode
// admits.
//
// bound caps the rows one read returns: describe passes componentUseBound and
// publishes the truncated flag it gets back, and object where-used passes zero
// to read every row. Truncation is decided on the rows the statement returned,
// before the owner resolution drops any, so it reports what the read cut rather
// than what the caller ended up publishing.
//
// The status filter is a predicate rather than a pass over the returned rows
// because a bound is applied in the statement: filtering afterwards lets owners
// the mode excludes consume the bound and pushes admissible uses out of the
// answer.
func (s Store) componentUsesByRef(ctx context.Context, refColumn string, refOI int64, mode string, bound int) ([]ComponentUse, bool, error) {
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !exists {
		return nil, false, err
	}
	hasColumn, err := s.tableHasColumn(ctx, "COMPONENT", refColumn)
	if err != nil || !hasColumn {
		return nil, false, err
	}
	// A component holds a rule of its own in RULE_OI. Every component list pointer
	// (MANYVAR_OI, MANYRULE_OI, MANYFUNC_OI, MANYFIELD_OI, MANYHYPER_OI) holds the OI
	// of a COMPONENT_X_* list instead, so no reverse read matches one against an
	// object OI: componentUsesByRelation reads the list rows that name the object.
	if refColumn == "RULE_OI" {
		return s.sourceComponentUses(ctx, refOI, refColumn, false, mode, true, bound)
	}
	if refColumn == "LANGUAGE_OI" {
		return s.languageComponentUses(ctx, refOI, mode, bound)
	}
	return s.remainingComponentUses(ctx, rowstore.ComponentUsesRequest{Column: refColumn, ReferenceOI: refOI, Limit: componentUseReadLimit(bound)}, componentKindForRefColumn(refColumn), refColumn, mode, bound)
}

// componentUseBound is the published bound on one describe "used by" component
// list. It is a presentation bound, not a repository fact: describe answers one
// object and says when its list is partial, while object where-used reads every
// row because an impact answer has to count users beyond the bound. Every reverse
// read on the where-used path takes its cap from its caller; the row cap left in
// the repository sits on a describe or content-tree answer only - the support
// header lookup (designmodel ReferencingObjects) - because that publishes a
// bounded "used by" list rather than an impact closure. A support object's own
// reference lists (Store supportObjectReferences) read every row they store:
// there the list is the answer.
const componentUseBound = 50

// componentUseReadLimit is the row cap one reverse component read asks its
// adapter for: the published bound plus one probing row, or no cap for a caller
// that must not miss a row.
func componentUseReadLimit(bound int) int {
	if bound <= 0 {
		return 0
	}
	return bound + 1
}

// readWithinComponentUseBound reports that the read returned more rows than the
// bound and keeps the first bound of them. A non-positive bound never reports a
// bound and keeps every row.
func readWithinComponentUseBound[T any](rows []T, bound int) ([]T, bool) {
	if bound <= 0 || len(rows) <= bound {
		return rows, false
	}
	return rows[:bound], true
}

// addComponentUses adds one bounded component-use read to a describe answer.
// One "used by" list can come from several reads - a rule is named by two
// columns and a content relation - so the bound report is kept if any of them
// reached its bound: the list is partial when a single read was cut.
func (d *LibraryObject) addComponentUses(uses []ComponentUse, truncated bool) {
	d.UsedBy = append(d.UsedBy, uses...)
	d.UsedByTruncated = d.UsedByTruncated || truncated
}

// describeComponentUseFamily reads one component-use family for a describe answer
// and returns both lists that answer publishes: the bounded detail rows and every use
// of the family for the used-by owner list.
//
// The bound decides more than how many rows come back. A bounded read projects
// has_content and content_bytes, which the detail rows publish and the walk carries
// neither, so the detail list keeps coming from the bounded read and keeps those
// fields. The unbounded read carries neither and is taken only when the bounded read
// reports a cut, so an object used by no more than componentUseBound components answers
// both lists from one statement, and a wider object pays one extra projection-free read
// for the owners its detail list cannot name.
func describeComponentUseFamily(read func(bound int) ([]ComponentUse, bool, error)) ([]ComponentUse, bool, []ComponentUse, error) {
	detail, truncated, err := read(componentUseBound)
	if err != nil {
		return nil, false, nil, err
	}
	if !truncated {
		return detail, false, detail, nil
	}
	owners, _, err := read(0)
	if err != nil {
		return nil, false, nil, err
	}
	return detail, truncated, owners, nil
}

// describeComponentUseRead is one complete component-use read waiting to join a
// describe used-by answer: every use the read returned, at every owner version the
// selected mode admits, and the role word `object where-used` publishes that family
// under.
type describeComponentUseRead struct {
	uses []ComponentUse
	role string
}

// componentUseOwnerUses turns one complete component-use read into candidates of a
// describe used-by answer: every use whose owner version is the one the mode
// publishes, once per owner table and number. The key carries the table because
// MESSAGE, LIBRARYCOMPONENT and PAGETEMPLATE issue object numbers independently,
// so an owner's table is part of its identity, and an owner whose table number has
// no reverse walk names no object describe can print.
//
// A candidate names its owner's own table, so the shared resolver classes a MESSAGE
// owner from the page type that row stores and a library component or page template
// from its table, which is how the same owner is named for a column or relation use.
func (s Store) componentUseOwnerUses(ctx context.Context, uses []ComponentUse, role string) ([]supportObjectOwnerUse, error) {
	selected, err := s.selectedComponentUses(ctx, uses)
	if err != nil {
		return nil, err
	}
	domain, _ := designmodel.RelationOwnerDomainForTable("COMPONENT")
	tables := domain.Tables()
	result := make([]supportObjectOwnerUse, 0, len(selected))
	for _, use := range selected {
		table := tables[strings.TrimSpace(use.OwnerTN)]
		if table == "" {
			continue
		}
		result = append(result, supportObjectOwnerUse{
			use:     SupportObjectUse{Kind: componentOwnerKind(use.OwnerTN), Table: table, Role: role},
			ownerOI: use.OwnerOI,
		})
	}
	return result, nil
}

// componentUsesOfRunHolders restates the components that hold a variable run as the
// component uses the shared owner readers name. COMPONENT_X_VAR records the list that
// holds the run and its position there, but no owner table and no owner version, so
// the holder comes from the COMPONENT row whose MANYVAR_OI names that list, and
// describe and `object where-used` both take the owner from that row.
func componentUsesOfRunHolders(holders []VariableComponentUse) []ComponentUse {
	uses := make([]ComponentUse, 0, len(holders))
	for _, holder := range holders {
		uses = append(uses, ComponentUse{
			OwnerTN: holder.OwnerTN, OwnerOI: holder.OwnerOI, OwnerVersion: holder.OwnerVersion,
			OwnerName: holder.OwnerName, Seq: holder.Seq,
		})
	}
	return uses
}

// addLayoutFrameUses is addComponentUses for the page-frame array, which is
// bounded the same way and reported the same way.
func (d *LibraryObject) addLayoutFrameUses(uses []LayoutFrameUse, truncated bool) {
	d.UsedByFrames = append(d.UsedByFrames, uses...)
	d.UsedByFramesTruncated = d.UsedByFramesTruncated || truncated
}

// resolveComponentUses names the language and the owner of every use in one
// batch each, after the cursor that produced them is closed.
func (s Store) resolveComponentUses(ctx context.Context, items []ComponentUse, mode string) ([]ComponentUse, error) {
	if len(items) == 0 {
		return nil, nil
	}
	languageOIs := make([]int64, 0, len(items))
	owners := make([]relationOwner, 0, len(items))
	for _, item := range items {
		languageOIs = append(languageOIs, parseInt(item.LanguageOI))
		owners = append(owners, relationOwner{TN: item.OwnerTN, OI: item.OwnerOI, Version: item.OwnerVersion})
	}
	if err := s.prefetchObjectRefs(ctx, "language", "E_LANGUAGE", languageOIs); err != nil {
		return nil, err
	}
	// The query has already excluded the owners the mode rejects; resolving
	// with the same mode keeps one statement of the rule rather than two that
	// have to be kept in step.
	resolved, excluded, err := s.relationOwnerRefs(ctx, owners, componentOwnerTables, mode)
	if err != nil {
		return nil, err
	}
	selected := make([]ComponentUse, 0, len(items))
	for i := range items {
		key := relationOwnerKey(owners[i])
		if excluded[key] {
			continue
		}
		if language := parseInt(items[i].LanguageOI); language != 0 {
			name, err := s.lookupNameByOI(ctx, "E_LANGUAGE", language)
			if err != nil {
				return nil, err
			}
			items[i].LanguageName = name
		}
		ref := resolved[key]
		items[i].OwnerName = ref.Name
		if ref.Version != 0 {
			items[i].OwnerVersion = ref.Version
		}
		selected = append(selected, items[i])
	}
	if len(selected) == 0 {
		return nil, nil
	}
	return selected, nil
}

// componentUsesByRelation is componentUsesByRef for the relations that name a
// component rather than a column, and picks the newest owner version the
// selected mode admits rather than the newest of any status.
//
// The relation carries no OWNER_VERSION of its own - the component that holds a
// COMPONENT_X_RULE row is the one whose MANYRULE_OI names the row's list, and
// neither side records a version - so the version comes from
// max(c.OWNER_VERSION) over the component rows that hold the list. Filtering
// those rows before the max is what makes that "the newest admissible version"
// rather than "the newest version, then judged": an owner version whose component
// does not name the list cannot answer, even when it is the newest version there.
func (s Store) componentUsesByRelation(ctx context.Context, relationTable, targetColumn, componentKind string, refOI int64, mode string, bound int) ([]ComponentUse, bool, error) {
	componentExists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !componentExists {
		return nil, false, err
	}
	relationExists, err := s.tableExists(ctx, relationTable)
	if err != nil || !relationExists {
		return nil, false, err
	}
	hasColumn, err := s.tableHasColumn(ctx, relationTable, targetColumn)
	if err != nil || !hasColumn {
		return nil, false, err
	}
	if relationTable == "COMPONENT_X_FUNC" && targetColumn == "FUNCTION_OI" {
		return s.functionComponentUses(ctx, refOI, true, mode, bound)
	}
	if relationTable == "COMPONENT_X_RULE" && targetColumn == "RULE_OI" {
		return s.sourceComponentUses(ctx, refOI, targetColumn, true, mode, true, bound)
	}
	return s.remainingComponentUses(ctx, rowstore.ComponentUsesRequest{RelationTable: relationTable, TargetColumn: targetColumn, ReferenceOI: refOI, Limit: componentUseReadLimit(bound)}, componentKind, relationTable+"."+targetColumn, mode, bound)
}

func (s Store) remainingComponentUses(ctx context.Context, request rowstore.ComponentUsesRequest, kind, column, mode string, bound int) ([]ComponentUse, bool, error) {
	owners, err := s.componentUsageOwnerTables(ctx, mode)
	if err != nil {
		return nil, false, err
	}
	request.OwnerTables, request.Approved = owners, mode == "approved"
	// A bounded read is a describe list, which publishes has_content and
	// content_bytes of every use; an unbounded one is a walk, which publishes
	// neither and reads no payload.
	request.Content = bound > 0
	facts, _, err := s.readModel.ComponentUses(ctx, request)
	if err != nil {
		return nil, false, err
	}
	facts, truncated := readWithinComponentUseBound(facts, bound)
	rows := make([]sourceComponentUseRow, len(facts))
	for i := range facts {
		rows[i] = facts[i]
	}
	uses, err := s.componentUsesFromRows(ctx, rows, nil, request.RelationTable != "", kind, column, mode)
	if err != nil {
		return nil, false, err
	}
	return uses, truncated, nil
}

func componentKindForRefColumn(refColumn string) string {
	switch strings.ToUpper(strings.TrimSpace(refColumn)) {
	case "LIBCOMP_OI":
		return "library_component_ref"
	case "MANYMESSAGE_OI":
		return "message_ref"
	case "MANYFIELD_OI":
		return "field_ref"
	case "MANYFUNC_OI":
		return "function_ref"
	case "MANYVAR_OI":
		return "variable_use"
	case "MANYRULE_OI":
		return "usage_rule_ref"
	case "RULE_OI":
		return "rule_ref"
	case "DESIGNLAYER_OI":
		return "design_layer_ref"
	case "NAMEDFLOW_OI":
		return "named_flow_ref"
	case "MANYHYPER_OI":
		return "hyperlink_anchor_ref"
	case "MANYIROLE_OI":
		return "internal_role_ref"
	default:
		return ""
	}
}

// layoutFrameUsesByRef reads the page frames that point at an object, at every
// owner version the selected mode admits. Its caller's cap reaches the read the
// way the component reads' does, so the filter is a predicate for the same reason.
func (s Store) layoutFrameUsesByRef(ctx context.Context, refColumn, role string, refOI int64, mode string, bound int) ([]LayoutFrameUse, bool, error) {
	exists, err := s.tableExists(ctx, "PAGEFRAME")
	if err != nil || !exists {
		return nil, false, err
	}
	hasColumn, err := s.tableHasColumn(ctx, "PAGEFRAME", refColumn)
	if err != nil || !hasColumn {
		return nil, false, err
	}
	hasPaperTypeColumn, err := s.tableHasColumn(ctx, "PAGEFRAME", "PAPERTYPE_OI")
	if err != nil {
		return nil, false, err
	}
	return s.paperLanguageFrameUses(ctx, refColumn, role, refOI, hasPaperTypeColumn, mode, bound)
}

// layoutFrameUseNamedRefs is the set of names a page-frame use carries, each read
// from its own table and each resolved for the whole batch at once.
var layoutFrameUseNamedRefs = []struct {
	kind  string
	table string
	oi    func(*LayoutFrameUse) string
	name  func(*LayoutFrameUse) *string
}{
	{"language", "E_LANGUAGE", func(i *LayoutFrameUse) string { return i.LanguageOI }, func(i *LayoutFrameUse) *string { return &i.LanguageName }},
	{"template", "E_TEMPLATE", func(i *LayoutFrameUse) string { return i.TemplateOI }, func(i *LayoutFrameUse) *string { return &i.TemplateName }},
	{"message_type", "MESSAGETYPE", func(i *LayoutFrameUse) string { return i.MessageTypeOI }, func(i *LayoutFrameUse) *string { return &i.MessageTypeName }},
	{"named_flow", "NAMED_FLOW", func(i *LayoutFrameUse) string { return i.NamedFlowOI }, func(i *LayoutFrameUse) *string { return &i.NamedFlowName }},
	{"paper_type", "E_PAPERTYPE", func(i *LayoutFrameUse) string { return i.PaperTypeOI }, func(i *LayoutFrameUse) *string { return &i.PaperTypeName }},
}

func (s Store) resolveLayoutFrameUses(ctx context.Context, items []LayoutFrameUse, mode string) ([]LayoutFrameUse, error) {
	if len(items) == 0 {
		return nil, nil
	}
	for _, ref := range layoutFrameUseNamedRefs {
		ois := make([]int64, 0, len(items))
		for i := range items {
			ois = append(ois, parseInt(ref.oi(&items[i])))
		}
		if err := s.prefetchObjectRefs(ctx, ref.kind, ref.table, ois); err != nil {
			return nil, err
		}
		for i := range items {
			oi := parseInt(ref.oi(&items[i]))
			if oi == 0 {
				continue
			}
			// The name is best effort here: a frame
			// that points at a table this repository does not carry still has
			// every other field it reports.
			*ref.name(&items[i]), _ = s.lookupNameByOI(ctx, ref.table, oi)
		}
	}
	owners := make([]relationOwner, 0, len(items))
	for _, item := range items {
		owners = append(owners, relationOwner{TN: item.OwnerTN, OI: item.OwnerOI, Version: item.OwnerVersion})
	}
	// The query has already excluded the owners the mode rejects; resolving
	// with the same mode keeps one statement of the rule rather than two that
	// have to be kept in step.
	resolved, excluded, err := s.relationOwnerRefs(ctx, owners, componentOwnerTables, mode)
	if err != nil {
		return nil, err
	}
	selected := make([]LayoutFrameUse, 0, len(items))
	for i := range items {
		key := relationOwnerKey(owners[i])
		if excluded[key] {
			continue
		}
		ref := resolved[key]
		items[i].OwnerName = ref.Name
		if ref.Version != 0 {
			items[i].OwnerVersion = ref.Version
		}
		selected = append(selected, items[i])
	}
	if len(selected) == 0 {
		return nil, nil
	}
	return selected, nil
}

// componentOwnerDomain is the owner identity set of the COMPONENT table. The
// catalog is compiled in, so the answer cannot change, and a walk over a level of
// rules asks it once per component use.
var componentOwnerDomain = func() designmodel.RelationOwnerDomain {
	domain, _ := designmodel.RelationOwnerDomainForTable("COMPONENT")
	return domain
}()

func componentOwnerKind(ownerTN string) string {
	return componentOwnerDomain.Kind(ownerTN)
}

func (s Store) latestComponentOwnerVersion(ctx context.Context, ownerOI int64, ownerTN string) (int64, error) {
	cacheKey := componentOwnerCacheKey(ownerOI, ownerTN)
	if s.cache != nil {
		if s.cache.latestComponentVersions == nil {
			s.cache.latestComponentVersions = map[string]int64{}
		} else if cached, ok := s.cache.latestComponentVersions[cacheKey]; ok {
			return cached, nil
		}
	}
	version, err := s.readModel.CurrentComponentOwnerVersion(ctx, ownerOI, ownerTN)
	if err == nil && s.cache != nil {
		s.cache.latestComponentVersions[cacheKey] = version
	}
	return version, err
}

func componentOwnerCacheKey(ownerOI int64, ownerTN string) string {
	return fmt.Sprintf("%s:%d", ownerTN, ownerOI)
}

func componentOwnerVersionCacheKey(ownerOI, ownerVersion int64, ownerTN string) string {
	return fmt.Sprintf("%s:%d:%d", ownerTN, ownerOI, ownerVersion)
}

func cloneComponentRefs(refs []ComponentRef) []ComponentRef {
	if len(refs) == 0 {
		return nil
	}
	result := make([]ComponentRef, len(refs))
	copy(result, refs)
	return result
}

func componentRefsFromRows(rows []designmodel.ComponentScalarRow) []ComponentRef {
	var items []ComponentRef
	for _, row := range rows {
		item := ComponentRef{ParagraphOI: parseInt(row.Text("OWNER_OI")), Version: parseInt(row.Text("OWNER_VERSION")), Seq: parseInt(row.Text("SEQ_NUM"))}
		item.OwnerOI = item.ParagraphOI
		item.OwnerVersion = item.Version
		item.OwnerTN = row.Text("OWNER_TN")
		item.OwnerKind = componentOwnerKind(item.OwnerTN)
		item.LanguageOI = row.Text("LANGUAGE_OI")
		item.ComponentType = row.Text("COMPTYPE")
		item.ComponentTypeLabel = componentTypeLabel(item.ComponentType)
		item.DXFElement = componentDXFElement(item.ComponentType)
		item.DXFReference = componentDXFReference(item.ComponentType)
		item.StartOnly = truthyDBValue(row.Text("STARTONLY"))
		item.RuleOI = row.Text("RULE_OI")
		item.ManyVarOI = row.Text("MANYVAR_OI")
		item.ManyRuleOI = row.Text("MANYRULE_OI")
		item.LibraryCompOI = row.Text("LIBCOMP_OI")
		item.ManyMessageOI = row.Text("MANYMESSAGE_OI")
		item.DesignLayerOI = row.Text("DESIGNLAYER_OI")
		item.NamedFlowOI = row.Text("NAMEDFLOW_OI")
		item.ManyFuncOI = row.Text("MANYFUNC_OI")
		item.ManyFieldOI = row.Text("MANYFIELD_OI")
		item.ManyHyperOI = row.Text("MANYHYPER_OI")
		item.ManyIRoleOI = row.Text("MANYIROLE_OI")
		item.HasContent = parseInt(row.Text("CONTENT_PRESENT")) == 1
		item.ContentBytes = parseInt(row.Text("CONTENT_BYTES"))
		item.ComponentKind = componentKind(item)
		item.Structure = componentStructure(item)
		items = append(items, item)
	}
	return items
}

func componentTypeLabel(code string) string {
	switch strings.TrimSpace(code) {
	case "2":
		return "text"
	case "5":
		return "block"
	case "6":
		return "inline"
	case "8":
		return "table"
	case "12":
		return "image"
	case "13":
		return "button"
	case "14":
		return "text-frame"
	case "15":
		return "variable-use"
	case "19":
		return "library-component-ref"
	case "37":
		return "table-column"
	case "38":
		return "table-row"
	case "39":
		return "table-cell"
	case "40":
		return "text-rule"
	case "43":
		return "logical-cell"
	default:
		return ""
	}
}

func componentStructure(ref ComponentRef) *ComponentStructure {
	kind := componentStructureKind(ref.ComponentType)
	if kind == "" {
		return nil
	}
	return &ComponentStructure{
		Kind:               kind,
		OwnerTN:            ref.OwnerTN,
		OwnerKind:          ref.OwnerKind,
		OwnerOI:            ref.OwnerOI,
		OwnerVersion:       ref.OwnerVersion,
		ParagraphOI:        ref.ParagraphOI,
		Seq:                ref.Seq,
		LanguageOI:         ref.LanguageOI,
		LanguageName:       ref.LanguageName,
		HasContent:         ref.HasContent,
		ContentBytes:       ref.ContentBytes,
		ComponentType:      ref.ComponentType,
		ComponentTypeLabel: ref.ComponentTypeLabel,
		DXFElement:         ref.DXFElement,
		DXFReference:       ref.DXFReference,
	}
}

func componentDXFElement(componentType string) string {
	switch strings.TrimSpace(componentType) {
	case "5":
		return "block"
	case "6":
		return "inline"
	case "8":
		return "table"
	case "12":
		return "image"
	case "13":
		return "button"
	case "14":
		return "text-frame"
	case "15":
		return "variable-use"
	case "19":
		return "library-component-ref"
	case "37":
		return "table-column"
	case "38":
		return "table-row"
	case "39":
		return "table-cell"
	case "40":
		return "text-rule"
	case "43":
		return "logical-cell"
	default:
		return ""
	}
}

func componentDXFReference(componentType string) string {
	return componentDXFElement(componentType)
}

func componentIdentityForContext(contentContext componentContentContext, componentType string) (label, element, reference string, ok bool) {
	code := strings.TrimSpace(componentType)
	switch contentContext {
	case componentContentContextParagraph:
		switch code {
		case "5":
			return "table", "table", "table", true
		case "6":
			return "image", "image", "image", true
		}
	case componentContentContextPage:
		switch code {
		case "2":
			return "shape", "shape", "shape", true
		case "5":
			return "table", "table", "table", true
		case "6":
			return "image", "image", "image", true
		case "8":
			return "text-frame", "text-frame", "text-frame", true
		case "13":
			return "barcode-use", "barcode-use", "barcode-use", true
		case "14":
			return "text", "text", "text", true
		case "19":
			return "library-component-ref", "library-component-ref", "library-component-ref", true
		case "37":
			return "component-group", "component-group", "component-group", true
		case "38":
			return "radio-button", "button", "button", true
		case "43":
			return "container", "container", "container", true
		}
	case componentContentContextLibraryComponent:
		switch code {
		case "5":
			return "table", "table", "table", true
		case "6":
			return "image", "image", "image", true
		case "13":
			return "barcode-use", "barcode-use", "barcode-use", true
		case "14":
			return "text", "text", "text", true
		case "19":
			return "library-component-ref", "library-component-ref", "library-component-ref", true
		case "37":
			return "component-group", "component-group", "component-group", true
		case "38":
			return "radio-button", "button", "button", true
		}
	}
	return "", "", "", false
}

func componentStructureKind(componentType string) string {
	switch strings.TrimSpace(componentType) {
	case "8":
		return "table"
	case "37":
		return "table_column"
	case "38":
		return "table_row"
	case "39":
		return "table_cell"
	case "43":
		return "logical_cell"
	default:
		return ""
	}
}

func componentKind(ref ComponentRef) string {
	switch {
	case strings.TrimSpace(ref.LibraryCompOI) != "":
		return "library_component_ref"
	case strings.TrimSpace(ref.ManyMessageOI) != "":
		return "message_ref"
	case strings.TrimSpace(ref.ManyFieldOI) != "":
		return "field_ref"
	case strings.TrimSpace(ref.ManyFuncOI) != "":
		return "function_ref"
	case strings.TrimSpace(ref.ManyVarOI) != "":
		return "variable_use"
	case strings.TrimSpace(ref.ManyRuleOI) != "":
		return "usage_rule_ref"
	case strings.TrimSpace(ref.RuleOI) != "":
		return "rule_ref"
	case strings.TrimSpace(ref.DesignLayerOI) != "":
		return "design_layer_ref"
	case strings.TrimSpace(ref.NamedFlowOI) != "":
		return "named_flow_ref"
	case strings.TrimSpace(ref.ManyHyperOI) != "":
		return "hyperlink_anchor_ref"
	case strings.TrimSpace(ref.ManyIRoleOI) != "":
		return "internal_role_ref"
	case ref.HasContent:
		return "content"
	default:
		return ""
	}
}
