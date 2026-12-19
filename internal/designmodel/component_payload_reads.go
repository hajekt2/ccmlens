package designmodel

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ComponentPayload is one stored payload row, without version/owner selection
// or decoding. An unknown stored ordinal and empty non-NULL bytes remain
// visible.
type ComponentPayload struct {
	Table         string
	ComponentType int64
	Content       []byte
}

// ComponentPayloadSource distinguishes missing schema from an empty stream.
// NonNullRows counts selected rows, not the table's total physical population.
type ComponentPayloadSource struct {
	Table       string
	Exists      bool
	NonNullRows int64
}

type ComponentPayloadStats struct {
	RepositoryReadStats
	BytesRead int64
}

// VisitComponentPayloads streams every non-NULL component payload/history.
// The callback receives owned bytes. Retention/batching and report formatting
// belong to the projection. Reads use the configured pool rather than a separate snapshot
// or a transaction-consistent snapshot. Missing tables differ from empty ones.
func (model *Model) VisitComponentPayloads(ctx context.Context, visit func(ComponentPayload) error) ([]ComponentPayloadSource, ComponentPayloadStats, error) {
	var sources []ComponentPayloadSource
	stats := ComponentPayloadStats{}
	if err := ctx.Err(); err != nil {
		return sources, stats, err
	}
	if visit == nil {
		return sources, stats, fmt.Errorf("component payload census requires a callback")
	}
	for _, name := range []string{"COMPONENT", "LIBRARYCOMPONENT"} {
		exists, count, err := model.hasPhysicalTable(ctx, name)
		stats.Statements += count
		stats.PhysicalSchemaStatements += count
		if err != nil {
			return sources, stats, err
		}
		source := ComponentPayloadSource{Table: name, Exists: exists}
		if exists {
			traffic, err := model.store.StreamIntBlob(ctx, name, "COMPTYPE", "CONTENT", func(code int64, content []byte) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				return visit(ComponentPayload{Table: name, ComponentType: code, Content: content})
			})
			stats.addPooled(traffic.Statements, traffic.Rows)
			stats.RowsReturned += traffic.Rows
			stats.BytesRead += traffic.Bytes
			source.NonNullRows = int64(traffic.Rows)
			if err != nil {
				return sources, stats, err
			}
		}
		sources = append(sources, source)
	}
	if err := ctx.Err(); err != nil {
		return sources, stats, err
	}
	return sources, stats, nil
}

// ComponentOwner names an exact owner history, without current-version selection.
type ComponentOwner struct{ OI, Version, TN int64 }

// ComponentReadRow retains nullable scalars and the driver spelling of the
// component type. Content is owned by the caller. These are read-only values.
type ComponentReadRow struct {
	Owner                    ComponentOwner
	LanguageOI, Seq          int64
	ComponentType, LibraryOI string
	Content                  []byte
	stored                   rowstore.Row
}

// ComponentRows reads exact owner triples, library histories, or placements.
// required preserves the per-owner decoder's non-null integer scan contract.
func (model *Model) ComponentRows(ctx context.Context, table string, owners []ComponentOwner, types []int64, placements, required bool) ([]ComponentReadRow, LoadStats, error) {
	fields := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "LANGUAGE_OI", "SEQ_NUM", "COMPTYPE", "CONTENT"}
	keys := []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN"}
	textFields := []string{"COMPTYPE"}
	order := fields[:5]
	if table == "LIBRARYCOMPONENT" {
		fields = []string{"OI", "VERSION", "COMPTYPE", "CONTENT"}
		keys = fields[:2]
		order = keys
	} else if placements {
		fields = []string{"OWNER_OI", "OWNER_VERSION", "OWNER_TN", "SEQ_NUM", "LANGUAGE_OI", "LIBCOMP_OI"}
		textFields = []string{"LIBCOMP_OI"}
		order = fields[:5]
	}
	var result []ComponentReadRow
	var stats LoadStats
	for start := 0; start < len(owners); start += model.referenceBatchSize() {
		projection := rowstore.Projection{Fields: fields, TextFields: textFields}
		for _, field := range order {
			projection.Order = append(projection.Order, rowstore.OrderTerm{Column: field})
		}
		for _, owner := range owners[start:min(start+model.referenceBatchSize(), len(owners))] {
			var predicate rowstore.Predicate
			for i, value := range []int64{owner.OI, owner.Version, owner.TN}[:len(keys)] {
				if !variableReadLong(value) {
					return nil, stats, fmt.Errorf("component owner key is outside Long range")
				}
				predicate = append(predicate, rowstore.Term{Column: keys[i], Values: []rowstore.Value{rowstore.Int32Value(int32(value))}})
			}
			projection.Any = append(projection.Any, predicate)
		}
		if placements {
			projection.NonNull = []string{"LIBCOMP_OI"}
		}
		if len(types) != 0 {
			var values []rowstore.Value
			for _, code := range types {
				values = append(values, rowstore.Int32Value(int32(code)))
			}
			projection.Predicate = rowstore.Predicate{{Column: "COMPTYPE", Values: values}}
		}
		rows, count, err := model.store.ReadComponentProjection(ctx, table, projection, required)
		stats.Batches++
		stats.Statements += count
		stats.RowsRead += len(rows)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			integer := func(field string) int64 { value, _ := RelationLong(row[field]); return value }
			item := ComponentReadRow{stored: row, Owner: ComponentOwner{OI: integer(keys[0]), Version: integer(keys[1]), TN: integer("OWNER_TN")}, LanguageOI: integer("LANGUAGE_OI"), Seq: integer("SEQ_NUM"), ComponentType: row["COMPTYPE"].ReadText(), LibraryOI: row["LIBCOMP_OI"].ReadText()}
			item.Content, _ = row["CONTENT"].Blob()
			result = append(result, item)
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// ComponentInventory reads exact triples through the payload projection's
// cursor and scan contract. It does not select current named-owner versions.
func (model *Model) ComponentInventory(ctx context.Context, owners []rowstore.ComponentInventoryOwner) ([]ComponentScalarRow, LoadStats, error) {
	var result []ComponentScalarRow
	var stats LoadStats
	for start := 0; start < len(owners); start += model.referenceBatchSize() {
		rows, n, err := model.store.ReadComponentInventory(ctx, owners[start:min(start+model.referenceBatchSize(), len(owners))], false)
		stats.Batches++
		stats.Statements += n
		stats.RowsRead += len(rows)
		if err != nil {
			return nil, stats, err
		}
		result = append(result, componentScalarRows(rows)...)
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// CurrentComponentOwnerVersion preserves the latest component history lookup,
// independently of named-object selection and strict approved visibility.
func (model *Model) CurrentComponentOwnerVersion(ctx context.Context, oi int64, tn string) (int64, error) {
	rows, _, err := model.store.ReadComponentInventory(ctx, []rowstore.ComponentInventoryOwner{{OI: oi, TN: tn}}, true)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return ComponentScalarRow{fields: rows[0]}.Integer("OWNER_VERSION", false)
}

func (model *Model) ComponentUses(ctx context.Context, request rowstore.ComponentUsesRequest) ([]ComponentScalarRow, LoadStats, error) {
	rows, n, err := model.store.ReadComponentUses(ctx, request)
	return componentScalarRows(rows), LoadStats{Batches: 1, Statements: n, RowsRead: len(rows), RowsReturned: len(rows)}, err
}

// ComponentListOwner is one COMPONENT row that points at a component relation
// list, with the owner that row stores. COMPONENT has no object identity of its
// own, so the owner table number, owner OI, owner version and the component's
// position in its owner's composition are the component's identity.
type ComponentListOwner struct {
	ListOI                     int64
	OwnerTN                    string
	OwnerOI, OwnerVersion, Seq int64
}

// ComponentListOwners reads, for the list OIs of one component relation table
// (`COMPONENT_X_VAR` and its `MANYVAR_OI` are one pair), the components whose
// `pointer` column names each list. The pointer is the only stored fact that says
// which component holds a list row: a relation list is keyed by its own OI with
// the entry position in SEQ_NUM, so the component's position in its owner is an
// unrelated number and the two agree only when the list happens to start at that
// position. Lookup is by list OI, not OWNER_OI.
//
// A list row names no owner table and no owner version, so this read is what says
// whether its holder is a paragraph or page (a MESSAGE row), a library component
// or a page template, and which stored version of that owner holds the list. A
// list can be named by more than one component, each row holding the list at its
// own owner version. A list no component names returns no row, because nothing
// stored says who holds it.
//
// listOIs is deduplicated and read in bounded batches, so a caller that owns no
// rows issues no statement.
func (model *Model) ComponentListOwners(ctx context.Context, pointer string, listOIs []int64) ([]ComponentListOwner, LoadStats, error) {
	fields := []string{pointer, "OWNER_TN", "OWNER_OI", "OWNER_VERSION", "SEQ_NUM"}
	ids := referenceIDs(listOIs)
	var result []ComponentListOwner
	var stats LoadStats
	for start := 0; start < len(ids); start += model.referenceBatchSize() {
		batch := ids[start:min(start+model.referenceBatchSize(), len(ids))]
		values := make([]rowstore.Value, len(batch))
		for i, id := range batch {
			values[i] = rowstore.Int32Value(int32(id))
		}
		projection := rowstore.Projection{Fields: fields, TextFields: []string{"OWNER_TN"}, Predicate: rowstore.Predicate{{Column: pointer, Values: values}}}
		for _, field := range fields[1:] {
			projection.Order = append(projection.Order, rowstore.OrderTerm{Column: field})
		}
		projection.Order = append([]rowstore.OrderTerm{{Column: pointer}}, projection.Order...)
		rows, read, err := model.readIdentityProjection(ctx, "COMPONENT", projection)
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			list, err := RelationLong(row[pointer])
			if err != nil {
				return nil, stats, fmt.Errorf("component list pointer %s: %w", pointer, err)
			}
			owner, err := RelationLong(row["OWNER_OI"])
			if err != nil {
				return nil, stats, fmt.Errorf("component list owner: %w", err)
			}
			version, err := RelationLong(row["OWNER_VERSION"])
			if err != nil {
				return nil, stats, fmt.Errorf("component list owner version: %w", err)
			}
			seq, err := RelationLong(row["SEQ_NUM"])
			if err != nil {
				return nil, stats, fmt.Errorf("component list owner sequence: %w", err)
			}
			tn, _ := row["OWNER_TN"].Text()
			result = append(result, ComponentListOwner{ListOI: list, OwnerTN: strings.TrimSpace(tn), OwnerOI: owner, OwnerVersion: version, Seq: seq})
		}
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}
