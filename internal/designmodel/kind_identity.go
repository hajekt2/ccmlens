package designmodel

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
)

const (
	KindApplication         = "application"
	KindBannerPage          = "banner_page"
	KindBarcode             = "barcode"
	KindBinContent          = "bin_content"
	KindCampaign            = "campaign"
	KindCascadingStylesheet = "cascading_stylesheet"
	KindDataFile            = "data_file"
	KindDesignLayer         = "design_layer"
	KindDocument            = "document"
	KindEditableProperty    = "editable_property"
	KindEmpowerSettings     = "empower_settings"
	KindFormField           = "form_field"
	KindFunction            = "function"
	KindInserter            = "inserter"
	KindLanguage            = "language"
	KindLibraryComponent    = "library_component"
	KindLiveTheme           = "live_theme"
	KindMessageTemplate     = "message_template"
	KindNamedColor          = "named_color"
	KindOutputDevice        = "output_device"
	KindOutputQueue         = "output_queue"
	KindPage                = "page"
	KindPageTemplate        = "page_template"
	KindPaperType           = "paper_type"
	KindParagraph           = "paragraph"
	KindRegionalSettings    = "regional_settings"
	KindUserEncoding        = "user_encoding"
	KindRule                = "rule"
	KindSearchKey           = "search_key"
	KindSection             = "section"
	KindStylesheet          = "stylesheet"
	KindVariable            = "variable"
)

// KindSubtypeSelector distinguishes public identities that share one physical
// table.
type KindSubtypeSelector struct {
	Column   string
	Operator string
	Value    int32
}

// KindIdentity describes a public kind's physical identity. Aliases resolve
// names only.
type KindIdentity struct {
	Kind           string
	Table          string
	Aliases        []string
	Subtype        *KindSubtypeSelector
	TableNumber    int
	HasTableNumber bool
}

var kindIdentityRegistry = []KindIdentity{
	{Kind: KindApplication, Table: "APPLICATION", Aliases: []string{"APPLICATION"}},
	{Kind: KindBannerPage, Table: "BANNER_PAGE", Aliases: []string{"BANNER_PAGE"}},
	{Kind: KindBarcode, Table: "E_BARCODE", Aliases: []string{"E_BARCODE"}},
	{Kind: KindBinContent, Table: "BIN_CONTENTS", Aliases: []string{"BIN_CONTENTS"}},
	{Kind: KindCampaign, Table: "CAMPAIGN", Aliases: []string{"CAMPAIGN"}},
	{Kind: KindCascadingStylesheet, Table: "CASCADING_STYLE", Aliases: []string{"CASCADING_STYLE"}},
	{Kind: KindDataFile, Table: "EX_DATAFILE", Aliases: []string{"DATA_FILE", "EX_DATAFILE"}},
	{Kind: KindDesignLayer, Table: "DESIGN_LAYER", Aliases: []string{"DESIGN_LAYER"}},
	{Kind: KindDocument, Table: "DOCUMENT", Aliases: []string{"DOCUMENT"}},
	{Kind: KindEditableProperty, Table: "EDITABLE_PROPERTY", Aliases: []string{"EDITABLE_PROPERTY"}},
	{Kind: KindEmpowerSettings, Table: "EMPOWER_SETTINGS", Aliases: []string{"EMPOWER_SETTINGS"}},
	{Kind: KindFormField, Table: "FORM_FIELD", Aliases: []string{"FORM_FIELD"}},
	{Kind: KindFunction, Table: "EFUNCTION", Aliases: []string{"FUNCTION", "EFUNCTION"}},
	{Kind: KindInserter, Table: "INSERT_DEVICE", Aliases: []string{"INSERT_DEVICE"}},
	{Kind: KindLanguage, Table: "E_LANGUAGE", Aliases: []string{"LANGUAGE", "E_LANGUAGE"}},
	{Kind: KindLibraryComponent, Table: "LIBRARYCOMPONENT", Aliases: []string{"LIBRARYCOMPONENT"}},
	{Kind: KindLiveTheme, Table: "LIVE_THEME", Aliases: []string{"LIVE_THEME"}},
	{Kind: KindMessageTemplate, Table: "E_TEMPLATE", Aliases: []string{"E_TEMPLATE"}},
	{Kind: KindNamedColor, Table: "NAMED_COLOR", Aliases: []string{"NAMED_COLOR"}},
	{Kind: KindOutputDevice, Table: "OUTDEV", Aliases: []string{"OUTDEV"}},
	{Kind: KindOutputQueue, Table: "OUTPUT_QUEUE", Aliases: []string{"OUTPUT_QUEUE"}},
	{Kind: KindPage, Table: "MESSAGE", Aliases: []string{"PAGE"}, Subtype: &KindSubtypeSelector{Column: "MSGPAGETYPE", Operator: "<>", Value: 8}},
	{Kind: KindPageTemplate, Table: "PAGETEMPLATE", Aliases: []string{"PAGE_TEMPLATE", "PAGETEMPLATE"}},
	{Kind: KindPaperType, Table: "E_PAPERTYPE", Aliases: []string{"PAPER_TYPE", "E_PAPERTYPE"}},
	{Kind: KindParagraph, Table: "MESSAGE", Aliases: []string{"PARAGRAPH", "MESSAGE"}, Subtype: &KindSubtypeSelector{Column: "MSGPAGETYPE", Operator: "=", Value: 8}},
	{Kind: KindRegionalSettings, Table: "REGIONAL_SETTINGS", Aliases: []string{"REGIONAL_SETTINGS"}},
	{Kind: KindUserEncoding, Table: "USER_ENCODING", Aliases: []string{"USER_ENCODING"}},
	{Kind: KindRule, Table: "LIBRARYRULE", Aliases: []string{"LIBRARYRULE"}},
	{Kind: KindSearchKey, Table: "E_LIBSEARCHKEY", Aliases: []string{"E_LIBSEARCHKEY"}},
	{Kind: KindSection, Table: "SECTION", Aliases: []string{"SECTION"}},
	{Kind: KindStylesheet, Table: "STYLE_SHEET", Aliases: []string{"STYLE_SHEET"}},
	{Kind: KindVariable, Table: "E_VARIABLE", Aliases: []string{"VARIABLE", "E_VARIABLE"}},
}

func init() {
	if err := validateKindIdentities(kindIdentityRegistry, catalog.Current()); err != nil {
		panic(fmt.Errorf("invalid kind identity registry: %w", err))
	}
}

// Validate once, before any caller can resolve an ambiguous identity. Unknown
// table numbers are valid facts, not malformed entries.
func validateKindIdentities(identities []KindIdentity, schema *catalog.Catalog) error {
	kinds := make(map[string]bool)
	names := make(map[string]string)
	tables := make(map[string][]KindIdentity)
	for _, identity := range identities {
		if identity.Kind == "" || kinds[identity.Kind] {
			return fmt.Errorf("empty or duplicate canonical kind %q", identity.Kind)
		}
		kinds[identity.Kind] = true
		if _, ok := schema.Table(identity.Table); !ok {
			return fmt.Errorf("kind %q names nonexistent catalog table %q", identity.Kind, identity.Table)
		}
		for _, name := range append([]string{identity.Kind}, identity.Aliases...) {
			upper := strings.ToUpper(name)
			if upper == "" {
				return fmt.Errorf("kind %q has an empty alias", identity.Kind)
			}
			if owner, exists := names[upper]; exists && owner != identity.Kind {
				return fmt.Errorf("identity name %q is claimed by %q and %q", name, owner, identity.Kind)
			}
			names[upper] = identity.Kind
		}
		if selector := identity.Subtype; selector != nil {
			table, _ := schema.Table(identity.Table)
			if _, ok := table.Column(selector.Column); !ok || (selector.Operator != "=" && selector.Operator != "<>") {
				return fmt.Errorf("kind %q has an invalid subtype selector", identity.Kind)
			}
		}
		tables[identity.Table] = append(tables[identity.Table], identity)
	}
	for table, owners := range tables {
		if len(owners) < 2 {
			continue
		}
		if table != "MESSAGE" || len(owners) != 2 {
			return fmt.Errorf("unexpected physical-table overlap on %s", table)
		}
		for _, owner := range owners {
			operator := "<>"
			if owner.Kind == KindParagraph {
				operator = "="
			} else if owner.Kind != KindPage {
				return fmt.Errorf("unexpected MESSAGE owner %q", owner.Kind)
			}
			if owner.Subtype == nil || *owner.Subtype != (KindSubtypeSelector{Column: "MSGPAGETYPE", Operator: operator, Value: 8}) {
				return fmt.Errorf("MESSAGE page/paragraph overlap requires complementary subtype selectors")
			}
		}
	}
	return nil
}

// MatchesSubtype applies identity selection to an already decoded subtype.
// Callers keep their own decoder validity checks.
func (identity KindIdentity) MatchesSubtype(value int32) bool {
	if identity.Subtype == nil {
		return true
	}
	switch identity.Subtype.Operator {
	case "=":
		return value == identity.Subtype.Value
	case "<>":
		return value != identity.Subtype.Value
	default:
		return false
	}
}

// KindIdentityRegistry returns the 28 public and two reader-only identities with catalog-backed
// table numbers. The returned aliases and selectors are defensive copies.
func KindIdentityRegistry() []KindIdentity {
	identities := make([]KindIdentity, len(kindIdentityRegistry))
	for i, identity := range kindIdentityRegistry {
		identities[i] = resolvedKindIdentity(identity)
	}
	return identities
}

// KindIdentityForKind resolves only a canonical kind name. It does not
// resolve aliases.
func KindIdentityForKind(kind string) (KindIdentity, bool) {
	for _, identity := range kindIdentityRegistry {
		if identity.Kind == kind {
			return resolvedKindIdentity(identity), true
		}
	}
	return KindIdentity{}, false
}

// kindSystemIdentityFloor names the first identity a kind's table stores for a
// user object. A row below it is a system object: a variable below 500, a
// metadata item of identity 1 to 500, and a container view label below 501. A
// kind absent here stores no system identity, so every row of it is a user
// object.
var kindSystemIdentityFloor = map[string]int32{
	KindVariable:      firstUserVariableOI,
	"metadata":        501,
	"container_label": 501,
}

// KindFirstUserIdentity returns the first identity a kind's table stores for a
// user object, and whether the kind has such a floor. A caller that lists a
// kind reads it to leave system objects out.
func KindFirstUserIdentity(kind string) (int32, bool) {
	first, held := kindSystemIdentityFloor[strings.ToLower(strings.TrimSpace(kind))]
	return first, held
}

func resolvedKindIdentity(identity KindIdentity) KindIdentity {
	identity.Aliases = append([]string(nil), identity.Aliases...)
	if identity.Subtype != nil {
		subtype := *identity.Subtype
		identity.Subtype = &subtype
	}
	if table, ok := catalog.Current().Table(identity.Table); ok && table.TableNumber != nil {
		identity.TableNumber = *table.TableNumber
		identity.HasTableNumber = true
	}
	return identity
}
