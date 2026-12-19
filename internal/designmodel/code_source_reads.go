package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// codeSourceBatch bounds how many code objects one statement brings back.
//
// A repository-wide search reads the whole family of function bodies and rule
// conditions, and the families can be large. Their text is small next to that,
// so the bound is not there to keep a repository searchable; it is there so a
// search that answers one term never holds every body in the repository at once
// while it spools the matches it found. One batch is a few hundred kilobytes,
// and the walk reports each row as it arrives.
const codeSourceBatch = 2048

// CodeSourceRow is one function or rule of the selected mode: the identity a
// caller names its body by, and that body as stored text.
//
// The body arrives as text rather than as a stored value because the source
// column is a memo: `Text()` alone answers a Text column and leaves a memo
// unread, which would report a body that exists as an empty one. `scalarReadText`
// is the same read the function and rule scalars use, so the body this reports is
// the body a describe reports, and the identity columns keep their integer type.
type CodeSourceRow struct {
	OI      int64
	Version int64
	Name    string
	Source  string
}

// StreamCodeSourceRows hands every row of one code table's stored source to visit,
// at the version the mode selects, and stops only at the end of the family.
//
// The selection is the listing's, not the caller's: strict approval plus the
// newest selected VERSION per OI, which is what `object describe` and object
// discovery apply to the same two tables. A repository-wide search therefore
// answers with the bodies this mode publishes, and an approved search does not
// report a WIP-only function as part of the approved design.
//
// A version in the Trashcan is not part of the design a search answers about,
// so it is dropped from the history before the newest version per OI is chosen.
// The marker is the folder link: a version in the Trashcan keeps its approval
// or archive status, so a status test alone misses it. The exclusion is the
// port's `not_equal` term, the same one the unused-object read states, and it
// keeps a NULL folder: that is the root namespace for a function and the only
// folder an inline rule stores, which is what makes inline rules searchable at
// all. Dropping the folder filter would let a trashed version win over a live
// WIP version, so a history that still admits a trashed row selects it and
// reports wording that is in the Trashcan.
//
// There is no row bound. The published object-list bound exists so a listing fits
// on a screen; a search that stopped at it would answer a term held by a later
// row with nothing and call the repository searched. The rows come back in OI
// order `codeSourceBatch` at a time instead, because a search needs the whole
// family and holds only what it is matching now. Each OI selects one row, so an
// object-number cursor cannot split an object across two batches: `LIBRARYRULE`
// stores one row per OI, and every other code table reduces to the same one
// row per OI with the newest selected version winning.
//
// visit returns the caller's error, which is what lets a search stop walking the
// moment the answer is complete rather than reading bodies it will not report.
func (model *Model) StreamCodeSourceRows(ctx context.Context, table, bodyColumn string, mode VersionMode,
	visit func(CodeSourceRow) error) (LoadStats, error) {
	policy := mode.selection(SelectApprovedStrict)
	if policy == "" {
		return LoadStats{}, fmt.Errorf("unsupported code source mode %q", mode)
	}
	if visit == nil {
		return LoadStats{}, fmt.Errorf("%s code source read needs a visitor", table)
	}
	var total LoadStats
	// The first batch states no cursor, so no sentinel identity stands in for "from
	// the first object the repository holds"; a later batch starts at the last OI the
	// previous one reported and the read skips that one row, because the selection
	// gives each OI exactly one row.
	var resumed int64
	cursor := rowstore.Predicate(nil)
	// The mode's approval filter and the Trashcan exclusion together state which
	// stored rows this read may select, and each projection gets its own slice so a
	// second statement cannot write through the first one's backing array.
	outside := rowstore.Predicate{{
		Column:     "FOLDER_OI",
		Values:     []rowstore.Value{rowstore.Int32Value(TrashcanFolderOI())},
		Comparison: rowstore.MatchNotEqual,
	}}
	selected := append(rowstore.Predicate{}, policy.approvalPredicate(table, true, true)...)
	selected = append(selected, outside...)
	for {
		greatest := policy.greatestPerOI(table, true, true, false)
		// The candidate history decides the version an OI publishes, so it has
		// to hold the exclusion too: a history that still counts a Trashcan row
		// selects it as the greatest version and the outer filter then drops
		// the object rather than falling back to the newest live version.
		greatest.Predicate = append(append(rowstore.Predicate{}, greatest.Predicate...), outside...)
		projection := rowstore.Projection{
			Fields:    []string{"OI", "VERSION", "NAME", bodyColumn},
			Predicate: append(append(rowstore.Predicate{}, selected...), cursor...),
			Greatest:  greatest,
			Order:     []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}},
			Limit:     codeSourceBatch,
		}
		rows, stats, err := model.readIdentityProjection(ctx, table, projection)
		if err != nil {
			return total, err
		}
		addReferenceStats(&total, stats)
		last := resumed
		for _, row := range rows {
			oi, err := integerFromValue(row["OI"])
			if err != nil {
				return total, fmt.Errorf("%s code source OI: %w", table, err)
			}
			if oi <= last && resumed != 0 {
				// The cursor row, re-read because the port states a floor rather than
				// a strict bound.
				continue
			}
			version, err := integerFromValue(row["VERSION"])
			if err != nil {
				return total, fmt.Errorf("%s code source VERSION: %w", table, err)
			}
			last = oi
			total.RowsReturned++
			if err := visit(CodeSourceRow{
				OI: oi, Version: version, Name: scalarReadText(row["NAME"]), Source: scalarReadText(row[bodyColumn]),
			}); err != nil {
				return total, err
			}
		}
		if len(rows) < codeSourceBatch || last == resumed {
			// The family is read to the end: a short batch is the last one, and a batch
			// that advanced no past the cursor has nothing left to ask for.
			return total, nil
		}
		resumed = last
		cursor = rowstore.Predicate{{
			Column:     "OI",
			Values:     []rowstore.Value{rowstore.Int32Value(int32(last))},
			Comparison: rowstore.MatchAtLeast,
		}}
	}
}

// integerFromValue reads a stored identity column as an int64. The identity is
// what a search hit names, so a row whose number cannot be read is refused
// rather than reported as OI 0.
func integerFromValue(value rowstore.Value) (int64, error) {
	code, err := int32FromValue(value)
	if err != nil {
		return 0, err
	}
	return int64(code), nil
}
