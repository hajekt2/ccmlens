package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.DescriptionReader = (*Store)(nil)

// descriptionLookup is constructed before any metadata query or SQL text. It
// admits only the two lookup fields, even if another column exists in the
// catalog. Physical optional columns remain a runtime fact.
type descriptionLookup struct{ table, field, alias string }

func newDescriptionLookup(schema *catalog.Catalog, table, field string) (descriptionLookup, error) {
	if schema == nil {
		return descriptionLookup{}, fmt.Errorf("description lookup requires a catalog")
	}
	definition, ok := schema.Table(table)
	if !ok {
		return descriptionLookup{}, fmt.Errorf("unsupported description table %q", table)
	}
	if _, ok := definition.Column(field); !ok || (field != "OI" && field != "NAME") {
		return descriptionLookup{}, fmt.Errorf("unsupported %s lookup field %q", table, field)
	}
	// FROM aliases appear in provider diagnostics, so each family keeps a fixed
	// alias. Other catalog tables use the default alias; no caller-supplied
	// alias enters SQL.
	alias := "description"
	switch table {
	case "FORM_FIELD", "EDITABLE_PROPERTY", "HYPERLINK_ANCHOR", "E_VARIABLE",
		"USER_ENCODING", "CAMPAIGN", "PAGETEMPLATE", "E_TEMPLATE":
		alias = ""
	case "BANNER_PAGE":
		alias = "bannerpage"
	case "BIN_CONTENTS":
		alias = "bincontent"
	case "CASCADING_STYLE":
		alias = "cascadingstyle"
	case "DESIGN_LAYER":
		alias = "designlayer"
	case "INSERT_DEVICE":
		alias = "inserter"
	case "METADATA":
		alias = "metadata"
	case "NAMED_COLOR":
		alias = "namedcolor"
	case "OUTDEV":
		alias = "outdev"
	case "E_LIBSEARCHKEY":
		alias = "searchkey"
	case "E_BARCODE":
		alias = "barcode"
	case "FONTFACE":
		alias = "face"
	case "STYLES", "STYLE_SHEET":
		alias = "style"
	}
	return descriptionLookup{table: table, field: field, alias: alias}, nil
}

func (store *Store) ReadDescription(ctx context.Context, table, field string, value any, approved bool) (rowstore.PhysicalRow, uint64, error) {
	row, _, n, err := store.ReadOrderedDescription(ctx, table, field, value, approved)
	return row, n, err
}

func (store *Store) ReadOrderedDescription(ctx context.Context, table, field string, value any, approved bool) (rowstore.PhysicalRow, []string, uint64, error) {
	lookup, err := newDescriptionLookup(store.catalog, table, field)
	if err != nil {
		return nil, nil, 0, err
	}
	// Named headers require VERSION/status without a schema probe. Support
	// headers instead discover their optional physical columns on every lookup.
	present := map[string]bool{"VERSION": true, "VERSION_STATUS": true, "OI": true}
	statements := uint64(1)
	switch table {
	case "FORM_FIELD", "EDITABLE_PROPERTY", "HYPERLINK_ANCHOR", "E_VARIABLE":
	default:
		columns, err := store.client.Describe(ctx, lookup.table)
		statements++
		if err != nil {
			return nil, nil, 1, err
		}
		present = make(map[string]bool, len(columns))
		for _, column := range columns {
			present[strings.ToUpper(column.Name)] = true
		}
	}

	// This is a FROM alias, not a SELECT-column alias. SELECT * keeps the
	// physical columns without Access self-column aliases.
	alias := lookup.alias
	q := store.config.QuoteIdentifier
	from := store.config.TableName(lookup.table) + " " + alias
	prefix := alias + "."
	if alias == "" {
		// Keep provider diagnostics and physical spelling for these headers.
		// Identifiers already passed catalog validation above.
		q = func(field string) string { return field }
		prefix, from = "", store.config.TableName(lookup.table)
	}
	where := prefix + q(lookup.field) + " = " + store.config.Parameter(1)
	if approved && present["VERSION_STATUS"] {
		where += " and " + prefix + q("VERSION_STATUS") + " = " + fmt.Sprint(rowstore.ApprovedVersionStatus)
	}
	order := prefix + q("NAME")
	if present["VERSION"] {
		order = prefix + q("VERSION") + " desc"
	}
	if present["OI"] {
		order += ", " + prefix + q("OI")
	}
	query := "select " + store.config.TopClause(1) + "* from " + from + " where " + where + " order by " + order + store.config.LimitSuffix(1)
	var columns []string
	rows, err := store.readFamilyPhysicalRows(ctx, lookup.table, query, nil, alias == "", &columns, value)
	if err != nil || len(rows) == 0 {
		return nil, columns, statements, err
	}
	return rows[0], columns, statements, nil
}
