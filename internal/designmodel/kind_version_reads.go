package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// kindVersionOrder is the published order of every version history this build
// answers with: each object's identity together, its oldest stored VERSION
// first. A NAME that several objects share therefore reads as one history per
// object, in OI order, rather than interleaving two objects' versions.
var kindVersionOrder = []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}

// KindVersionHeader is one stored version of one object of a registered kind:
// the shared version header that every versioned object table carries under the
// same column names. It is a read-only projection that loads no CONTENT and no
// relation rows, and it is not a complete stored row.
type KindVersionHeader struct {
	Kind           string
	Table          string
	OI             int32
	Version        int32
	Name           rowstore.Value
	Status         rowstore.Value
	FolderOI       rowstore.Value
	CheckoutStatus rowstore.Value
	CheckoutUser   rowstore.Value
	Created        rowstore.Value
	LastEdited     rowstore.Value
	image          rowstore.Row
}

// Scalars interprets the stored header row for presentation. The header columns
// carry the same names in every versioned object table, so the scalar reader's
// column-generic spelling answers any registered kind the way it answers an
// application.
func (header KindVersionHeader) Scalars() ApplicationScalars {
	return InterpretApplication(header.image)
}

// kindVersionFields builds the projection a version history reads from the
// catalog, and refuses a table that cannot answer one before a
// statement runs. identityColumn is the column the read selects the identity
// by: OI once the identities are known, NAME while a name question still has
// to find them. The header columns are the set app versions already reads from
// APPLICATION, so that list stays in ApplicationHeaderColumns rather than
// gaining a copy per kind; a table that does not carry one of them in the
// catalog is read without it. CASCADING_STYLE is such a table: it records the
// check-out owner as CHECKOUTUSEROI only, so its history has no checkout_user
// to report rather than a column to invent.
func (model *Model) kindVersionFields(identity KindIdentity, identityColumn string) ([]string, error) {
	table, ok := model.catalog.Table(identity.Table)
	if !ok {
		return nil, fmt.Errorf("catalog has no table %q", identity.Table)
	}
	if table.Versioning != catalog.Versioned {
		return nil, fmt.Errorf("catalog table %s is %q, want a versioned object table", table.Name, table.Versioning)
	}
	// Every versioned object table is keyed by OI and VERSION, and both columns
	// have to be there to select, order and decode the history at all. Stored
	// order is not an answer: the read states ORDER BY OI, VERSION so a history
	// comes back oldest version first on every backend rather than in whatever
	// order the access method happens to visit the rows.
	for _, name := range []string{identityColumn, "OI", "VERSION"} {
		if _, ok := table.Column(name); !ok {
			return nil, fmt.Errorf("catalog table %s has no %s column to select %s versions by", table.Name, name, identity.Kind)
		}
	}
	var fields []string
	for _, name := range ApplicationHeaderColumns() {
		if _, ok := table.Column(name); ok {
			fields = append(fields, name)
		}
	}
	return fields, nil
}

// KindVersionsByName reads every stored version of every identity of one
// registered kind that carries this NAME, using the backend's name comparison
// rules. The NAME selects identities, not rows: the new spelling lives on the
// newer rows and the older rows keep the old
// spelling, so a history asked for by name answers with every version each
// matching identity stores, whatever NAME that version carried. Identities that
// share a NAME share the answer, ordered by OI and then VERSION; a caller
// holding one identity's OI reads that identity alone with KindVersionsByOI. A
// kind whose table stores no NAME is refused by that cause.
func (model *Model) KindVersionsByName(ctx context.Context, identity KindIdentity, name string) ([]KindVersionHeader, LoadStats, error) {
	return model.kindVersions(ctx, identity, "NAME", rowstore.TextValue(name))
}

// KindVersionsByOI reads every stored version of one object identity with the
// same projection and ordering as the name route. One OI names one identity, so
// this is how a caller reads the history of an object whose name it does not
// have, or whose name a second object shares.
func (model *Model) KindVersionsByOI(ctx context.Context, identity KindIdentity, oi int32) ([]KindVersionHeader, LoadStats, error) {
	return model.kindVersions(ctx, identity, "OI", rowstore.Int32Value(oi))
}

// scopeKindSubtype narrows a projection to the rows of one public identity of a
// shared physical table. The registry spells a selector either as an equality
// (a paragraph is MSGPAGETYPE 8) or as an exclusion (a page is not), so both
// readings stay one term and the identity read and the history read scope a
// shared table identically.
func scopeKindSubtype(projection *rowstore.Projection, selector *KindSubtypeSelector) {
	if selector == nil {
		return
	}
	term := rowstore.Term{Column: selector.Column, Values: []rowstore.Value{rowstore.Int32Value(selector.Value)}}
	if selector.Operator == "<>" {
		projection.Exclude = append(projection.Exclude, term)
		return
	}
	projection.Predicate = append(projection.Predicate, term)
}

// kindVersions is the one version-history read behind app versions and object
// versions, and it stays one transaction. It first selects the identities: the OI
// the caller holds, or the rows that carry the NAME, whose identities it then
// takes from those rows. A second selection in the same transaction reads every
// version each of those identities stores, because a rename leaves the older
// versions under the earlier spelling, and each spelling has to answer with all
// versions. Both selections carry the same field list and state the same order, so
// the answer's shape and sequence do not depend on a backend's access path, and
// the registry's subtype selector is a term of each, so a physical table that
// carries two public identities answers each one its own rows rather than
// through a new query per kind. The identity list needs no bound of its own
// because a NAME carries only a small number of identities.
func (model *Model) kindVersions(ctx context.Context, identity KindIdentity, identityColumn string, identityValue rowstore.Value) ([]KindVersionHeader, LoadStats, error) {
	fields, err := model.kindVersionFields(identity, identityColumn)
	if err != nil {
		return nil, LoadStats{}, err
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, LoadStats{}, fmt.Errorf("begin %s history read: %w", identity.Kind, err)
	}
	done := false
	defer func() {
		if !done {
			_ = tx.Rollback()
		}
	}()
	stage := "history"
	if identityColumn == "NAME" {
		stage = "identities"
	}
	selector := rowstore.Projection{
		Fields:    fields,
		Predicate: rowstore.Predicate{{Column: identityColumn, Values: []rowstore.Value{identityValue}}},
		Order:     kindVersionOrder,
	}
	scopeKindSubtype(&selector, identity.Subtype)
	rows, err := tx.ReadProjection(ctx, identity.Table, selector)
	stats := LoadStats{Batches: 1, RowsRead: len(rows), Statements: tx.Counters().Statements}
	if err != nil {
		return nil, stats, fmt.Errorf("read %s %s: %w", identity.Kind, stage, err)
	}
	if identityColumn == "NAME" {
		ois, err := kindVersionIdentities(rows)
		if err != nil {
			return nil, stats, err
		}
		if len(ois) == 0 {
			// No row of the kind carries the NAME, so the answer stays empty
			// and the caller reports not found.
			if err := tx.Rollback(); err != nil {
				return nil, stats, fmt.Errorf("finish %s history read: %w", identity.Kind, err)
			}
			done = true
			return nil, stats, nil
		}
		history := rowstore.Projection{
			Fields:    fields,
			Predicate: rowstore.Predicate{{Column: "OI", Values: ois}},
			Order:     kindVersionOrder,
		}
		scopeKindSubtype(&history, identity.Subtype)
		rows, err = tx.ReadProjection(ctx, identity.Table, history)
		stats.RowsRead += len(rows)
		stats.Statements = tx.Counters().Statements
		if err != nil {
			return nil, stats, fmt.Errorf("read %s history: %w", identity.Kind, err)
		}
	}
	// A history that selects nothing stays nil, the way every model read reports
	// an empty answer, so a caller can tell "no rows" from a row set.
	var result []KindVersionHeader
	for _, row := range rows {
		header, err := decodeKindVersion(identity, row)
		if err != nil {
			return nil, stats, err
		}
		result = append(result, header)
	}
	stats.RowsReturned = len(result)
	if err := tx.Rollback(); err != nil {
		return nil, stats, fmt.Errorf("finish %s history read: %w", identity.Kind, err)
	}
	done = true
	return result, stats, nil
}

// kindVersionIdentities spells the distinct object identities a selection of
// stored rows covers, in the order the selection returned them, for the history
// selection that follows. A renamed object appears here once however many
// spellings its versions carry.
func kindVersionIdentities(rows []rowstore.Row) ([]rowstore.Value, error) {
	var ois []rowstore.Value
	seen := make(map[int32]bool, len(rows))
	for _, row := range rows {
		oi, err := int32FromValue(row["OI"])
		if err != nil {
			return nil, fmt.Errorf("history identity OI: %w", err)
		}
		if seen[oi] {
			continue
		}
		seen[oi] = true
		ois = append(ois, rowstore.Int32Value(oi))
	}
	return ois, nil
}

// decodeKindVersion requires only the key columns. A versioned object may
// legitimately store no NAME: the inline rule a component owns keeps its header
// unnamed, and its history is still the answer to a question about that OI.
func decodeKindVersion(identity KindIdentity, row rowstore.Row) (KindVersionHeader, error) {
	oi, err := int32FromValue(row["OI"])
	if err != nil {
		return KindVersionHeader{}, fmt.Errorf("%s history OI: %w", identity.Kind, err)
	}
	version, err := int32FromValue(row["VERSION"])
	if err != nil {
		return KindVersionHeader{}, fmt.Errorf("%s history VERSION: %w", identity.Kind, err)
	}
	return KindVersionHeader{
		Kind: identity.Kind, Table: identity.Table,
		OI: oi, Version: version,
		Name: row["NAME"], Status: row["VERSION_STATUS"], FolderOI: row["FOLDER_OI"],
		CheckoutStatus: row["CHECKOUTSTATUS"], CheckoutUser: row["CHECKOUTUSER"],
		Created: row["EDIT_CREATED"], LastEdited: row["EDIT_LASTEDITED"],
		image: row,
	}, nil
}
