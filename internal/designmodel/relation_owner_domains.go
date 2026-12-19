package designmodel

import (
	"fmt"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

// Owner domains are reader-specific declarations, not the broader structural
// reach of VersionOwnedRelations or package object types.
// Labels describe this relation's owner projection, not a global kind identity.
type RelationOwnerIdentity struct{ Table, Label string }
type RelationOwnerDomain struct {
	RelationTable, UnknownLabel string
	Owners                      []RelationOwnerIdentity
}

var relationOwnerDomains = []RelationOwnerDomain{
	{RelationTable: "OBJECT_X_METADATA", UnknownLabel: "metadata_owner", Owners: []RelationOwnerIdentity{
		{Table: "APPLICATION", Label: "application"},
		{Table: "OUTPUT_QUEUE", Label: "output_queue"},
		{Table: "MESSAGE", Label: "message"},
		{Table: "LIBRARYCOMPONENT", Label: "library_component"},
		{Table: "EFUNCTION", Label: "function"},
		{Table: "PAGETEMPLATE", Label: "page_template"},
		{Table: "SECTION", Label: "section"},
	}},
	{RelationTable: "COMPONENT", UnknownLabel: "component_owner", Owners: []RelationOwnerIdentity{
		{Table: "MESSAGE", Label: "message"},
		{Table: "LIBRARYCOMPONENT", Label: "library_component"},
		{Table: "PAGETEMPLATE", Label: "page_template"},
	}},
	{RelationTable: "MESSAGE_X_COMPMETA", Owners: []RelationOwnerIdentity{{Table: "MESSAGE", Label: "page"}}},
}

func init() {
	if err := validateRelationOwnerDomains(catalog.Current(), relationOwnerDomains); err != nil {
		panic(err)
	}
}

func RelationOwnerDomainForTable(table string) (RelationOwnerDomain, bool) {
	for _, domain := range relationOwnerDomains {
		if domain.RelationTable == table {
			domain.Owners = append([]RelationOwnerIdentity(nil), domain.Owners...)
			return domain, true
		}
	}
	return RelationOwnerDomain{}, false
}

// Tables returns a defensive TN-to-table view. Only this relation's declared
// owners are included, even when other tables have valid catalog numbers.
func (domain RelationOwnerDomain) Tables() map[string]string {
	view := domain.view()
	result := make(map[string]string, len(view.byTN))
	for number, entry := range view.byTN {
		result[number] = entry.table
	}
	return result
}

// Kind does not normalize a stored TN. Metadata callers trim their input;
// COMPONENT callers keep the untrimmed label.
func (domain RelationOwnerDomain) Kind(tn string) string {
	view := domain.view()
	if !view.polymorphic {
		return view.firstLabel
	}
	if entry, held := view.byTN[tn]; held {
		return entry.label
	}
	if tn == "" {
		return domain.UnknownLabel
	}
	return domain.UnknownLabel + "_" + tn
}

// ownerDomainView is what a domain's Tables and Kind answer, read once per
// domain. The catalog is compiled in and init validates every domain against it,
// so the polymorphic rule, the labels and the table numbers cannot change; a
// reader that names thousands of component owners asks this question once per
// name, and answering it from the catalog clones a table definition each time.
type ownerDomainView struct {
	polymorphic bool
	firstLabel  string
	byTN        map[string]ownerDomainViewEntry
}

type ownerDomainViewEntry struct{ label, table string }

var ownerDomainViews = buildOwnerDomainViews(catalog.Current(), relationOwnerDomains)

func buildOwnerDomainViews(schema *catalog.Catalog, domains []RelationOwnerDomain) map[string]ownerDomainView {
	views := make(map[string]ownerDomainView, len(domains))
	for _, domain := range domains {
		views[domain.RelationTable] = buildOwnerDomainView(schema, domain)
	}
	return views
}

func buildOwnerDomainView(schema *catalog.Catalog, domain RelationOwnerDomain) ownerDomainView {
	table, _ := schema.Table(domain.RelationTable)
	_, polymorphic := table.Column("OWNER_TN")
	view := ownerDomainView{polymorphic: polymorphic, byTN: make(map[string]ownerDomainViewEntry, len(domain.Owners))}
	for _, owner := range domain.Owners {
		if !polymorphic {
			view.firstLabel = owner.Label
			view.byTN[""] = ownerDomainViewEntry{label: owner.Label, table: owner.Table}
			continue
		}
		identity, _ := schema.Table(owner.Table)
		if identity.TableNumber == nil {
			continue
		}
		view.byTN[strconv.Itoa(*identity.TableNumber)] = ownerDomainViewEntry{label: owner.Label, table: owner.Table}
	}
	return view
}

func (domain RelationOwnerDomain) view() ownerDomainView {
	if view, held := ownerDomainViews[domain.RelationTable]; held {
		return view
	}
	return buildOwnerDomainView(catalog.Current(), domain)
}

func validateRelationOwnerDomains(schema *catalog.Catalog, domains []RelationOwnerDomain) error {
	relations := map[string]bool{}
	for _, domain := range domains {
		table, ok := schema.Table(domain.RelationTable)
		if !ok || relations[domain.RelationTable] || len(domain.Owners) == 0 {
			return fmt.Errorf("invalid owner domain for %s", domain.RelationTable)
		}
		relations[domain.RelationTable] = true
		for _, name := range []string{"OWNER_OI", "OWNER_VERSION"} {
			if _, ok := table.Column(name); !ok {
				return fmt.Errorf("owner domain %s lacks %s", domain.RelationTable, name)
			}
		}
		_, polymorphic := table.Column("OWNER_TN")
		if polymorphic && domain.UnknownLabel == "" || !polymorphic && len(domain.Owners) != 1 {
			return fmt.Errorf("invalid owner fallback/domain for %s", domain.RelationTable)
		}
		seen := map[string]bool{}
		for _, owner := range domain.Owners {
			identity, ok := schema.Table(owner.Table)
			if !ok || owner.Label == "" || seen[owner.Table] || identity.Versioning != catalog.Versioned {
				return fmt.Errorf("invalid owner %s for %s", owner.Table, domain.RelationTable)
			}
			seen[owner.Table] = true
			if polymorphic && identity.TableNumber == nil {
				return fmt.Errorf("owner %s for %s has unknown TN", owner.Table, domain.RelationTable)
			}
		}
	}
	return nil
}
