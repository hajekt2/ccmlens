package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// Rule labels for the rules a designer never named.
//
// LIBRARYRULE names only the reusable rules; the inline ones - the rule on a
// document, a section, a page, a paragraph, a queue, a data file, a design
// layer, a library component, or a component's drawing - store an empty NAME
// and stay WIP for life. A compiled package still shows one label per rule,
// composed from the rule's owner. This file walks the same owner edges in the
// repository, so a design state names those rules the way the package does and
// a diff can pair them by name as well as by oi.
//
// The compositions are established, not guessed.
//
//	owner edge                          label
//	DOCUMENT.RULE_OI                    "Document Rule <document>"
//	SECTION.RULE_OI                     "Section Rule <section>"
//	OUTPUT_QUEUE.RULE_OI                "Queue Rule <queue>"
//	EX_DATAFILE.RULE_OI                 "Data File Rule <data file>"
//	DESIGN_LAYER.RULE_OI                "Design Layer Rule <design layer>"
//	MESSAGE.RULE_OI                     "<Page|Message> Rule <page or paragraph>"
//	LIBRARYCOMPONENT.RULE_OI            "<library component>"
//	LIBCOMP_X_RULE (REF_OI)             "<library component>"
//	COMPONENT_X_RULE / COMPONENT.*_RULE  "<Page Template|Page|Message> Component <owner>"
//
// The Page/Message word is the package catalog's own class word for the owner
// row: a paragraph (MSGPAGETYPE 8) and the text message (0) are
// "Message", every other page arrangement is "Page". That is the same line
// ObjectTypeForMessagePageType draws, read through the package's label rather
// than the contract's class.

// RuleLabelScope bounds which rows a component-owner label may be composed
// from.
//
// A component's owner OI says only a number. MESSAGE, PAGETEMPLATE, and
// LIBRARYCOMPONENT number their rows independently, so one owner number can
// name a page in one table and a page template in another, and both rows
// exist. Reading them all and picking one would be a guess, so this scope
// carries the three populations the document itself proves - the pages and
// paragraphs its hierarchy places, the page templates its closure references,
// and the library components its closure uses - and an owner is resolved only
// inside a table that scope names. The component row itself says which table it
// means, in OWNER_TN, so an owner resolves only in a table that row names and
// this scope proves. An owner outside every population contributes no
// label: the edge may be real, but this document cannot say which table owns
// it.
type RuleLabelScope struct {
	MessageOIs          map[int64]bool
	PageTemplateOIs     map[int64]bool
	LibraryComponentOIs map[int64]bool
}

// ruleLabelRanks order the owner families when one rule has several. The rank
// is the order a package lists the owners in - the application's documents
// before the pages that carry components - and a multi-owner rule resolves to
// the lowest-ranked family's label.
const (
	ruleLabelDocument = iota
	ruleLabelSection
	ruleLabelQueue
	ruleLabelDataFile
	ruleLabelDesignLayer
	ruleLabelMessage
	ruleLabelLibraryComponent
	ruleLabelComponent
)

// RuleLabels composes the build-time label of each named rule whose stored
// NAME is empty.
//
// The result holds only the rules this read can name. A rule left out keeps
// whatever the caller already knew, which is the declared absence the design
// state publishes - naming a rule wrongly would be worse than leaving it
// declared, because a name pairs objects that are not the same object.
//
// An owner row whose versions disagree about the value the label needs - a
// renamed document, a paragraph that changed class - is dropped rather than
// resolved to one version, for the same reason MessagePageTypes drops a row
// whose versions disagree about MSGPAGETYPE: nothing in the design model
// allows the change, so reporting either version would be a guess.
func (s Store) RuleLabels(ctx context.Context, ois []int64, scope RuleLabelScope) (map[int64]string, error) {
	labels := map[int64]string{}
	pending := uniqueInt64s(ois)
	if len(pending) == 0 {
		return labels, nil
	}

	// candidates holds, per rule oi, the label each owner family composed and
	// that family's rank. One label per family even when several owner rows
	// agree on it; a family whose rows disagree about the name contributes
	// nothing for that rule.
	candidates := map[int64]map[string]int{}
	add := func(oi int64, label string, rank int) {
		if label == "" {
			return
		}
		if candidates[oi] == nil {
			candidates[oi] = map[string]int{}
		}
		if held, seen := candidates[oi][label]; !seen || rank < held {
			candidates[oi][label] = rank
		}
	}

	// direct reads a single-column owner edge: one query per family, with a
	// conflict set for owner rows whose versions disagree about NAME.
	direct := func(table, column string, rank int, compose func(name string) string) error {
		exists, err := s.tableExists(ctx, table)
		if err != nil || !exists {
			return err
		}
		names := map[int64]string{}
		conflicting := map[int64]bool{}
		consume := func(oi int64, name string) {
			name = strings.TrimSpace(name)
			if oi == 0 || name == "" {
				return
			}
			if held, seen := names[oi]; seen && held != name {
				conflicting[oi] = true
			}
			names[oi] = name
		}
		if table == "SECTION" {
			if s.readModel == nil {
				return fmt.Errorf("section reads require the shared read model")
			}
			for start := 0; start < len(pending); start += s.batchSize() {
				sections, _, readErr := s.readModel.SectionReferencingRows(ctx, column, pending[start:min(start+s.batchSize(), len(pending))], []string{column, "NAME"})
				if readErr != nil {
					return readErr
				}
				for _, section := range sections {
					consume(section.Integer(column), section.Text("NAME"))
				}
			}
		} else if table == "OUTPUT_QUEUE" {
			for start := 0; start < len(pending); start += s.batchSize() {
				rows, readErr := s.outputQueueRows(ctx, rowstore.Projection{Fields: []string{column, "NAME"}, Predicate: rowstore.Predicate{{Column: column, Values: functionValues(pending[start:min(start+s.batchSize(), len(pending))])}}, Order: []rowstore.OrderTerm{{Column: column}}})
				if readErr != nil {
					return readErr
				}
				for _, row := range rows {
					consume(parseInt(row[column]), row["NAME"])
				}
			}
		} else if table == "DOCUMENT" {
			if s.readModel == nil {
				return fmt.Errorf("document reads require the shared read model")
			}
			for start := 0; start < len(pending); start += s.batchSize() {
				docs, _, readErr := s.readModel.DocumentRuleOwners(ctx, pending[start:min(start+s.batchSize(), len(pending))])
				if readErr != nil {
					return readErr
				}
				for _, doc := range docs {
					consume(doc.Integer(column), doc.Text("NAME"))
				}
			}
		} else {
			err = s.batchedRuleOwners(ctx, pending, rowstore.LibraryRuleLabelRequest{Table: table, Column: column, Fields: []string{column, "NAME"}},
				func(row map[string]string) { consume(parseInt(row[column]), row["NAME"]) })
		}
		if err != nil {
			return err
		}
		for oi, name := range names {
			if !conflicting[oi] {
				add(oi, compose(name), rank)
			}
		}
		return nil
	}
	if err := direct("DOCUMENT", "RULE_OI", ruleLabelDocument,
		func(name string) string { return "Document Rule " + name }); err != nil {
		return labels, err
	}
	if err := direct("SECTION", "RULE_OI", ruleLabelSection,
		func(name string) string { return "Section Rule " + name }); err != nil {
		return labels, err
	}
	if err := direct("OUTPUT_QUEUE", "RULE_OI", ruleLabelQueue,
		func(name string) string { return "Queue Rule " + name }); err != nil {
		return labels, err
	}
	if err := direct("EX_DATAFILE", "RULE_OI", ruleLabelDataFile,
		func(name string) string { return "Data File Rule " + name }); err != nil {
		return labels, err
	}
	if err := direct("DESIGN_LAYER", "RULE_OI", ruleLabelDesignLayer,
		func(name string) string { return "Design Layer Rule " + name }); err != nil {
		return labels, err
	}

	// MESSAGE carries the class word in MSGPAGETYPE, beside the name.
	exists, err := s.tableExists(ctx, "MESSAGE")
	if err != nil {
		return labels, err
	}
	if exists {
		type messageOwner struct {
			name     string
			pageType int64
			conflict bool
			hasRow   bool
		}
		owners := map[int64]*messageOwner{}
		err = s.batchedMessageRuleRows(ctx, pending, "RULE_OI", []string{"RULE_OI", "NAME", "MSGPAGETYPE"},
			func(row map[string]string) {
				oi, name := parseInt(row["RULE_OI"]), strings.TrimSpace(row["NAME"])
				if oi == 0 || name == "" {
					return
				}
				held := owners[oi]
				if held == nil {
					held = &messageOwner{}
					owners[oi] = held
				}
				pageType := parseInt(row["MSGPAGETYPE"])
				if held.hasRow && (held.name != name || held.pageType != pageType) {
					held.conflict = true
				}
				held.name, held.pageType, held.hasRow = name, pageType, true
			})
		if err != nil {
			return labels, err
		}
		for oi, owner := range owners {
			if owner.conflict {
				continue
			}
			add(oi, ruleMessageWord(owner.pageType)+" Rule "+owner.name, ruleLabelMessage)
		}
	}

	// A library component names its own rules and the rules its relation rows
	// reference with the component's plain name - no class word at all.
	if err := direct("LIBRARYCOMPONENT", "RULE_OI", ruleLabelLibraryComponent,
		func(name string) string { return name }); err != nil {
		return labels, err
	}
	exists, err = s.tableExists(ctx, "LIBCOMP_X_RULE")
	if err != nil {
		return labels, err
	}
	if exists {
		relationNames := map[int64]string{}
		relationConflicts := map[int64]bool{}
		err = s.batchedRuleOwners(ctx, pending, rowstore.LibraryRuleLabelRequest{Table: "LIBCOMP_X_RULE", Column: "REF_OI", Fields: []string{"REF_OI", "NAME"}, LibraryJoin: true},
			func(row map[string]string) {
				oi, name := parseInt(row["REF_OI"]), strings.TrimSpace(row["NAME"])
				if oi == 0 || name == "" {
					return
				}
				if held, seen := relationNames[oi]; seen && held != name {
					relationConflicts[oi] = true
				}
				relationNames[oi] = name
			})
		if err != nil {
			return labels, err
		}
		for oi, name := range relationNames {
			if !relationConflicts[oi] {
				add(oi, name, ruleLabelLibraryComponent)
			}
		}
	}

	// Component-held rules come last: their owner is a number that MESSAGE and
	// PAGETEMPLATE both use, so the label exists only where the component row's
	// own OWNER_TN and the scope both resolve that number to one row, and the
	// family counts only when every resolving owner agrees on one label.
	componentOwners := map[int64]map[int64]map[int64]bool{}
	if err := s.collectComponentRuleOwners(ctx, pending, componentOwners); err != nil {
		return labels, err
	}
	if len(componentOwners) > 0 {
		owners := map[int64]bool{}
		for _, byOwner := range componentOwners {
			for owner := range byOwner {
				owners[owner] = true
			}
		}
		templateNames, err := s.ruleLabelOwnerNames(ctx, owners, scope.PageTemplateOIs, "PAGETEMPLATE")
		if err != nil {
			return labels, err
		}
		messageRows, err := s.ruleLabelMessageOwners(ctx, owners, scope.MessageOIs)
		if err != nil {
			return labels, err
		}
		libraryNames, err := s.ruleLabelLibraryOwners(ctx, owners, scope.LibraryComponentOIs)
		if err != nil {
			return labels, err
		}
		for oi, byOwner := range componentOwners {
			seen := map[string]bool{}
			for owner, tables := range byOwner {
				name, ok := templateNames[owner]
				if ok && tables[componentOwnerTablePageTemplate] {
					seen["Page Template Component "+name] = true
				}
				row, ok := messageRows[owner]
				if ok && tables[componentOwnerTableMessage] {
					seen[ruleMessageWord(row.pageType)+" Component "+row.name] = true
				}
				name, ok = libraryNames[owner]
				if ok && tables[componentOwnerTableLibraryComponent] {
					seen["Library Component "+name] = true
				}
			}
			if len(seen) == 1 {
				for label := range seen {
					add(oi, label, ruleLabelComponent)
				}
			}
		}
	}

	// The lowest-ranked family wins, and only when it composed one label. Two
	// distinct labels at one rank - a rule a library component owns directly
	// while a differently named component's relation row references it - are
	// two candidates with nothing between them, so the rule stays unnamed
	// rather than taking whichever the map handed over first.
	for oi, family := range candidates {
		best, bestRank, tied := "", 0, false
		for label, rank := range family {
			switch {
			case best == "" || rank < bestRank:
				best, bestRank, tied = label, rank, false
			case rank == bestRank && label != best:
				tied = true
			}
		}
		if best != "" && !tied {
			labels[oi] = best
		}
	}
	return labels, nil
}

// ruleMessageWord is the package catalog's class word for a MESSAGE row: the
// text messages and the paragraphs are "Message", every page
// arrangement is "Page".
func ruleMessageWord(pageType int64) string {
	if pageType == 0 || pageType == 8 {
		return "Message"
	}
	return "Page"
}

// componentRuleListEdge is one rule of a component rule list, with the list that
// carries it and the owner that list belongs to.
type componentRuleListEdge struct {
	rule  int64
	list  int64
	owner int64
}

// The format's table number of each table whose rows own components, which is what
// COMPONENT.OWNER_TN repeats. A component label names one of those tables, so a rule
// a list reached through one table's component row cannot borrow another table's word
// for the same owner number.
const (
	componentOwnerTableMessage          = 21
	componentOwnerTableLibraryComponent = 87
	componentOwnerTablePageTemplate     = 175
)

// collectComponentRuleOwners records, for each of these rules, the owner of every
// component row that holds it, keyed by that row's owner table and number. A component
// row names a rule of its own in RULE_OI, and it names a rule list in MANYRULE_OI, whose
// COMPONENT_X_RULE rows carrying that id as their OI carry the list's rules; those rows
// say their owner's number but not its table, so only the component row of the table the
// label words can prove the list, and it is recorded with that row's OWNER_TN.
//
// The two ways agree on the key because a component row is identified by its owner's
// table and number, and OWNER_TN is the only place either edge says which table that
// number belongs to. MESSAGE, PAGETEMPLATE and LIBRARYCOMPONENT number their rows
// independently, so an owner recorded without its table cannot be resolved in one of
// them, and the label of a rule on a row belonging to one table is worded by that
// table's owner.
//
// A list id is not a rule number. COMPONENT_X_RULE.OI is shared by every row of one
// list, and a component row can name a list that has no rows at all. Reading
// MANYRULE_OI as a rule number therefore hangs the component's label on whichever
// unrelated rule was handed that number, so the list is joined instead: a rule belongs
// to an owner through a list only when a component row of that owner names that list.
func (s Store) collectComponentRuleOwners(ctx context.Context, pending []int64, owners map[int64]map[int64]map[int64]bool) error {
	add := func(rule, owner, table int64) {
		if rule == 0 || owner == 0 {
			return
		}
		if owners[rule] == nil {
			owners[rule] = map[int64]map[int64]bool{}
		}
		if owners[rule][owner] == nil {
			owners[rule][owner] = map[int64]bool{}
		}
		owners[rule][owner][table] = true
	}
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil {
		return err
	}
	if exists {
		err = s.batchedRuleOwners(ctx, pending, rowstore.LibraryRuleLabelRequest{Table: "COMPONENT", Column: "RULE_OI", Fields: []string{"RULE_OI", "OWNER_OI", "OWNER_TN"}},
			func(row map[string]string) {
				add(parseInt(row["RULE_OI"]), parseInt(row["OWNER_OI"]), parseInt(row["OWNER_TN"]))
			})
		if err != nil {
			return err
		}
	}
	edges, err := s.componentRuleListEdges(ctx, pending)
	if err != nil {
		return err
	}
	used, err := s.componentRuleListUsers(ctx, edges)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge.rule == 0 {
			continue
		}
		for owner, tables := range used[edge.list] {
			if owner != edge.owner {
				continue
			}
			for table := range tables {
				add(edge.rule, owner, table)
			}
		}
	}
	return nil
}

// componentRuleListEdges reads the rules these rules are members of, together with
// the list that carries each one and the owner that list belongs to.
func (s Store) componentRuleListEdges(ctx context.Context, pending []int64) ([]componentRuleListEdge, error) {
	var edges []componentRuleListEdge
	exists, err := s.tableExists(ctx, "COMPONENT_X_RULE")
	if err != nil || !exists {
		return edges, err
	}
	err = s.batchedRuleOwners(ctx, pending, rowstore.LibraryRuleLabelRequest{Table: "COMPONENT_X_RULE", Column: "RULE_OI", Fields: []string{"RULE_OI", "OI", "OWNER_OI"}},
		func(row map[string]string) {
			rule, list, owner := parseInt(row["RULE_OI"]), parseInt(row["OI"]), parseInt(row["OWNER_OI"])
			if rule != 0 && list != 0 && owner != 0 {
				edges = append(edges, componentRuleListEdge{rule: rule, list: list, owner: owner})
			}
		})
	return edges, err
}

// componentRuleListUsers reads which owners use the rule lists these edges name, and
// in which component table those rows sit. A list belongs to the owner its component
// row names, the same list id handed out by two owners is two lists, and OWNER_TN is
// the only place a list says what kind of owner its component row had.
func (s Store) componentRuleListUsers(ctx context.Context, edges []componentRuleListEdge) (map[int64]map[int64]map[int64]bool, error) {
	used := map[int64]map[int64]map[int64]bool{}
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !exists || len(edges) == 0 {
		return used, err
	}
	ids := make([]int64, 0, len(edges))
	for _, edge := range edges {
		ids = append(ids, edge.list)
	}
	ids = uniqueInt64s(ids)
	for start := 0; start < len(ids); start += s.batchSize() {
		rows, _, err := s.readModel.LibraryRuleLabelOwners(ctx, rowstore.LibraryRuleLabelRequest{
			Table:  "COMPONENT",
			Column: "MANYRULE_OI",
			Fields: []string{"MANYRULE_OI", "OWNER_OI", "OWNER_TN"},
			OIs:    functionValues(ids[start:min(start+s.batchSize(), len(ids))]),
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			list, owner := parseInt(row.Text("MANYRULE_OI")), parseInt(row.Text("OWNER_OI"))
			if list == 0 || owner == 0 {
				continue
			}
			if used[list] == nil {
				used[list] = map[int64]map[int64]bool{}
			}
			if used[list][owner] == nil {
				used[list][owner] = map[int64]bool{}
			}
			used[list][owner][parseInt(row.Text("OWNER_TN"))] = true
		}
	}
	return used, nil
}

// batchedRuleOwners reads version histories through the family adapter.
func (s Store) batchedRuleOwners(ctx context.Context, ois []int64, request rowstore.LibraryRuleLabelRequest, read func(map[string]string)) error {
	for start := 0; start < len(ois); start += s.batchSize() {
		request.OIs = functionValues(ois[start:min(start+s.batchSize(), len(ois))])
		rows, _, err := s.readModel.LibraryRuleLabelOwners(ctx, request)
		if err != nil {
			return err
		}
		for _, row := range rows {
			values := map[string]string{}
			for _, field := range request.Fields {
				values[field] = row.Text(field)
			}
			read(values)
		}
	}
	return nil
}

// ruleLabelOwnerNames reads the NAME of the PAGETEMPLATE rows the scope
// admits, keyed by oi. Owners outside the scope are not read at all.
func (s Store) ruleLabelOwnerNames(ctx context.Context, owners, scope map[int64]bool, table string) (map[int64]string, error) {
	names := map[int64]string{}
	pending := make([]int64, 0, len(owners))
	for owner := range owners {
		if scope[owner] {
			pending = append(pending, owner)
		}
	}
	if len(pending) == 0 {
		return names, nil
	}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return names, err
	}
	conflicting := map[int64]bool{}
	err = s.batchedRuleOwners(ctx, uniqueInt64s(pending), rowstore.LibraryRuleLabelRequest{Table: table, Column: "OI", Fields: []string{"OI", "NAME"}},
		func(row map[string]string) {
			oi, name := parseInt(row["OI"]), strings.TrimSpace(row["NAME"])
			if oi == 0 || name == "" {
				return
			}
			if held, seen := names[oi]; seen && held != name {
				conflicting[oi] = true
			}
			names[oi] = name
		})
	if err != nil {
		return names, err
	}
	for oi := range conflicting {
		delete(names, oi)
	}
	return names, nil
}

// ruleLabelLibraryOwners reads the NAME of the LIBRARYCOMPONENT rows the
// scope admits, dropping any owner whose number also names a MESSAGE or
// PAGETEMPLATE row.
//
// The drop is what keeps the word honest. A relation row whose owner number
// also answers as a page or a page template belongs to whichever of those the
// document proves, and the format words it from that class; only an owner
// number neither page table answers is a component container, and the
// format's word for one of those is "Library Component".
func (s Store) ruleLabelLibraryOwners(ctx context.Context, owners, scope map[int64]bool) (map[int64]string, error) {
	names := map[int64]string{}
	pending := make([]int64, 0, len(owners))
	for owner := range owners {
		if scope[owner] {
			pending = append(pending, owner)
		}
	}
	if len(pending) == 0 {
		return names, nil
	}
	for _, table := range []string{"MESSAGE", "PAGETEMPLATE"} {
		exists, err := s.tableExists(ctx, table)
		if err != nil {
			return names, err
		}
		if !exists {
			continue
		}
		present := map[int64]bool{}
		visit := func(row map[string]string) {
			if oi := parseInt(row["OI"]); oi != 0 {
				present[oi] = true
			}
		}
		if table == "MESSAGE" {
			err = s.batchedMessageRuleRows(ctx, uniqueInt64s(pending), "OI", []string{"OI"}, visit)
		} else {
			err = s.batchedRuleOwners(ctx, uniqueInt64s(pending), rowstore.LibraryRuleLabelRequest{Table: table, Column: "OI", Fields: []string{"OI"}}, visit)
		}
		if err != nil {
			return names, err
		}
		kept := pending[:0]
		for _, owner := range pending {
			if !present[owner] {
				kept = append(kept, owner)
			}
		}
		pending = kept
	}
	if len(pending) == 0 {
		return names, nil
	}
	admitted := map[int64]bool{}
	for _, owner := range pending {
		admitted[owner] = true
	}
	return s.ruleLabelOwnerNames(ctx, admitted, admitted, "LIBRARYCOMPONENT")
}

// ruleLabelMessageOwner is one MESSAGE row's label inputs.
type ruleLabelMessageOwner struct {
	name     string
	pageType int64
}

// ruleLabelMessageOwners reads the NAME and MSGPAGETYPE of the MESSAGE rows
// the scope admits, dropping owners whose versions disagree about either.
func (s Store) ruleLabelMessageOwners(ctx context.Context, owners, scope map[int64]bool) (map[int64]ruleLabelMessageOwner, error) {
	result := map[int64]ruleLabelMessageOwner{}
	pending := make([]int64, 0, len(owners))
	for owner := range owners {
		if scope[owner] {
			pending = append(pending, owner)
		}
	}
	if len(pending) == 0 {
		return result, nil
	}
	exists, err := s.tableExists(ctx, "MESSAGE")
	if err != nil || !exists {
		return result, err
	}
	conflicting := map[int64]bool{}
	err = s.batchedMessageRuleRows(ctx, uniqueInt64s(pending), "OI", []string{"OI", "NAME", "MSGPAGETYPE"},
		func(row map[string]string) {
			oi, name := parseInt(row["OI"]), strings.TrimSpace(row["NAME"])
			if oi == 0 || name == "" {
				return
			}
			pageType := parseInt(row["MSGPAGETYPE"])
			if held, seen := result[oi]; seen && (held.name != name || held.pageType != pageType) {
				conflicting[oi] = true
			}
			result[oi] = ruleLabelMessageOwner{name: name, pageType: pageType}
		})
	if err != nil {
		return result, err
	}
	for oi := range conflicting {
		delete(result, oi)
	}
	return result, nil
}
