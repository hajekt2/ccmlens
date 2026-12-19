package exstream

import (
	"context"
	"fmt"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"sort"
	"strconv"
	"strings"
)

func (s Store) contentComponents(ctx context.Context, refs []ComponentRef, paragraphOI int64, depth, maxDepth int, seen map[string]bool) ([]ContentComponent, error) {
	var result []ContentComponent
	if err := s.prefetchComponentFindings(ctx, refs, paragraphOI); err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if paragraphOI != 0 && ref.ParagraphOI != paragraphOI {
			continue
		}
		item := ContentComponent{
			ComponentRef: ref,
			Depth:        depth,
		}
		findings, err := s.componentFindings(ctx, []ComponentRef{ref})
		if err != nil {
			return result, err
		}
		item.Refs = findings
		if depth < maxDepth {
			children, err := s.childContentComponents(ctx, ref, depth+1, maxDepth, seen)
			if err != nil {
				return result, err
			}
			item.Children = children
		}
		result = append(result, item)
	}
	return result, nil
}

func (s Store) childContentComponents(ctx context.Context, ref ComponentRef, depth, maxDepth int, seen map[string]bool) ([]ContentComponent, error) {
	var result []ContentComponent
	for _, target := range []struct {
		oi      int64
		ownerTN string
	}{
		{parseInt(ref.LibraryCompOI), "87"},
		{parseInt(ref.ManyMessageOI), "21"},
	} {
		if target.oi == 0 {
			continue
		}
		key := fmt.Sprintf("%s:%d:%d", target.ownerTN, target.oi, depth)
		if seen[key] {
			continue
		}
		seen[key] = true
		children, err := s.componentRefsForOwner(ctx, target.oi, target.ownerTN)
		if err != nil {
			return result, err
		}
		items, err := s.contentComponents(ctx, children, 0, depth, maxDepth, seen)
		if err != nil {
			return result, err
		}
		result = append(result, items...)
	}
	return result, nil
}

type contentTreeUniqueRefs struct {
	variables        map[int64]bool
	rules            map[int64]bool
	functions        map[int64]bool
	libraries        map[int64]bool
	messages         map[int64]bool
	fields           map[int64]bool
	hyperlinkAnchors map[int64]bool
	internalRoles    map[int64]bool
	designLayers     map[int64]bool
	languages        map[int64]bool
	paperTypes       map[int64]bool
	styleSheets      map[int64]bool
	pageTemplates    map[int64]bool
	templates        map[int64]bool
	messageTypes     map[int64]bool
	namedFlows       map[int64]bool
}

func newContentTreeUniqueRefs() *contentTreeUniqueRefs {
	return &contentTreeUniqueRefs{
		variables:        map[int64]bool{},
		rules:            map[int64]bool{},
		functions:        map[int64]bool{},
		libraries:        map[int64]bool{},
		messages:         map[int64]bool{},
		fields:           map[int64]bool{},
		hyperlinkAnchors: map[int64]bool{},
		internalRoles:    map[int64]bool{},
		designLayers:     map[int64]bool{},
		languages:        map[int64]bool{},
		paperTypes:       map[int64]bool{},
		styleSheets:      map[int64]bool{},
		pageTemplates:    map[int64]bool{},
		templates:        map[int64]bool{},
		messageTypes:     map[int64]bool{},
		namedFlows:       map[int64]bool{},
	}
}

func (r *contentTreeUniqueRefs) add(ref ComponentFinding) {
	if ref.OI == 0 {
		return
	}
	switch ref.Kind {
	case "variable":
		r.variables[ref.OI] = true
	case "rule":
		r.rules[ref.OI] = true
	case "function":
		r.functions[ref.OI] = true
	case "library_component":
		r.libraries[ref.OI] = true
	case "message":
		r.messages[ref.OI] = true
	case "field":
		r.fields[ref.OI] = true
	case "hyperlink_anchor":
		r.hyperlinkAnchors[ref.OI] = true
	case "internal_role":
		r.internalRoles[ref.OI] = true
	case "design_layer":
		r.designLayers[ref.OI] = true
	case "language":
		r.languages[ref.OI] = true
	case "paper_type":
		r.paperTypes[ref.OI] = true
	case "style_sheet":
		r.styleSheets[ref.OI] = true
	case "page_template":
		r.pageTemplates[ref.OI] = true
	case "template":
		r.templates[ref.OI] = true
	case "message_type":
		r.messageTypes[ref.OI] = true
	case "named_flow":
		r.namedFlows[ref.OI] = true
	}
}

func (r *contentTreeUniqueRefs) apply(summary *ContentTreeSummary) {
	summary.UniqueVariables = len(r.variables)
	summary.UniqueRules = len(r.rules)
	summary.UniqueFunctions = len(r.functions)
	summary.UniqueLibraries = len(r.libraries)
	summary.UniqueMessages = len(r.messages)
	summary.UniqueFields = len(r.fields)
	summary.UniqueHyperlinkAnchors = len(r.hyperlinkAnchors)
	summary.UniqueInternalRoles = len(r.internalRoles)
	summary.UniqueDesignLayers = len(r.designLayers)
	summary.UniqueLanguages = len(r.languages)
	summary.UniquePaperTypes = len(r.paperTypes)
	summary.UniqueStyleSheets = len(r.styleSheets)
	summary.UniquePageTemplates = len(r.pageTemplates)
	summary.UniqueMessageTemplates = len(r.templates)
	summary.UniqueMessageTypes = len(r.messageTypes)
	summary.UniqueNamedFlows = len(r.namedFlows)
}

func (r *contentTreeUniqueRefs) variableOIs() []int64 {
	return sortedMapKeys(r.variables)
}

func (r *contentTreeUniqueRefs) ruleOIs() []int64 {
	return sortedMapKeys(r.rules)
}

func (r *contentTreeUniqueRefs) functionOIs() []int64 {
	return sortedMapKeys(r.functions)
}

func (r *contentTreeUniqueRefs) libraryOIs() []int64 {
	return sortedMapKeys(r.libraries)
}

func (r *contentTreeUniqueRefs) messageOIs() []int64 {
	return sortedMapKeys(r.messages)
}

func (r *contentTreeUniqueRefs) fieldOIs() []int64 {
	return sortedMapKeys(r.fields)
}

func (r *contentTreeUniqueRefs) hyperlinkAnchorOIs() []int64 {
	return sortedMapKeys(r.hyperlinkAnchors)
}

func (r *contentTreeUniqueRefs) internalRoleOIs() []int64 {
	return sortedMapKeys(r.internalRoles)
}

func (r *contentTreeUniqueRefs) designLayerOIs() []int64 {
	return sortedMapKeys(r.designLayers)
}

func (r *contentTreeUniqueRefs) languageOIs() []int64 {
	return sortedMapKeys(r.languages)
}

func (r *contentTreeUniqueRefs) paperTypeOIs() []int64 {
	return sortedMapKeys(r.paperTypes)
}

func (r *contentTreeUniqueRefs) styleSheetOIs() []int64 {
	return sortedMapKeys(r.styleSheets)
}

func (r *contentTreeUniqueRefs) pageTemplateOIs() []int64 {
	return sortedMapKeys(r.pageTemplates)
}

func (r *contentTreeUniqueRefs) templateOIs() []int64 {
	return sortedMapKeys(r.templates)
}

func (r *contentTreeUniqueRefs) messageTypeOIs() []int64 {
	return sortedMapKeys(r.messageTypes)
}

func (r *contentTreeUniqueRefs) namedFlowOIs() []int64 {
	return sortedMapKeys(r.namedFlows)
}

func sortedMapKeys(values map[int64]bool) []int64 {
	result := make([]int64, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i] < result[j]
	})
	return result
}

func addPageSupportRefs(uniqueRefs *contentTreeUniqueRefs, page DocumentPage) {
	if uniqueRefs == nil {
		return
	}
	addStringRef(uniqueRefs, "page_template", page.PageTemplateOI)
	addStringRef(uniqueRefs, "template", page.TemplateOI)
	addStringRef(uniqueRefs, "paper_type", page.PaperTypeOI)
	addStringRef(uniqueRefs, "style_sheet", page.StyleSheetOI)
	addStringRef(uniqueRefs, "rule", page.RuleOI)
	addStringRef(uniqueRefs, "message", page.FlowToPageOI)
	addStringRef(uniqueRefs, "variable", page.PaperTypeVariableOI)
	addStringRef(uniqueRefs, "variable", page.IDVariableOI)
	addStringRef(uniqueRefs, "variable", page.AccessibilityLanguageVariableOI)
	addStringRef(uniqueRefs, "function", page.InitFunctionOI)
	addStringRef(uniqueRefs, "function", page.ValidateFunctionOI)
	for _, frame := range page.Frames {
		addIntRef(uniqueRefs, "language", frame.LanguageOI)
		addStringRef(uniqueRefs, "message_type", frame.MessageTypeOI)
		addStringRef(uniqueRefs, "paper_type", frame.PaperTypeOI)
		addStringRef(uniqueRefs, "template", frame.TemplateOI)
		addStringRef(uniqueRefs, "named_flow", frame.NamedFlowOI)
	}
	for _, component := range page.Components {
		addComponentSupportRefs(uniqueRefs, component)
	}
}

func addSectionSupportRefs(uniqueRefs *contentTreeUniqueRefs, section DocumentSection) {
	if uniqueRefs == nil {
		return
	}
	addStringRef(uniqueRefs, "rule", section.RuleOI)
	addStringRef(uniqueRefs, "message", section.DesignPageOI)
	addStringRef(uniqueRefs, "message_type", section.MessageTypeOI)
	addStringRef(uniqueRefs, "named_flow", section.NamedFlowOI)
	for _, paragraph := range section.Paragraphs {
		addStringRef(uniqueRefs, "rule", paragraph.RuleOI)
		addStringRef(uniqueRefs, "message", paragraph.FlowToPageOI)
		addStringRef(uniqueRefs, "message_type", paragraph.MessageTypeOI)
		addStringRef(uniqueRefs, "page_template", paragraph.PageTemplateOI)
		addStringRef(uniqueRefs, "template", paragraph.TemplateOI)
		addStringRef(uniqueRefs, "paper_type", paragraph.PaperTypeOI)
		addStringRef(uniqueRefs, "style_sheet", paragraph.StyleSheetOI)
		addStringRef(uniqueRefs, "variable", paragraph.HyperlinkVarOI)
		addStringRef(uniqueRefs, "variable", paragraph.PaperTypeVariableOI)
		addStringRef(uniqueRefs, "variable", paragraph.IDVariableOI)
		addStringRef(uniqueRefs, "variable", paragraph.AccessibilityLanguageVariableOI)
		addStringRef(uniqueRefs, "function", paragraph.InitFunctionOI)
		addStringRef(uniqueRefs, "function", paragraph.ValidateFunctionOI)
	}
}

func addComponentSupportRefs(uniqueRefs *contentTreeUniqueRefs, component ContentComponent) {
	addStringRef(uniqueRefs, "language", component.LanguageOI)
	addStringRef(uniqueRefs, "named_flow", component.NamedFlowOI)
	for _, child := range component.Children {
		addComponentSupportRefs(uniqueRefs, child)
	}
}

func addStringRef(uniqueRefs *contentTreeUniqueRefs, kind, value string) {
	if uniqueRefs == nil {
		return
	}
	oi := parseInt(value)
	addIntRef(uniqueRefs, kind, oi)
}

func addIntRef(uniqueRefs *contentTreeUniqueRefs, kind string, oi int64) {
	if uniqueRefs == nil {
		return
	}
	if oi == 0 {
		return
	}
	uniqueRefs.add(ComponentFinding{Kind: kind, DXFElement: componentFindingDXFElement(kind), DXFReference: componentFindingDXFReference(kind), OI: oi})
}

func addContentComponentSummary(summary *ContentTreeSummary, uniqueRefs *contentTreeUniqueRefs, components []ContentComponent) {
	for _, component := range components {
		summary.Components++
		componentType := component.ComponentTypeLabel
		if componentType == "" {
			componentType = component.ComponentType
		}
		if componentType != "" {
			if summary.ComponentTypes == nil {
				summary.ComponentTypes = map[string]int{}
			}
			summary.ComponentTypes[componentType]++
		}
		if component.Depth > 0 {
			summary.NestedComponents++
		}
		for _, ref := range component.Refs {
			if uniqueRefs != nil {
				uniqueRefs.add(ref)
			}
			switch ref.Kind {
			case "variable":
				summary.Variables++
				switch ref.Role {
				case "variable_use":
					summary.VariableUses++
				case "content_variable_use":
					summary.ContentVariableUses++
				}
			case "rule":
				summary.Rules++
				switch ref.Role {
				case "text_rule":
					summary.TextRules++
				case "usage_rule":
					summary.ComponentRules++
				}
			case "function":
				summary.Functions++
			case "library_component":
				summary.LibraryComponents++
				if ref.Role == "library_component_ref" {
					summary.LibraryComponentRefs++
					if component.Depth > 0 {
						summary.NestedLibraryRefs++
					} else {
						summary.DirectLibraryRefs++
					}
				}
			case "message":
				summary.Messages++
			case "field":
				summary.Fields++
			case "design_layer":
				summary.DesignLayers++
			case "named_flow":
				summary.NamedFlows++
			}
		}
		addContentComponentSummary(summary, uniqueRefs, component.Children)
	}
}

func (s Store) componentFindings(ctx context.Context, refs []ComponentRef) ([]ComponentFinding, error) {
	cacheKey := componentFindingsCacheKey(refs)
	if s.cache != nil {
		if s.cache.componentFindings == nil {
			s.cache.componentFindings = map[string][]ComponentFinding{}
		} else if cached, ok := s.cache.componentFindings[cacheKey]; ok {
			return cloneComponentFindings(cached), nil
		}
	}
	seen := map[string]bool{}
	var result []ComponentFinding
	contentRelations, err := s.componentRelationFindings(ctx, refs)
	if err != nil {
		return result, err
	}
	for _, ref := range refs {
		for _, candidate := range componentFindingCandidates(ref) {
			oi, err := strconv.ParseInt(candidate.oi, 10, 64)
			if err != nil || oi == 0 {
				continue
			}
			key := candidate.kind + ":" + candidate.role + ":" + candidate.oi
			if seen[key] {
				continue
			}
			seen[key] = true
			item, role, err := s.resolveComponentFindingCandidate(ctx, candidate, oi)
			if err != nil {
				return nil, err
			}
			item.Role = role
			item.RefColumn = candidate.refColumn
			result = append(result, item)
		}
		result = appendUniqueComponentFindings(result, seen, contentRelations.variables[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.functions[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.rules[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.fields[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.messages[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.hyperlinks[componentRefOwnerSeqKey(ref)])
		result = appendUniqueComponentFindings(result, seen, contentRelations.internalRoles[componentRefOwnerSeqKey(ref)])
	}
	if s.cache != nil {
		s.cache.componentFindings[cacheKey] = cloneComponentFindings(result)
	}
	return result, nil
}

type componentFindingCandidate struct {
	kind      string
	role      string
	refColumn string
	oi        string
}

// componentFindingCandidates lists the references one component row carries.
// componentFindings walks it per component because it deduplicates within the
// component it answers for; prefetchComponentFindings walks the same list over
// a whole batch to load those references in bounded queries beforehand.
//
// MANYRULE_OI and MANYFUNC_OI stay listed because the component really does hold
// a rule list and a function list, but each publishes a relation marker only:
// the stored number names the list, not an object (componentListRelationFinding).
func componentFindingCandidates(ref ComponentRef) []componentFindingCandidate {
	return []componentFindingCandidate{
		{"rule", "text_rule", "RULE_OI", ref.RuleOI},
		{"variable", "variable_use", "MANYVAR_OI", ref.ManyVarOI},
		{"rule", "usage_rule", "MANYRULE_OI", ref.ManyRuleOI},
		{"library_component", "library_component_ref", "LIBCOMP_OI", ref.LibraryCompOI},
		{"message", "message_ref", "MANYMESSAGE_OI", ref.ManyMessageOI},
		{"design_layer", "design_layer_ref", "DESIGNLAYER_OI", ref.DesignLayerOI},
		{"named_flow", "named_flow_ref", "NAMEDFLOW_OI", ref.NamedFlowOI},
		{"function", "function_ref", "MANYFUNC_OI", ref.ManyFuncOI},
		{"field", "field_ref", "MANYFIELD_OI", ref.ManyFieldOI},
		{"hyperlink_anchor", "hyperlink_anchor_ref", "MANYHYPER_OI", ref.ManyHyperOI},
		{"internal_role", "internal_role_ref", "MANYIROLE_OI", ref.ManyIRoleOI},
	}
}

// componentListRelationFinding answers with the relation marker a component
// column publishes when its stored number is the OI of a component relation list
// rather than the OI of one object.
//
// COMPONENT.MANYRULE_OI and MANYFUNC_OI hold the OI of COMPONENT_X_RULE and
// COMPONENT_X_FUNC, whose rows are keyed by that list OI, so a rule whose OI
// happens to equal a component's list number is not used by that component: the
// list rows name its rules and functions, and componentContentRuleFindings and
// componentContentFunctionFindings attach them to the component that names the
// list. Reading the pointer as an object OI invents a user for every object that
// shares the number. The reverse reads reached the same conclusion in
// componentUsesByRef, which matches a rule only on RULE_OI.
func componentListRelationFinding(refColumn string) (marker string, ok bool) {
	switch refColumn {
	case "MANYRULE_OI":
		return "usage_rule_relation", true
	case "MANYFUNC_OI":
		return "function_relation", true
	default:
		return "", false
	}
}

// componentFindingTable preserves the supported component-reference names.
// Public identities reuse the registry; other component-only names retain
// their existing tables. Unsupported references still resolve to the bare OI.
func componentFindingTable(kind string) string {
	identityKind := kind
	switch kind {
	case designmodel.KindRule, designmodel.KindVariable, designmodel.KindLibraryComponent,
		designmodel.KindDesignLayer, designmodel.KindFunction:
	case "message":
		identityKind = designmodel.KindParagraph
	case "field":
		identityKind = designmodel.KindFormField
	case "named_flow":
		return "NAMED_FLOW"
	case "hyperlink_anchor":
		return "HYPERLINK_ANCHOR"
	case "internal_role":
		return "INTERACTIVE_ROLE"
	default:
		return ""
	}
	identity, ok := designmodel.KindIdentityForKind(identityKind)
	if !ok {
		return ""
	}
	return identity.Table
}

// prefetchComponentFindings loads every reference a batch of components points
// at before componentFindings resolves them one component at a time.
//
// The per-component call stays: it deduplicates within one component and the
// caller needs that component's own findings back. What changes is where the
// reads happen. Resolving inside the loop asked one query per reference and one
// relation query per component, which is thousands of round trips for an
// application of any size and is what made the hierarchy commands slow over
// ODBC, where a round trip costs three times what it costs on the native
// driver. Every lookup below is cache-backed, so this pass only moves the same
// reads into bounded batches; the findings that come out are unchanged.
func (s Store) prefetchComponentFindings(ctx context.Context, refs []ComponentRef, paragraphOI int64) error {
	if len(refs) <= 1 || s.cache == nil {
		return nil
	}
	batch := make([]ComponentRef, 0, len(refs))
	for _, ref := range refs {
		if paragraphOI != 0 && ref.ParagraphOI != paragraphOI {
			continue
		}
		batch = append(batch, ref)
	}
	if len(batch) <= 1 {
		return nil
	}
	if _, err := s.componentRelationFindings(ctx, batch); err != nil {
		return err
	}
	var ruleOIs, variableUseOIs []int64
	byTable := map[string][]int64{}
	kindByTable := map[string]string{}
	for _, ref := range batch {
		for _, candidate := range componentFindingCandidates(ref) {
			oi, err := strconv.ParseInt(candidate.oi, 10, 64)
			if err != nil || oi == 0 {
				continue
			}
			if _, isListPointer := componentListRelationFinding(candidate.refColumn); isListPointer {
				continue
			}
			switch {
			case candidate.refColumn == "MANYVAR_OI":
				variableUseOIs = append(variableUseOIs, oi)
			case candidate.kind == "rule":
				ruleOIs = append(ruleOIs, oi)
			default:
				table := componentFindingTable(candidate.kind)
				if table == "" {
					continue
				}
				byTable[table] = append(byTable[table], oi)
				kindByTable[table] = candidate.kind
			}
		}
	}
	if err := s.prefetchComponentVariableUses(ctx, variableUseOIs); err != nil {
		return err
	}
	if err := s.prefetchLibraryRules(ctx, ruleOIs); err != nil {
		return err
	}
	tables := make([]string, 0, len(byTable))
	for table := range byTable {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		if err := s.prefetchObjectRefs(ctx, kindByTable[table], table, byTable[table]); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) resolveComponentFindingCandidate(ctx context.Context, candidate componentFindingCandidate, oi int64) (ComponentFinding, string, error) {
	if marker, isListPointer := componentListRelationFinding(candidate.refColumn); isListPointer {
		return ComponentFinding{Kind: marker, OI: oi}, marker, nil
	}
	var err error
	var item ComponentFinding
	if candidate.refColumn == "MANYVAR_OI" {
		item, err = s.lookupComponentVariableUse(ctx, oi)
		if item.Kind == "variable_relation" {
			candidate.role = "variable_relation"
		}
	} else if candidate.kind == "rule" {
		var ruleText string
		item, ruleText, err = s.lookupLibraryRule(ctx, oi)
		item.RuleText = ruleText
		item.HasRuleText = strings.TrimSpace(ruleText) != ""
	} else if candidate.refColumn == "NAMEDFLOW_OI" {
		ref, lookupErr := s.lookupObjectRef(ctx, "named_flow", "NAMED_FLOW", "named_flow_ref", oi)
		if lookupErr != nil {
			return ComponentFinding{}, candidate.role, lookupErr
		}
		item = ComponentFinding{
			Kind:         "named_flow",
			DXFElement:   componentFindingDXFElement("named_flow"),
			DXFReference: componentFindingDXFReference("named_flow"),
			OI:           ref.OI,
			Version:      ref.Version,
			Name:         ref.Name,
			Status:       ref.Status,
			StatusLabel:  ref.StatusLabel,
		}
		err = nil
	} else {
		item, err = s.lookupComponentFinding(ctx, candidate.kind, oi)
	}
	return item, candidate.role, err
}

func appendUniqueComponentFindings(result []ComponentFinding, seen map[string]bool, items []ComponentFinding) []ComponentFinding {
	for _, item := range items {
		key := fmt.Sprintf("%s:%s:%d", item.Kind, item.Role, item.OI)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

type componentRelationFindingSets struct {
	variables     map[string][]ComponentFinding
	functions     map[string][]ComponentFinding
	rules         map[string][]ComponentFinding
	fields        map[string][]ComponentFinding
	messages      map[string][]ComponentFinding
	hyperlinks    map[string][]ComponentFinding
	internalRoles map[string][]ComponentFinding
}

func (s Store) componentRelationFindings(ctx context.Context, refs []ComponentRef) (componentRelationFindingSets, error) {
	var result componentRelationFindingSets
	var err error
	if result.variables, err = s.componentContentVariableFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.functions, err = s.componentContentFunctionFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.rules, err = s.componentContentRuleFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.fields, err = s.componentContentFieldFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.messages, err = s.componentContentMessageFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.hyperlinks, err = s.componentContentHyperlinkFindings(ctx, refs); err != nil {
		return result, err
	}
	if result.internalRoles, err = s.componentContentInternalRoleFindings(ctx, refs); err != nil {
		return result, err
	}
	return result, nil
}

func (s Store) componentContentFunctionFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentFunctions == nil {
		s.cache.componentContentFunctions = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_FUNC", "FUNCTION_OI", "function", "content_function_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyFuncOI) }, s.cache.componentContentFunctions, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		return s.lookupComponentFinding(ctx, "function", oi)
	})
}

func (s Store) componentContentRuleFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentRules == nil {
		s.cache.componentContentRules = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_RULE", "RULE_OI", "rule", "content_rule_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyRuleOI) }, s.cache.componentContentRules, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		item, text, err := s.lookupLibraryRule(ctx, oi)
		item.RuleText, item.HasRuleText = text, strings.TrimSpace(text) != ""
		return item, err
	})
}

func (s Store) componentContentFieldFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentFields == nil {
		s.cache.componentContentFields = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_FIELD", "REF_OI", "field", "content_field_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyFieldOI) }, s.cache.componentContentFields, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		return s.lookupComponentFinding(ctx, "field", oi)
	})
}

func (s Store) componentContentMessageFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentMessages == nil {
		s.cache.componentContentMessages = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_MESS", "MESSAGE_OI", "message", "content_message_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyMessageOI) }, s.cache.componentContentMessages, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		return s.lookupComponentFinding(ctx, "message", oi)
	})
}

func (s Store) componentContentHyperlinkFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentHyperlinks == nil {
		s.cache.componentContentHyperlinks = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_HYPER", "HYPERLINK_ANCH_OI", "hyperlink_anchor", "content_hyperlink_anchor_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyHyperOI) }, s.cache.componentContentHyperlinks, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		return s.lookupComponentFinding(ctx, "hyperlink_anchor", oi)
	})
}

func (s Store) componentContentInternalRoleFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	if s.cache.componentContentInternalRoles == nil {
		s.cache.componentContentInternalRoles = map[int64]map[int64][]ComponentFinding{}
	}
	return s.componentContentCodeFindings(ctx, refs, "COMPONENT_X_IROLE", "IROLE_OI", "internal_role", "content_internal_role_reference", func(ref ComponentRef) int64 { return parseInt(ref.ManyIRoleOI) }, s.cache.componentContentInternalRoles, func(ctx context.Context, oi int64) (ComponentFinding, error) {
		return s.lookupComponentFinding(ctx, "internal_role", oi)
	})
}

// componentContentCodeFindings reads the rows one component relation table
// holds and hands every row to the component that owns the list the row sits
// in.
//
// A relation table keys its rows by (OI, SEQ_NUM): OI names the list and SEQ_NUM
// names the row's position inside that list, so a component holding six rules
// owns six rows that share one OI and carry six different positions. The
// component's own list column, which the listOI argument reads, holds that same
// list OI, and that is how the composition reaches the rows.
//
// Matching the position against COMPONENT.SEQ_NUM instead asks the owner for a
// component numbered like the slot a rule occupies inside somebody's list, and
// the two numbers count different things: list positions and component sequence
// numbers are independent ranges, and every list reuses the same small positions.
// Reading a list through the component that names it reads every row once and puts
// it where the component places it.
func (s Store) componentContentCodeFindings(ctx context.Context, refs []ComponentRef, table, targetColumn, kind, role string, listOI func(ComponentRef) int64, cache map[int64]map[int64][]ComponentFinding, lookup func(context.Context, int64) (ComponentFinding, error)) (map[string][]ComponentFinding, error) {
	result := map[string][]ComponentFinding{}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return result, err
	}
	hasRows, err := s.relationTableHasRows(ctx, table)
	if err != nil || !hasRows {
		return result, err
	}
	owners := map[int64]bool{}
	var pendingOwners []int64
	for _, ref := range refs {
		if ref.ParagraphOI != 0 && ref.Seq != 0 {
			owners[ref.ParagraphOI] = true
		}
	}
	for owner := range owners {
		if _, ok := cache[owner]; !ok {
			pendingOwners = append(pendingOwners, owner)
			cache[owner] = map[int64][]ComponentFinding{}
		}
	}
	type relation struct{ owner, oi, seq, target int64 }
	var pending []relation
	for start := 0; start < len(pendingOwners); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pendingOwners) {
			end = len(pendingOwners)
		}
		rows, _, err := s.readModel.ComponentRelationRows(ctx, table, targetColumn, pendingOwners[start:end])
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			var item relation
			for field, target := range map[string]*int64{"OWNER_OI": &item.owner, "OI": &item.oi, "SEQ_NUM": &item.seq, targetColumn: &item.target} {
				// The older RULE port retains its own required-NULL wording.
				if table == "COMPONENT_X_RULE" && row.Stored(field).IsNull() {
					return result, fmt.Errorf("rule component %s must not be NULL", field)
				}
				value, err := row.Integer(field, true)
				if err != nil {
					return result, err
				}
				*target = value
			}
			if item.seq != 0 && item.target != 0 {
				pending = append(pending, item)
			}
		}
	}
	if kind == "rule" {
		targets := make([]int64, 0, len(pending))
		for _, row := range pending {
			targets = append(targets, row.target)
		}
		if err := s.prefetchLibraryRules(ctx, targets); err != nil {
			return result, err
		}
	}
	for _, row := range pending {
		item, err := lookup(ctx, row.target)
		if err != nil {
			return result, err
		}
		item.Role, item.RefColumn = role, table+"."+targetColumn
		item.RelationOI, item.RelationSeq, item.RelationOwnerOI = row.oi, row.seq, row.owner
		cache[row.owner][row.oi] = append(cache[row.owner][row.oi], item)
	}
	// The caller asks per component, so the answer stays keyed by the component
	// row. A component reaches its rows only through its own list column: two
	// components of one owner each name their own list, and one list is read once
	// however many component rows of another owner version point at it.
	boundLists := make(map[[3]int64]bool, len(refs))
	for _, ref := range refs {
		list := listOI(ref)
		if ref.ParagraphOI == 0 || ref.Seq == 0 || list == 0 {
			continue
		}
		id := [3]int64{ref.ParagraphOI, ref.Seq, list}
		if boundLists[id] {
			continue
		}
		boundLists[id] = true
		key := componentRefOwnerSeqKey(ref)
		result[key] = append(result[key], cache[ref.ParagraphOI][list]...)
	}
	return result, nil
}

func (s Store) relationTableHasRows(ctx context.Context, table string) (bool, error) {
	key := strings.ToUpper(strings.TrimSpace(table))
	if s.cache != nil {
		if s.cache.relationTableHasRows == nil {
			s.cache.relationTableHasRows = map[string]bool{}
		} else if cached, ok := s.cache.relationTableHasRows[key]; ok {
			return cached, nil
		}
	}
	if key == "COMPONENT_X_FUNC" && s.readModel == nil {
		return false, fmt.Errorf("FUNCTION component presence requires the shared read model")
	}
	hasRows, _, err := s.readModel.ComponentRelationPresence(ctx, key)
	if err != nil {
		return false, err
	}
	if s.cache != nil {
		s.cache.relationTableHasRows[key] = hasRows
	}
	return hasRows, nil
}

func componentFindingsCacheKey(refs []ComponentRef) string {
	var b strings.Builder
	for _, ref := range refs {
		fmt.Fprintf(&b, "%d,%d,%d,%d,%s,%s,%d,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s;",
			ref.OwnerOI,
			ref.OwnerVersion,
			ref.ParagraphOI,
			ref.Version,
			ref.OwnerTN,
			ref.LanguageOI,
			ref.Seq,
			ref.ComponentType,
			ref.RuleOI,
			ref.ManyVarOI,
			ref.ManyRuleOI,
			ref.LibraryCompOI,
			ref.ManyMessageOI,
			ref.DesignLayerOI,
			ref.NamedFlowOI,
			ref.ManyFuncOI,
			ref.ManyFieldOI,
			ref.ManyHyperOI,
			ref.ManyIRoleOI,
		)
	}
	return b.String()
}

func cloneComponentFindings(findings []ComponentFinding) []ComponentFinding {
	if len(findings) == 0 {
		return nil
	}
	result := make([]ComponentFinding, len(findings))
	copy(result, findings)
	return result
}

// componentContentVariableFindings reads the COMPONENT_X_VAR rows that carry a
// paragraph's variable lists and hands every row to the component that names the
// list the row sits in.
//
// COMPONENT_X_VAR keys its rows by (list OI, position in that list), and the
// component reaches its list through MANYVAR_OI. Selecting the rows by the naming
// component's owner and publishing them at each row's position asks that owner for
// a component numbered like the slot a variable occupies inside somebody's list,
// and the two numbers count different things: list positions and component
// sequence numbers are independent ranges, and a position therefore usually
// resolves to a different component of that owner or to none. A list's rows carry
// only the list OI, a position, an owner number and a variable - COMPONENT_X_VAR
// has no table or version column - so the owner number a row carries is not the
// identity of the component that reaches the list. A list's rows also do not have
// to carry the number of the owner that names the list, so selecting by the
// owner's number misses lists whose rows store another owner number. Reading each
// list through the component that names it reaches its rows and its variables.
func (s Store) componentContentVariableFindings(ctx context.Context, refs []ComponentRef) (map[string][]ComponentFinding, error) {
	result := map[string][]ComponentFinding{}
	exists, err := s.tableExists(ctx, "COMPONENT_X_VAR")
	if err != nil || !exists {
		return result, err
	}
	// The cache is keyed by the list OI, because that is the number a component row
	// stores. The rows of a list are not necessarily stored under the owner that
	// names it, so selecting the lists the refs name reads each list once and reaches
	// those rows too.
	if s.cache.componentContentVariables == nil {
		s.cache.componentContentVariables = map[int64][]ComponentFinding{}
	}
	pendingLists := componentVariableListsToRead(refs, s.cache.componentContentVariables)
	type relation struct {
		seq, relationOI, ownerOI, variableOI, length, offset int64
	}
	var relations []relation
	for start := 0; start < len(pendingLists); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pendingLists) {
			end = len(pendingLists)
		}
		rows, _, err := s.readModel.ComponentVariableReferences(ctx, "OI", pendingLists[start:end], false)
		if err != nil {
			return result, err
		}
		for _, item := range rows {
			row := relation{seq: *item.Seq, relationOI: *item.OI, ownerOI: *item.OwnerOI, variableOI: *item.VariableOI, length: *item.Length, offset: *item.Offset}
			if row.seq != 0 && row.variableOI != 0 {
				relations = append(relations, row)
			}
		}
	}
	variableOIs := make([]int64, 0, len(relations))
	for _, relation := range relations {
		variableOIs = append(variableOIs, relation.variableOI)
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", variableOIs); err != nil {
		return result, err
	}
	for _, relation := range relations {
		item, err := s.lookupComponentFinding(ctx, "variable", relation.variableOI)
		if err != nil {
			return result, err
		}
		item.Role = "content_variable_use"
		item.RefColumn = "COMPONENT_X_VAR.VARIABLE_OI"
		item.RelationOI = relation.relationOI
		item.RelationSeq = relation.seq
		item.RelationOwnerOI = relation.ownerOI
		item.RelationLength = relation.length
		item.RelationOffset = relation.offset
		s.cache.componentContentVariables[relation.relationOI] = append(s.cache.componentContentVariables[relation.relationOI], item)
	}
	// A component reaches its rows only through its own MANYVAR_OI, the same way
	// the rule and function lists are read: two components of one paragraph each
	// name their own list, and one list is published once however many component
	// rows of another owner version point at it.
	boundLists := make(map[[3]int64]bool, len(refs))
	for _, ref := range refs {
		list := parseInt(ref.ManyVarOI)
		if ref.ParagraphOI == 0 || ref.Seq == 0 || list == 0 {
			continue
		}
		id := [3]int64{ref.ParagraphOI, ref.Seq, list}
		if boundLists[id] {
			continue
		}
		boundLists[id] = true
		key := componentRefOwnerSeqKey(ref)
		result[key] = append(result[key], s.cache.componentContentVariables[list]...)
	}
	return result, nil
}

func componentRefOwnerSeqKey(ref ComponentRef) string {
	return componentRefOwnerSeqValuesKey(ref.ParagraphOI, ref.Seq)
}

// componentVariableListsToRead returns the distinct list OIs the refs name that
// this Store has not loaded yet, and primes the cache for each so a list that
// stores no row is not read again by the next component. The lists are what the
// read needs: a component reaches its rows through its own MANYVAR_OI, and the
// rows of a list can carry another owner's OWNER_OI.
func componentVariableListsToRead(refs []ComponentRef, cache map[int64][]ComponentFinding) []int64 {
	var pending []int64
	requested := make(map[int64]bool, len(refs))
	for _, ref := range refs {
		list := parseInt(ref.ManyVarOI)
		if ref.ParagraphOI == 0 || ref.Seq == 0 || list == 0 || requested[list] {
			continue
		}
		if _, ok := cache[list]; ok {
			continue
		}
		requested[list] = true
		pending = append(pending, list)
		cache[list] = nil
	}
	return pending
}

func componentRefOwnerSeqValuesKey(ownerOI, seq int64) string {
	return fmt.Sprintf("%d:%d", ownerOI, seq)
}

func (s Store) lookupComponentVariableUse(ctx context.Context, relationOI int64) (ComponentFinding, error) {
	if s.cache != nil {
		if s.cache.componentVariableUses == nil {
			s.cache.componentVariableUses = map[int64]ComponentFinding{}
		} else if cached, ok := s.cache.componentVariableUses[relationOI]; ok {
			return cached, nil
		}
	}
	exists, err := s.tableExists(ctx, "COMPONENT_X_VAR")
	if err != nil || !exists {
		return ComponentFinding{Kind: "variable", DXFElement: componentFindingDXFElement("variable"), DXFReference: componentFindingDXFReference("variable"), OI: relationOI}, err
	}
	rows, _, err := s.readModel.ComponentVariableReferences(ctx, "OI", []int64{relationOI}, true)
	if err != nil {
		return ComponentFinding{Kind: "variable", DXFElement: componentFindingDXFElement("variable"), DXFReference: componentFindingDXFReference("variable"), OI: relationOI}, err
	}
	var relation designmodel.ComponentVariableReference
	if len(rows) != 0 {
		relation = rows[0]
	}

	if relation.VariableOI == nil || *relation.VariableOI == 0 {
		item, err := s.lookupComponentFinding(ctx, "variable", relationOI)
		if err != nil {
			return item, err
		}
		if item.Version != 0 {
			return item, nil
		}
		return ComponentFinding{Kind: "variable_relation", OI: relationOI}, nil
	}
	item, err := s.lookupComponentFinding(ctx, "variable", *relation.VariableOI)
	if err != nil {
		return item, err
	}
	item.RelationOI = relationOI
	if relation.OI != nil && *relation.OI != 0 {
		item.RelationOI = *relation.OI
	}
	if relation.Seq != nil {
		item.RelationSeq = *relation.Seq
	}
	if relation.OwnerOI != nil {
		item.RelationOwnerOI = *relation.OwnerOI
	}
	if relation.Length != nil {
		item.RelationLength = *relation.Length
	}
	if relation.Offset != nil {
		item.RelationOffset = *relation.Offset
	}
	if s.cache != nil {
		s.cache.componentVariableUses[relationOI] = item
	}
	return item, nil
}

func (s Store) prefetchComponentVariableUses(ctx context.Context, relationOIs []int64) error {
	if len(relationOIs) == 0 || s.cache == nil {
		return nil
	}
	if s.cache.componentVariableUses == nil {
		s.cache.componentVariableUses = map[int64]ComponentFinding{}
	}
	var pending []int64
	for _, relationOI := range uniqueInt64s(relationOIs) {
		if _, ok := s.cache.componentVariableUses[relationOI]; !ok {
			pending = append(pending, relationOI)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	exists, err := s.tableExists(ctx, "COMPONENT_X_VAR")
	if err != nil || !exists {
		return err
	}
	type relation struct {
		oi, seq, ownerOI, variableOI, length, offset int64
	}
	var relations []relation
	for start := 0; start < len(pending); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pending) {
			end = len(pending)
		}
		rows, _, err := s.readModel.ComponentVariableReferences(ctx, "OI", pending[start:end], false)
		if err != nil {
			return err
		}
		for _, item := range rows {
			relations = append(relations, relation{oi: *item.OI, seq: *item.Seq, ownerOI: *item.OwnerOI, variableOI: *item.VariableOI, length: *item.Length, offset: *item.Offset})
		}
	}
	variableOIs := make([]int64, 0, len(relations))
	for _, relation := range relations {
		if relation.variableOI != 0 {
			variableOIs = append(variableOIs, relation.variableOI)
		}
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", variableOIs); err != nil {
		return err
	}
	for _, relation := range relations {
		if relation.variableOI == 0 {
			continue
		}
		if _, loaded := s.cache.componentVariableUses[relation.oi]; loaded {
			continue
		}
		item, err := s.lookupComponentFinding(ctx, "variable", relation.variableOI)
		if err != nil {
			return err
		}
		item.RelationOI = relation.oi
		item.RelationSeq = relation.seq
		item.RelationOwnerOI = relation.ownerOI
		item.RelationLength = relation.length
		item.RelationOffset = relation.offset
		s.cache.componentVariableUses[relation.oi] = item
	}
	return nil
}
