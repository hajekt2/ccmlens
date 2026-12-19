package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// contentSourceFragmentKind names the searchable slice a function's or rule's
// stored source contributes.
//
// One fragment per object: the body is a column rather than a CONTENT payload,
// so it arrives whole and carries no runs and no block markers. That is what
// keeps a match in it from naming a decoded run or claiming the literal
// locator those facts pay for, and it is why a `--variable` search reads no
// source at all.
const contentSourceFragmentKind = "source"

// contentSourceFamily is one code table whose stored source a search reads.
//
// Both families are named here rather than special-cased in the walk: the table
// says which repository table holds the text, which column of this repository's
// schema holds it, and which member of the published location names the object
// that owns it. The source column is resolved from the schema the repository
// physically has, which is how a supported older schema holding only CODETEXT or
// RULETEXT is searched by the same pass and one holding neither contributes an
// owner this reader never read.
type contentSourceFamily struct {
	kind       string
	table      string
	bodyColumn func(columns map[string]bool) string
	place      func(location *ContentTextLocation, owner ContentObjectLocation)
	count      func(inventory *ContentOwnerInventory, owners int)
}

// contentSourceFamilies are the code tables whose source a search reads, in the
// order a repository-wide search reports them: functions, then rules. The order
// is the read's, so a match list follows the repository rather than a map.
var contentSourceFamilies = []contentSourceFamily{
	{
		kind:       "function",
		table:      "EFUNCTION",
		bodyColumn: designmodel.FunctionSourceField,
		place: func(location *ContentTextLocation, owner ContentObjectLocation) {
			location.Function = &owner
		},
		count: func(inventory *ContentOwnerInventory, owners int) { inventory.Functions = &owners },
	},
	{
		kind:       "rule",
		table:      "LIBRARYRULE",
		bodyColumn: designmodel.LibraryRuleSourceField,
		place: func(location *ContentTextLocation, owner ContentObjectLocation) {
			location.Rule = &owner
		},
		count: func(inventory *ContentOwnerInventory, owners int) { inventory.Rules = &owners },
	},
}

// visitContentSourceOwners reports the stored source of every function and rule
// of the selected mode, and counts what it named.
//
// A function body and a rule condition are the text a designer writes to decide
// what the design says, and the compiled package already makes them searchable.
// The design repository keeps them outside the hierarchy this walk follows:
// nothing draws a function the way a document draws a page, and a rule hangs off
// owner columns the content walk does not read. So a match in one names its own
// object and no application. An inline rule stores no name, so its OI is the
// handle a caller follows, and `object describe --kind rule <oi>` names the object
// that owns the rule; this read does not follow that relation itself.
//
// The rows are not CONTENT payload rows, so they join no payload accounting:
// `accounting` keeps counting the payloads a search decoded, and these owners are
// counted in the inventory instead. They are not marked unreached either, because
// "no application draws it" is a statement about wording the hierarchy could have
// reached, and it never asked about this object. The two code counts are written
// here and nowhere else, so a search that leaves this pass unread publishes
// neither member and does not claim a search of a table it never opened.
//
// One statement per `codeSourceBatch` objects reads the family at the version the
// mode selects, in OI order, and hands each row over as it arrives: a repository
// holding many rules spools its matches while holding a batch of bodies, not the
// family. The text is normalized the way the design state normalizes a stored body,
// so the fragment a search returns is the body `app state --depth detailed` publishes for
// the same object.
func (source storeContentPayloadSource) visitContentSourceOwners(ctx context.Context, mode string,
	visit func(contentPayloadRow, decodedContentTextRow) error, inventory *ContentOwnerInventory) error {

	if visit == nil {
		// A `--variable` search asks which decoded runs reference the variable, and a
		// source column holds no runs. The accumulator leaves this nil for that
		// search, which is what keeps it from reading every body in the repository to
		// answer that none of them has runs.
		return nil
	}
	if source.store.readModel == nil {
		return fmt.Errorf("function and rule source reads require the shared read model")
	}
	for _, family := range contentSourceFamilies {
		exists, err := source.store.tableExists(ctx, family.table)
		if err != nil {
			return err
		}
		if !exists {
			continue
		}
		columns, err := source.store.tableColumnSet(ctx, family.table)
		if err != nil {
			return err
		}
		bodyColumn := family.bodyColumn(columns)
		if bodyColumn == "" {
			continue
		}
		owners := 0
		_, err = source.store.readModel.StreamCodeSourceRows(ctx, family.table, bodyColumn, designmodel.VersionMode(mode),
			func(row designmodel.CodeSourceRow) error {
				if row.OI == 0 || row.Version == 0 {
					return nil
				}
				owners++
				location := ContentTextLocation{OwnerKind: family.kind}
				family.place(&location, ContentObjectLocation{Name: row.Name, OI: row.OI, Version: row.Version})
				body := designmodel.NormalizeStoredSource(row.Source)
				return visit(contentPayloadRow{
					Location: location, OwnerOI: row.OI, OwnerVersion: row.Version, OwnerTable: family.table,
				}, decodedContentTextRow{status: "decoded", fragments: []ContentTextFragment{{
					Kind: contentSourceFragmentKind, Ordinal: 0, Text: body,
				}}})
			})
		if err != nil {
			return err
		}
		family.count(inventory, owners)
	}
	return nil
}
