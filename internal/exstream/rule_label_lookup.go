package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// The way back from a composed rule name to the rule behind it.
//
// RuleLabels gives a rule the designer never named the label a package stores for
// it, and a design state prints that label. A reader copies one out and
// wants the rule, so this file works the other way: it takes the label back to the
// rule it names. The two directions cannot drift apart on the label itself,
// because this file only narrows a search and RuleLabels decides the answer. A
// rule the narrowing missed is a name this command does not know, never a
// different rule wearing the right label.
//
// The narrowing follows the word in front of the name. Each word RuleLabels
// composes names the row that word is built from, so reading the rows that carry
// the requested name bounds the search to the rules those rows point at - one
// indexed read per word, instead of composing a label for every unnamed rule in
// the repository.
//
// A label can name more than one rule, and this file never picks between them. Two
// owners that share a name is the obvious case, but one owner is enough on its
// own: a design state prints the rules of the owner versions its closure reaches,
// which includes a version a later edit superseded, so a document whose rule
// reference moved between versions has two rules under one label. Every version
// the mode can show is therefore read, and a refusal says which number the version
// this mode selects holds and which one only an older version held.

// componentRuleOwnerTables names the table a component row's OWNER_TN points at.
// A component's owner is only a number, and MESSAGE, LIBRARYCOMPONENT and
// PAGETEMPLATE issue numbers independently, so the owner table is not
// inferable from the number. These are the three values the repository carries,
// and the same mapping the content tree keys component owners by.
var componentRuleOwnerTables = map[string]int64{
	"MESSAGE":          21,
	"LIBRARYCOMPONENT": 87,
	"PAGETEMPLATE":     175,
}

// ruleLabelNameEdges invert the compositions whose label carries the name of the
// very row that carries the rule: the word the composition puts in front of that
// name, the table holding the name, and the column holding the rule. The wordless
// edge is a library component, which names its own rules with no word at all.
var ruleLabelNameEdges = []struct {
	word       string
	ownerTable string
	ruleColumn string
}{
	{word: "Document Rule ", ownerTable: "DOCUMENT", ruleColumn: "RULE_OI"},
	{word: "Section Rule ", ownerTable: "SECTION", ruleColumn: "RULE_OI"},
	{word: "Queue Rule ", ownerTable: "OUTPUT_QUEUE", ruleColumn: "RULE_OI"},
	{word: "Data File Rule ", ownerTable: "EX_DATAFILE", ruleColumn: "RULE_OI"},
	{word: "Design Layer Rule ", ownerTable: "DESIGN_LAYER", ruleColumn: "RULE_OI"},
	{word: "Page Rule ", ownerTable: "MESSAGE", ruleColumn: "RULE_OI"},
	{word: "Message Rule ", ownerTable: "MESSAGE", ruleColumn: "RULE_OI"},
	{word: "", ownerTable: "LIBRARYCOMPONENT", ruleColumn: "RULE_OI"},
}

// ruleLabelComponentEdges invert the compositions whose label names the row a rule
// hangs off. The rules come out of that owner's component rows, and OWNER_TN says
// which table the owner number belongs to, so this is where an owner number that
// several tables hand out stops being ambiguous.
var ruleLabelComponentEdges = []struct {
	word       string
	ownerTable string
}{
	{word: "Page Template Component ", ownerTable: "PAGETEMPLATE"},
	{word: "Page Component ", ownerTable: "MESSAGE"},
	{word: "Message Component ", ownerTable: "MESSAGE"},
	{word: "Library Component ", ownerTable: "LIBRARYCOMPONENT"},
}

// libraryComponentRuleRelations reach the rules a library component references
// through its relation rows. The label they compose is the component's bare name,
// like the component's own RULE_OI, and the relation row reaches the component
// through a join instead of carrying one.
var libraryComponentRuleRelations = []ruleLabelRelation{
	{table: "LIBCOMP_X_RULE", ruleColumn: "REF_OI", joinsOwner: true},
}

// ruleLabelRelation is one validated edge from an owner row to a rule.
type ruleLabelRelation struct {
	table      string
	ruleColumn string
	// joinsOwner marks the relation rows whose label name comes from a joined row
	// rather than from the relation itself.
	joinsOwner bool
}

// labelRuleVersions holds the rules one composed name can point at, split by the
// owner version that holds them. current is what the version this mode selects
// holds; older is what only an older version this mode can still show held. A rule
// an older version held and the selected version holds again is current, because
// the newer holding is the live one.
type labelRuleVersions struct {
	current map[int64]bool
	older   map[int64]bool
}

// addCurrent records rules the owner version this mode selects holds.
func (rules *labelRuleVersions) addCurrent(ois ...int64) {
	if rules.current == nil {
		rules.current = map[int64]bool{}
	}
	for _, oi := range ois {
		if oi != 0 {
			rules.current[oi] = true
			delete(rules.older, oi)
		}
	}
}

// addOlder records rules only an older owner version held.
func (rules *labelRuleVersions) addOlder(ois ...int64) {
	for _, oi := range ois {
		if oi == 0 || rules.current[oi] {
			continue
		}
		if rules.older == nil {
			rules.older = map[int64]bool{}
		}
		rules.older[oi] = true
	}
}

// mergeRules folds another edge's findings into this one, keeping the split
// between the version this mode selects and the older ones it can still show.
func (rules *labelRuleVersions) mergeRules(other labelRuleVersions) {
	rules.addCurrent(other.currentOIs()...)
	rules.addOlder(other.olderOIs()...)
}

// currentOIs and olderOIs list each half in oi order.
func (rules labelRuleVersions) currentOIs() []int64 { return sortedRuleOIs(rules.current) }
func (rules labelRuleVersions) olderOIs() []int64   { return sortedRuleOIs(rules.older) }

// all returns every rule the name can point at, lowest oi first.
func (rules labelRuleVersions) all() []int64 {
	return uniqueInt64s(append(rules.currentOIs(), rules.olderOIs()...))
}

// sortedRuleOIs lists a rule set in oi order, so the same repository answers the
// same name with the same numbers in the same order.
func sortedRuleOIs(set map[int64]bool) []int64 {
	if len(set) == 0 {
		return nil
	}
	ois := make([]int64, 0, len(set))
	for oi := range set {
		ois = append(ois, oi)
	}
	sort.Slice(ois, func(i, j int) bool { return ois[i] < ois[j] })
	return ois
}

// describeComposedRuleName resolves a rule name the repository does not store to
// the rule that composes it. A rule's own stored name and a bare oi are tried
// before this is reached, so what `rule describe` answered for a library rule and
// for a number is untouched.
//
// An empty answer means the name composes to no rule here, and the caller's own
// not-found answer stands. A name several rules compose is refused with their
// numbers rather than resolved to whichever read first: the label came from a
// design state that was showing one of them, and only the caller knows which. The
// refusal says which number the version this mode selects holds, because the
// reader copied the label out of a state that was showing one particular rule and
// needs to know which one is current in order to choose.
func (s Store) describeComposedRuleName(ctx context.Context, name, mode string) (string, error) {
	if parseInt(name) != 0 {
		// A number is the rule's oi. The label
		// of a rule whose owner is named with digits still carries that owner's
		// word, so it is not reachable as a bare number either.
		return "", nil
	}
	rules, err := s.rulesByComposedLabel(ctx, name, mode)
	if err != nil {
		return "", err
	}
	ois := rules.all()
	hidden, err := s.rulesOutsideMode(ctx, name, mode, ois)
	if err != nil {
		return "", err
	}
	switch len(ois) {
	case 0:
		// Nothing this mode can show wears the name, but a published state can still
		// print a rule under it, so the hidden population answers: one rule is the one
		// rule the copied name can mean, and several are refused the way any ambiguous
		// name is.
		switch len(hidden) {
		case 0:
			return "", nil
		case 1:
			return strconv.FormatInt(hidden[0], 10), nil
		default:
			return "", notFoundf("%s", composedRuleAmbiguity(name, nil, hidden, nil))
		}
	case 1:
		return strconv.FormatInt(ois[0], 10), nil
	default:
		return "", notFoundf("%s", composedRuleAmbiguity(name, ois, hidden, rules.currentOIs()))
	}
}

// rulesOutsideMode reads the rules that wear this name only in a version the mode
// cannot show, which is the population a refusal still has to name and the only
// answer a name this mode shows no rule for can have.
//
// A design state reaches a component's rules through whichever version of the
// owner its closure landed on, and an approved read of the repository can publish a
// state whose component rows come from a version that never got approval: an
// approved application state can show a component whose approved version holds a
// different rule than the version that state shows, or whose owner has no approved
// version at all. A reader who copied the label out of such a state copied one of
// those rules, so a refusal listing only the approved version's rules would say
// "composed by N rules" and leave the copied one out.
//
// The every-version population is the same edges read in latest mode, which shows
// every version whatever its approval, so what it adds is a rule the very same
// owner wore under the very same name and nothing else. A name this mode resolves to
// one shown rule needs no widening to answer it, and does not take it: the rule the
// mode can show is the rule the mode is being asked about.
func (s Store) rulesOutsideMode(ctx context.Context, name, mode string, shown []int64) ([]int64, error) {
	if designmodel.VersionMode(mode) != designmodel.ModeApproved {
		return nil, nil
	}
	every, err := s.rulesByComposedLabel(ctx, name, string(designmodel.ModeLatest))
	if err != nil {
		return nil, err
	}
	var hidden []int64
	for _, oi := range every.all() {
		if !containsInt64(shown, oi) {
			hidden = append(hidden, oi)
		}
	}
	return hidden, nil
}

// composedRuleAmbiguity words the refusal of a name more than one rule composes.
// The candidate numbers stay in one parenthesised list, which is how a caller
// reads them back; the clause after it sorts them by the owner version that holds
// them, so a reader who copied the label out of a state can tell the rule this mode
// selects from one an older version held and from one only a version this mode will
// not show carries.
func composedRuleAmbiguity(name string, shown, hidden, current []int64) string {
	ois := uniqueInt64s(append(append([]int64{}, shown...), hidden...))
	held, older, outside := []int64{}, []int64{}, []int64{}
	for _, oi := range ois {
		switch {
		case containsInt64(current, oi):
			held = append(held, oi)
		case containsInt64(hidden, oi):
			outside = append(outside, oi)
		default:
			older = append(older, oi)
		}
	}
	return fmt.Sprintf("rule name %q is composed by %d rules that store no name (oi %s)%s, so it names no single rule; describe the one you mean by its oi",
		name, len(ois), numberList(ois), composedRuleAmbiguityMark(held, older, outside))
}

// composedRuleAmbiguityMark sorts a refused name's candidates by the owner version
// that holds them, naming the rule the mode selects, the rules an older shown
// version held, and the rules only a version the mode hides carries. Each group is
// only mentioned when it has a rule in it, because a refusal that names a group the
// reader has no rule in teaches nothing.
func composedRuleAmbiguityMark(held, older, outside []int64) string {
	olderText := fmt.Sprintf("oi %s only by an older version of the same owner", numberList(older))
	outsideText := fmt.Sprintf("oi %s only by a version of the same owner this mode does not show", numberList(outside))
	switch {
	case len(held) > 0 && len(outside) > 0 && len(older) > 0:
		return fmt.Sprintf("; oi %s is held by the version this mode selects, %s, and %s", numberList(held), olderText, outsideText)
	case len(held) > 0 && len(outside) > 0:
		return fmt.Sprintf("; oi %s is held by the version this mode selects and %s", numberList(held), outsideText)
	case len(held) > 0 && len(older) > 0:
		return fmt.Sprintf("; oi %s is held by the version this mode selects and %s", numberList(held), olderText)
	case len(held) > 0:
		return fmt.Sprintf("; oi %s is held by the version this mode selects", numberList(held))
	case len(outside) > 0 && len(older) > 0:
		return fmt.Sprintf("; none of them is held by the version this mode selects: %s, %s", olderText, outsideText)
	case len(outside) > 0:
		return "; none of them is held by the version this mode selects, only by a version of the same owner this mode does not show"
	case len(older) > 0:
		return "; none of them is held by the version this mode selects, only by older versions of the same owner"
	}
	return ""
}

// numberList joins rule numbers the way a caller reads them back.
func numberList(ois []int64) string {
	parts := make([]string, 0, len(ois))
	for _, oi := range ois {
		parts = append(parts, strconv.FormatInt(oi, 10))
	}
	return strings.Join(parts, ", ")
}

// containsInt64 reports whether a sorted or unsorted list holds the number.
func containsInt64(list []int64, oi int64) bool {
	for _, value := range list {
		if value == oi {
			return true
		}
	}
	return false
}

// rulesByComposedLabel returns the rules whose composed label equals the argument,
// split by the owner version that holds them.
//
// A rule that carries a stored name of its own is not in the population. A design
// state calls such a rule by that name and composes a label only for one that has
// none, so accepting a composed name for a named rule would answer a name nothing
// ever showed the reader.
func (s Store) rulesByComposedLabel(ctx context.Context, label, mode string) (labelRuleVersions, error) {
	candidates, scope, err := s.composedLabelCandidates(ctx, label, mode)
	if err != nil || len(candidates.all()) == 0 {
		return labelRuleVersions{}, err
	}
	ois, err := s.unnamedRuleOIs(ctx, candidates.all())
	if err != nil || len(ois) == 0 {
		return labelRuleVersions{}, err
	}
	labels, err := s.RuleLabels(ctx, ois, scope)
	if err != nil {
		return labelRuleVersions{}, err
	}
	var rules labelRuleVersions
	for _, oi := range candidates.currentOIs() {
		if labels[oi] == label {
			rules.addCurrent(oi)
		}
	}
	for _, oi := range candidates.olderOIs() {
		if labels[oi] == label {
			rules.addOlder(oi)
		}
	}
	return rules, nil
}

// composedLabelCandidates reads the owner rows a composed name could name and
// returns the rules those rows point at, with the owner populations RuleLabels
// needs in order to resolve a component owner's number. Every rule is a candidate,
// not a match: RuleLabels decides the match from the same composition a design
// state publishes.
func (s Store) composedLabelCandidates(ctx context.Context, label, mode string) (labelRuleVersions, RuleLabelScope, error) {
	scope := emptyRuleLabelScope()
	var rules labelRuleVersions
	direct, err := s.rulesOfNamedOwners(ctx, label, mode, scope)
	if err != nil {
		return labelRuleVersions{}, scope, err
	}
	rules.mergeRules(direct)
	components, err := s.rulesOfComponentOwners(ctx, label, mode, scope)
	if err != nil {
		return labelRuleVersions{}, scope, err
	}
	rules.mergeRules(components)
	relations, err := s.rulesOfLibraryRelations(ctx, label, mode, scope)
	if err != nil {
		return labelRuleVersions{}, scope, err
	}
	rules.mergeRules(relations)
	return rules, scope, nil
}

// rulesOfNamedOwners reads the rules the rows that carry this very name point at,
// for every word that names such a row. It also proves the owner numbers those rows
// are, which is how a component label can resolve an owner number later.
func (s Store) rulesOfNamedOwners(ctx context.Context, label, mode string, scope RuleLabelScope) (labelRuleVersions, error) {
	var rules labelRuleVersions
	for _, edge := range ruleLabelNameEdges {
		owner, found := strings.CutPrefix(label, edge.word)
		if !found || owner == "" {
			continue
		}
		held, err := s.rulesNamedByOwner(ctx, edge.ownerTable, edge.ruleColumn, owner, mode, scope)
		if err != nil {
			return labelRuleVersions{}, err
		}
		rules.mergeRules(held)
	}
	return rules, nil
}

// rulesOfComponentOwners reads the rules the component rows of the owners this
// label names point at, one read set per component word.
func (s Store) rulesOfComponentOwners(ctx context.Context, label, mode string, scope RuleLabelScope) (labelRuleVersions, error) {
	var rules labelRuleVersions
	for _, edge := range ruleLabelComponentEdges {
		owner, found := strings.CutPrefix(label, edge.word)
		if !found || owner == "" {
			continue
		}
		versions, err := s.ruleOwnerVersions(ctx, edge.ownerTable, owner, mode)
		if err != nil {
			return labelRuleVersions{}, err
		}
		scope.noteRuleOwners(edge.ownerTable, ownerNumbers(versions))
		held, err := s.rulesOfComponents(ctx, edge.ownerTable, versions)
		if err != nil {
			return labelRuleVersions{}, err
		}
		rules.mergeRules(held)
	}
	return rules, nil
}

// rulesOfLibraryRelations reads the rules a library component's relation rows
// reference. Only a name with no word in front of it can be a library component's
// own name, which is the only label those rows compose.
func (s Store) rulesOfLibraryRelations(ctx context.Context, label, mode string, scope RuleLabelScope) (labelRuleVersions, error) {
	if !composedLabelIsBareName(label) {
		return labelRuleVersions{}, nil
	}
	versions, err := s.ruleOwnerVersions(ctx, "LIBRARYCOMPONENT", label, mode)
	if err != nil {
		return labelRuleVersions{}, err
	}
	scope.noteRuleOwners("LIBRARYCOMPONENT", ownerNumbers(versions))
	var rules labelRuleVersions
	for _, relation := range libraryComponentRuleRelations {
		held, err := s.rulesOfRelations(ctx, relation, versions)
		if err != nil {
			return labelRuleVersions{}, err
		}
		rules.mergeRules(held)
	}
	return rules, nil
}

// composedLabelIsBareName reports whether the argument could be an owner's own
// name rather than a labelled one, which is the only shape a relation row composes.
func composedLabelIsBareName(label string) bool {
	for _, edge := range ruleLabelNameEdges {
		if edge.word != "" && strings.HasPrefix(label, edge.word) {
			return false
		}
	}
	for _, edge := range ruleLabelComponentEdges {
		if strings.HasPrefix(label, edge.word) {
			return false
		}
	}
	return true
}

// emptyRuleLabelScope returns a scope with no resolved owners, which every
// owner-side read adds to as it proves a row.
func emptyRuleLabelScope() RuleLabelScope {
	return RuleLabelScope{
		MessageOIs:          map[int64]bool{},
		PageTemplateOIs:     map[int64]bool{},
		LibraryComponentOIs: map[int64]bool{},
	}
}

// noteRuleOwners records the table that answered for these owner numbers, so
// RuleLabels resolves them inside the population this read proved and nowhere
// else.
func (scope RuleLabelScope) noteRuleOwners(table string, ois []int64) {
	set := scope.MessageOIs
	switch table {
	case "PAGETEMPLATE":
		set = scope.PageTemplateOIs
	case "LIBRARYCOMPONENT":
		set = scope.LibraryComponentOIs
	}
	for _, oi := range ois {
		if oi != 0 {
			set[oi] = true
		}
	}
}

// ownerNumbers lists owner numbers in a stable order, so repeated lookups issue
// the same reads in the same order.
func ownerNumbers(versions map[int64][]int64) []int64 {
	ois := make([]int64, 0, len(versions))
	for oi := range versions {
		ois = append(ois, oi)
	}
	sort.Slice(ois, func(i, j int) bool { return ois[i] < ois[j] })
	return ois
}

// selectedVersion is the version the mode selects for one owner: the newest of the
// versions that read returned, which is the newest approved version in approved
// mode and the newest version otherwise.
func selectedVersion(versions map[int64][]int64, oi int64) int64 {
	var best int64
	for _, version := range versions[oi] {
		if version > best {
			best = version
		}
	}
	return best
}

// rulesNamedByOwner reads the rules the versions of one owner table point at by the
// name the composed label carries, keeping the rule of the version this mode
// selects apart from the rules only an older version pointed at. It proves the
// owner numbers it read, which is how a component word can resolve its owner
// number later. A repository without that table has no labels of that family,
// which is the same answer RuleLabels gives.
func (s Store) rulesNamedByOwner(ctx context.Context, table, ruleColumn, name, mode string, scope RuleLabelScope) (labelRuleVersions, error) {
	var rules labelRuleVersions
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return rules, err
	}
	rows, err := s.ruleLabelOwnerRows(ctx, table, []string{"OI", "VERSION", ruleColumn}, name, mode)
	if err != nil {
		return labelRuleVersions{}, err
	}
	selected := map[int64]int64{}
	for _, row := range rows {
		oi, version := parseInt(row.Text("OI")), parseInt(row.Text("VERSION"))
		if oi == 0 {
			continue
		}
		if version > selected[oi] {
			selected[oi] = version
		}
	}
	scope.noteRuleOwners(table, ownerNumbers(versionsOf(selected)))
	for _, row := range rows {
		rule := parseInt(row.Text(ruleColumn))
		if rule == 0 {
			continue
		}
		oi, version := parseInt(row.Text("OI")), parseInt(row.Text("VERSION"))
		if version == selected[oi] {
			rules.addCurrent(rule)
			continue
		}
		rules.addOlder(rule)
	}
	return rules, nil
}

// versionsOf turns an owner-to-selected-version map into the owner set it proves.
func versionsOf(selected map[int64]int64) map[int64][]int64 {
	versions := make(map[int64][]int64, len(selected))
	for oi, version := range selected {
		versions[oi] = []int64{version}
	}
	return versions
}

// ruleOwnerVersions reads the owner rows a component or relation label names: every
// version of each owner this mode can show. The set matters twice over. A
// component's rules are stored per owner version, so the version this mode selects
// says which component rows are current; and a rule an older version of the same
// owner held still wears the same label, which is why a design state can print two
// rules under one name.
func (s Store) ruleOwnerVersions(ctx context.Context, table, name, mode string) (map[int64][]int64, error) {
	versions := map[int64][]int64{}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return versions, err
	}
	rows, err := s.ruleLabelOwnerRows(ctx, table, []string{"OI", "VERSION"}, name, mode)
	if err != nil {
		return versions, err
	}
	seen := map[int64]map[int64]bool{}
	for _, row := range rows {
		oi, version := parseInt(row.Text("OI")), parseInt(row.Text("VERSION"))
		if oi == 0 || seen[oi][version] {
			continue
		}
		if seen[oi] == nil {
			seen[oi] = map[int64]bool{}
		}
		seen[oi][version] = true
		versions[oi] = append(versions[oi], version)
	}
	for oi := range versions {
		sort.Slice(versions[oi], func(i, j int) bool { return versions[oi][i] < versions[oi][j] })
	}
	return versions, nil
}

// rulesOfComponents reads the rules the component rows of these owners point at.
//
// A component row belongs to one version of one owner, in one table, and the row
// says both: OWNER_TN names the table and OWNER_VERSION the version. The version
// decides whether the rule is the one this mode selects or only an older version's.
// The table decides what a rule *list* can prove: the list rows name their owner's
// number but not which table that owner is in, and the three owner tables hand out
// the same numbers, so only a component row of the table this label words proves a
// list. A component row's own RULE_OI is scoped by the owner number alone, because
// that is how the composition reads it - it words the number from whichever table the
// application proves, so a rule a same-numbered row of another table holds does wear
// this label, and the published states print it that way.
//
// A component row carries its own rule in RULE_OI and, in MANYRULE_OI, the id of a
// rule list. That id is not a rule: it is the OI of the COMPONENT_X_RULE rows that
// hold the list's rules, and a list id that happens to equal the OI of an unrelated
// rule would otherwise answer that unrelated rule. Requiring the join gives up no
// rule, while a component row can name a list with no rows at all.
func (s Store) rulesOfComponents(ctx context.Context, ownerTable string, versions map[int64][]int64) (labelRuleVersions, error) {
	var rules labelRuleVersions
	tableNumber, known := componentRuleOwnerTables[ownerTable]
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !exists || !known || len(versions) == 0 {
		return rules, err
	}
	rows, err := s.componentRowsOfOwners(ctx, ownerNumbers(versions))
	if err != nil {
		return labelRuleVersions{}, err
	}
	lists, err := s.componentRuleLists(ctx, ownerNumbers(versions))
	if err != nil {
		return labelRuleVersions{}, err
	}
	for _, row := range rows {
		owner := parseInt(row["OWNER_OI"])
		holdings, ok := versions[owner]
		if !ok {
			continue
		}
		version := parseInt(row["OWNER_VERSION"])
		if !containsInt64(holdings, version) {
			// A component row of a version this mode cannot show holds no rule this
			// reader could have seen under this owner's name.
			continue
		}
		current := version == selectedVersion(versions, owner)
		// A component row's own rule belongs to its owner's number, and the composition
		// resolves that number only in the table this row's OWNER_TN names. Rows of the
		// other tables stay in the candidate set here because a copied name's population is
		// the repository rather than one application's scope, and RuleLabels is what decides
		// the match: a rule another table's row holds does not compose this word.
		for _, rule := range nonZeroRule(parseInt(row["RULE_OI"])) {
			if current {
				rules.addCurrent(rule)
				continue
			}
			rules.addOlder(rule)
		}
		if parseInt(row["OWNER_TN"]) != tableNumber {
			// A rule list says its owner's number but not which table that owner is in,
			// and the numbers collide across the three. Only a component row of the table
			// this label names can prove a list, which is what stops a paragraph's list
			// from printing a page template's label.
			continue
		}
		held := lists[owner][parseInt(row["MANYRULE_OI"])]
		if current {
			rules.addCurrent(held...)
			continue
		}
		rules.addOlder(held...)
	}
	return rules, nil
}

// nonZeroRule turns a stored reference into a rule, or into nothing.
func nonZeroRule(oi int64) []int64 {
	if oi == 0 {
		return nil
	}
	return []int64{oi}
}

// componentRowsOfOwners reads every component row of these owners, in every version
// and every table, which is what lets one read answer for the current version and
// for the older ones the mode can still show.
func (s Store) componentRowsOfOwners(ctx context.Context, owners []int64) ([]map[string]string, error) {
	var rows []map[string]string
	for start := 0; start < len(owners); start += s.batchSize() {
		batch, err := s.ruleLabelEdgeRows(ctx, rowstore.LibraryRuleLabelRequest{
			Table:    "COMPONENT",
			Column:   "RULE_OI",
			Fields:   []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "RULE_OI", "MANYRULE_OI"},
			OwnerOIs: functionValues(owners[start:min(start+s.batchSize(), len(owners))]),
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, batch...)
	}
	return rows, nil
}

// componentRuleLists reads the rule lists the component rows of these owners name,
// keyed by owner and then by list id. The list id is COMPONENT_X_RULE.OI, which
// several rows share; a list no row of this owner carries is simply absent.
func (s Store) componentRuleLists(ctx context.Context, owners []int64) (map[int64]map[int64][]int64, error) {
	lists := map[int64]map[int64][]int64{}
	exists, err := s.tableExists(ctx, "COMPONENT_X_RULE")
	if err != nil || !exists {
		return lists, err
	}
	for start := 0; start < len(owners); start += s.batchSize() {
		rows, err := s.ruleLabelEdgeRows(ctx, rowstore.LibraryRuleLabelRequest{
			Table:    "COMPONENT_X_RULE",
			Column:   "RULE_OI",
			Fields:   []string{"OI", "OWNER_OI", "RULE_OI"},
			OwnerOIs: functionValues(owners[start:min(start+s.batchSize(), len(owners))]),
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			owner, list, rule := parseInt(row["OWNER_OI"]), parseInt(row["OI"]), parseInt(row["RULE_OI"])
			if owner == 0 || list == 0 || rule == 0 {
				continue
			}
			if lists[owner] == nil {
				lists[owner] = map[int64][]int64{}
			}
			lists[owner][list] = append(lists[owner][list], rule)
		}
	}
	return lists, nil
}

// rulesOfRelations reads the rules a relation table hangs off these owners, keeping
// the ones the selected owner version references apart from the ones only an older
// version this mode can still show referenced. A relation row of a version this
// mode cannot show names no rule the reader could have seen.
func (s Store) rulesOfRelations(ctx context.Context, relation ruleLabelRelation, versions map[int64][]int64) (labelRuleVersions, error) {
	var rules labelRuleVersions
	exists, err := s.tableExists(ctx, relation.table)
	if err != nil || !exists || len(versions) == 0 {
		return rules, err
	}
	versioned, err := s.tableHasColumn(ctx, relation.table, "OWNER_VERSION")
	if err != nil {
		return labelRuleVersions{}, err
	}
	fields := []string{relation.ruleColumn, "OWNER_OI"}
	if versioned {
		fields = append(fields, "OWNER_VERSION")
	}
	if relation.joinsOwner {
		// The joined read carries the owner's name beside the reference, and the
		// adapter transports exactly the fields it selected.
		fields = append(fields, "NAME")
	}
	pending := ownerNumbers(versions)
	var rows []map[string]string
	for start := 0; start < len(pending); start += s.batchSize() {
		batch, err := s.ruleLabelEdgeRows(ctx, rowstore.LibraryRuleLabelRequest{
			Table:       relation.table,
			Column:      relation.ruleColumn,
			Fields:      fields,
			LibraryJoin: relation.joinsOwner,
			OwnerOIs:    functionValues(pending[start:min(start+s.batchSize(), len(pending))]),
		})
		if err != nil {
			return labelRuleVersions{}, err
		}
		rows = append(rows, batch...)
	}
	for _, row := range rows {
		rule, owner := parseInt(row[relation.ruleColumn]), parseInt(row["OWNER_OI"])
		if rule == 0 {
			continue
		}
		if _, ok := versions[owner]; !ok {
			continue
		}
		version := parseInt(row["OWNER_VERSION"])
		if !versioned || version == selectedVersion(versions, owner) {
			rules.addCurrent(rule)
			continue
		}
		if containsInt64(versions[owner], version) {
			rules.addOlder(rule)
		}
	}
	return rules, nil
}

// ruleLabelEdgeRows runs one validated label-edge read and returns the fields it
// asked for, which is how both directions of a rule label reach the same rows.
func (s Store) ruleLabelEdgeRows(ctx context.Context, request rowstore.LibraryRuleLabelRequest) ([]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("rule label reads require the shared read model")
	}
	rows, _, err := s.readModel.LibraryRuleLabelOwners(ctx, request)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		values := make(map[string]string, len(request.Fields))
		for _, field := range request.Fields {
			values[field] = row.Text(field)
		}
		result = append(result, values)
	}
	return result, nil
}

// ruleLabelOwnerRows reads one owner table's versions as the command's mode can
// show them, which is the population of owner rows a design state could compose a
// label from.
func (s Store) ruleLabelOwnerRows(ctx context.Context, table string, fields []string, name, mode string) ([]designmodel.ScalarReadRow, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("rule label owner reads require the shared read model")
	}
	rows, _, err := s.readModel.RuleLabelOwnerHistoryRows(ctx, table, fields, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// unnamedRuleOIs keeps the candidates that carry no name in any version. A
// candidate with no rule row at all is a dangling edge and goes with them.
func (s Store) unnamedRuleOIs(ctx context.Context, ois []int64) ([]int64, error) {
	seen, named := map[int64]bool{}, map[int64]bool{}
	for start := 0; start < len(ois); start += s.batchSize() {
		rows, err := s.libraryRuleRows(ctx, rowstore.Projection{
			Fields:    []string{"OI", "NAME"},
			Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(ois[start:min(start+s.batchSize(), len(ois))])}},
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			oi := parseInt(row["OI"])
			if oi == 0 {
				continue
			}
			seen[oi] = true
			if strings.TrimSpace(row["NAME"]) != "" {
				named[oi] = true
			}
		}
	}
	var result []int64
	for _, oi := range ois {
		if seen[oi] && !named[oi] {
			result = append(result, oi)
		}
	}
	return result, nil
}
