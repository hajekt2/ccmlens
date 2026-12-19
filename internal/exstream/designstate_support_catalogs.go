package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/designstate"
)

// The two repository-wide catalogs a design state names beyond the objects the
// application's own closure reaches.
//
// A design is composed in languages and formatted by regional settings, and
// those are the repository's, not the application's: E_LANGUAGE and
// REGIONAL_SETTINGS can hold rows an application uses without referencing any.
// Reaching a language only through the content that names one, and a regional
// setting not at all, would make every package's language and locale objects
// read as right-only.
//
// A package carries all of them, because a package is built to compose in each:
// a package carries exactly its repository's approved E_LANGUAGE and
// REGIONAL_SETTINGS rows, at the same OIs and with the same names. The two
// classes are the same objects on both sides, which is the only reason to name
// them here.
//
// One rule serves every backend: the document names the rows the requested mode
// selects, so approved mode states the approved languages and regional settings
// and latest mode states the newest version of each. A package built "WIP for all
// users" therefore pairs against a latest-mode document and an approved build
// against an approved-mode one, without a second rule or a flag.
var designStateSupportCatalogs = []struct {
	// ObjectType is the contract's word, which is the class label a package
	// carries: "Language" and "Locale". ObjectTypeFromLabel makes the same two
	// words from those labels, and the word must stay the contract's own so the
	// conversion remains a no-op on it.
	ObjectType string
	// ModelKind is the repository identity whose table holds the rows. It is
	// separate from ObjectType because the contract speaks the package's word
	// for a regional setting while the repository calls the class
	// regional_settings.
	ModelKind string
}{
	{designstate.ObjectTypeLanguage, designmodel.KindLanguage},
	{designstate.ObjectTypeLocale, designmodel.KindRegionalSettings},
}

// designStateSupportCatalogBound is how many rows one catalog read may state, and
// it is the discovery projection's own ceiling rather than a number of this
// projection's choosing: one row more than this is a catalog the read cannot
// prove it named in full, and a document that silently published the prefix
// would read as a repository that has no languages past the bound.
const designStateSupportCatalogBound = designmodel.MaxObjectDiscoveryLimit

// designStateSupportCatalogs reads every language and regional setting the
// requested mode selects, as inventory entries the projection can emit.
//
// Both tables are small by construction - a design has a handful of languages
// and regional settings, not a handful of thousands - so one whole-table read
// per class is cheaper than a list of ids to ask about, and the bounded row
// count discovery enforces keeps it a bounded read rather than an enumeration.
// A catalog that fills the bound is refused rather than truncated: the read
// cannot tell a complete catalog from a prefix of one, and which of the two it
// is changes what the document claims.
func (s Store) designStateSupportCatalogs(ctx context.Context, mode string) ([]SnapshotInventoryItem, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("design-state support catalogs require the shared read model")
	}
	selectedMode := designmodel.ModeLatest
	if strings.ToLower(strings.TrimSpace(mode)) == string(designmodel.ModeApproved) {
		selectedMode = designmodel.ModeApproved
	}
	var items []SnapshotInventoryItem
	for _, catalog := range designStateSupportCatalogs {
		identity, ok := designmodel.KindIdentityForKind(catalog.ModelKind)
		if !ok {
			return nil, fmt.Errorf("design-state support catalog %q has no registered identity", catalog.ModelKind)
		}
		spec := ObjectDiscoverySpec{
			Kind: catalog.ObjectType, Table: identity.Table, NameColumn: "NAME",
			HasVersion: true, HasStatus: true,
		}
		identities, _, err := DiscoverObjects(ctx, s.readModel, spec, "", string(selectedMode),
			designStateSupportCatalogBound)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", identity.Table, err)
		}
		if len(identities) >= designStateSupportCatalogBound {
			return nil, fmt.Errorf("%s holds at least %d rows this mode selects and the bounded read stops there, so the document cannot state that it names them all",
				identity.Table, designStateSupportCatalogBound)
		}
		for _, row := range identities {
			item := SnapshotInventoryItem{Kind: catalog.ObjectType, Name: row.Name, OI: row.OI}
			if row.Version != nil {
				item.Version = *row.Version
			}
			if row.Status != nil {
				item.Status = VersionStatusLabel(*row.Status)
			}
			items = append(items, item)
		}
	}
	return items, nil
}
