package designmodel

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// VariableComponentUse is one COMPONENT_X_VAR entry of one variable: `ListOI` is
// the list that holds the run (the OI every row of that list carries, which is
// also the value COMPONENT.MANYVAR_OI names it by), `ListSeq` is the entry's
// position in that list, and `OwnerOI` is the owner number the list row stores.
// COMPONENT_X_VAR keys a list by its own OI and the entry position, so it carries
// neither an owner table nor an owner version: Model.ComponentListOwners reads the
// component that names the list, which is what says who holds the run and at which
// version of that owner.
type VariableComponentUse struct {
	ListOI           int64
	ListSeq, OwnerOI int64
	Length, Offset   rowstore.Value
}

// VariableComponentUses reads the COMPONENT_X_VAR runs of the named variables,
// grouped by the variable each run belongs to. limit caps the rows the read
// returns and zero reads every row. This projection returns exactly limit rows,
// so a caller that publishes a bounded list asks for one row more than it
// publishes and reports the row it drops as truncation; a caller that names many
// variables passes zero, because a cap applies to the whole batch.
func (model *Model) VariableComponentUses(ctx context.Context, ois []int64, limit int) (map[int64][]VariableComponentUse, LoadStats, error) {
	result := map[int64][]VariableComponentUse{}
	stats := LoadStats{}
	ids := referenceIDs(ois)
	// A batch names many variables, so the row has to say which one it holds. A
	// read of one variable already knows it, so it projects what it always did.
	fields := []string{"OI", "SEQ_NUM", "OWNER_OI", "LENGTH", "OFFSET"}
	batched := len(ids) > 1
	if batched {
		fields = append([]string{"VARIABLE_OI"}, fields...)
	}
	for start := 0; start < len(ids); start += model.referenceBatchSize() {
		chunk := ids[start:min(start+model.referenceBatchSize(), len(ids))]
		values := make([]rowstore.Value, len(chunk))
		for index, id := range chunk {
			values[index] = rowstore.Int32Value(int32(id))
		}
		rows, read, err := model.readIdentityProjection(ctx, "COMPONENT_X_VAR", rowstore.Projection{Fields: fields, TextFields: fields, Predicate: rowstore.Predicate{{Column: "VARIABLE_OI", Values: values}}, Limit: limit, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "SEQ_NUM"}, {Column: "OI"}}})
		addReferenceStats(&stats, read)
		if err != nil {
			return nil, stats, err
		}
		for _, row := range rows {
			ref := chunk[0]
			if batched {
				if ref, err = RelationLong(row["VARIABLE_OI"]); err != nil {
					return nil, stats, err
				}
			}
			keys, err := variableRequiredLongs(row, "OI", "SEQ_NUM", "OWNER_OI")
			if err != nil {
				return nil, stats, err
			}
			result[ref] = append(result[ref], VariableComponentUse{ListOI: keys[0], ListSeq: keys[1], OwnerOI: keys[2], Length: row["LENGTH"], Offset: row["OFFSET"]})
		}
	}
	stats.RowsReturned = 0
	for _, uses := range result {
		stats.RowsReturned += len(uses)
	}
	return result, stats, nil
}

type VariableLayoutUse struct {
	Table                                                string
	VariableOI                                           int64
	OwnerOI, OwnerVersion, Status, RecordNum, Seq        int64
	Name, Usage, FormatType, Offset, Length, LogicalPath rowstore.Value
	// OwnerPresent reports that the joined data-file row exists at the stored
	// owner version. A layout row whose data-file header is missing or stores
	// another version still belongs to the variable, so describe publishes it; a
	// caller that names the owner as a user needs this to know it does not exist.
	OwnerPresent bool
}

// VariableLayoutUses reads the layout rows that map the named variable, or the
// named variables of spec.VariableOIs. A caller that names many variables reads
// them in strided statements instead of one per variable, and every row carries
// the variable it maps, so a level of a reverse walk groups them itself.
func (model *Model) VariableLayoutUses(ctx context.Context, spec rowstore.VariableLayoutRead) ([]VariableLayoutUse, LoadStats, error) {
	var result []VariableLayoutUse
	stats := LoadStats{}
	chunks := [][]int64{nil}
	if len(spec.VariableOIs) > 0 {
		chunks = nil
		ids := referenceIDs(spec.VariableOIs)
		for start := 0; start < len(ids); start += model.referenceBatchSize() {
			chunks = append(chunks, ids[start:min(start+model.referenceBatchSize(), len(ids))])
		}
	}
	for _, chunk := range chunks {
		one := spec
		one.VariableOIs = chunk
		uses, read, err := model.variableLayoutUses(ctx, one)
		stats.Statements += read.Statements
		stats.Batches++
		stats.RowsRead += read.RowsRead
		if err != nil {
			return nil, stats, err
		}
		result = append(result, uses...)
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

func (model *Model) variableLayoutUses(ctx context.Context, spec rowstore.VariableLayoutRead) ([]VariableLayoutUse, LoadStats, error) {
	rows, count, err := model.store.ReadVariableLayout(ctx, spec)
	stats := LoadStats{Statements: count, Batches: 1, RowsRead: len(rows)}
	if err != nil {
		return nil, stats, err
	}
	var result []VariableLayoutUse
	for _, row := range rows {
		ids, err := variableRequiredLongs(row, "OWNER_OI", "OWNER_VERSION", "RECORD_NUM", "SEQ_NUM")
		if err != nil {
			return nil, stats, err
		}
		// A one-object read already knows which variable it asked for, and a level
		// read carries the variable as the column it groups by.
		variableOI := spec.VariableOI
		if value, held := row["VARIABLE_OI"]; held {
			if variableOI, err = RelationLong(value); err != nil {
				return nil, stats, err
			}
		}
		status, err := RelationLong(row["VERSION_STATUS"])
		if err != nil {
			return nil, stats, err
		}
		// The adapter projects 1 when the joined data-file header exists at the
		// stored owner version and 0 when it does not; a NULL projection reads as
		// absent, which is what the same join means when it returns no row.
		present, err := RelationLong(row["OWNER_PRESENT"])
		if err != nil {
			return nil, stats, err
		}
		result = append(result, VariableLayoutUse{Table: spec.Table, VariableOI: variableOI, OwnerOI: ids[0], OwnerVersion: ids[1], RecordNum: ids[2], Seq: ids[3], Status: status, OwnerPresent: present != 0, Name: row["NAME"], Usage: row["USAGE"], FormatType: row["FORMATTYPE"], Offset: row["OFFSETCOLUMN"], Length: row["LENGTH"], LogicalPath: row["LOGICALPATH"]})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// Metadata owner numbers are the relation's internal TN domain, not package
// types.
func MetadataOwnerTables() map[string]string {
	domain, _ := RelationOwnerDomainForTable("OBJECT_X_METADATA")
	return domain.Tables()
}

type VariableMetadataUse struct {
	OwnerTN                                rowstore.Value
	OwnerOI, OwnerVersion, Seq, MetadataOI int64
	Name, Description, Value               rowstore.Value
	Owner                                  rowstore.Row
}

// VariableMetadataDefaults reads the metadata definitions whose default value is
// this variable, capped by the caller: limit zero reads every definition, and a
// describe answer asks for one row more than it publishes. Optional fields come
// from the adapter's physical schema, not read defaults.
func (model *Model) VariableMetadataDefaults(ctx context.Context, oi int64, optional []string, limit int) ([]VariableMetadataUse, LoadStats, error) {
	if !variableReadLong(oi) {
		return nil, LoadStats{}, nil
	}
	fields := append([]string{"OI", "NAME"}, optional...)
	textFields := []string{"OI", "NAME"}
	for _, field := range optional {
		if field != "DEF_VALUE_TEXT" {
			textFields = append(textFields, field)
		}
	}
	rows, stats, err := model.readIdentityProjection(ctx, "METADATA", rowstore.Projection{Fields: fields, TextFields: textFields, Predicate: rowstore.Predicate{{Column: "DEF_VALUE_VAR_OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}, Limit: limit, Order: []rowstore.OrderTerm{{Column: "NAME"}, {Column: "OI"}}})
	if err != nil {
		return nil, stats, err
	}
	var result []VariableMetadataUse
	seen := map[int64]bool{}
	for _, row := range rows {
		ids, err := variableRequiredLongs(row, "OI")
		if err != nil {
			return nil, stats, err
		}
		if seen[ids[0]] {
			continue
		}
		seen[ids[0]] = true
		result = append(result, VariableMetadataUse{MetadataOI: ids[0], Name: row["NAME"], Description: row["DESCRIPTION"], Value: row["DEF_VALUE_TEXT"]})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// VariableMetadataValueRows drains and interprets the capped relation rows before
// owner presence discovery. Approved reads still require present OwnerTables for
// the adapter's pre-cap predicate; latest reads need only returned owner tables.
func (model *Model) VariableMetadataValueRows(ctx context.Context, spec rowstore.VariableMetadataRead) ([]VariableMetadataUse, LoadStats, error) {
	rows, count, err := model.store.ReadVariableMetadata(ctx, spec)
	stats := LoadStats{Statements: count, Batches: 1, RowsRead: len(rows)}
	if err != nil {
		return nil, stats, err
	}
	var result []VariableMetadataUse
	seen := map[string]bool{}
	for _, row := range rows {
		ids, err := variableRequiredLongs(row, "OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI")
		if err != nil {
			return nil, stats, err
		}
		tn, _ := row["OWNER_TN"].Text()
		key := fmt.Sprintf("%s:%d:%d:%d:%d", tn, ids[0], ids[1], ids[2], ids[3])
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, VariableMetadataUse{OwnerTN: row["OWNER_TN"], OwnerOI: ids[0], OwnerVersion: ids[1], Seq: ids[2], MetadataOI: ids[3], Name: row["NAME"], Description: row["DESCRIPTION"], Value: row["VALUE_TEXT"]})
	}
	stats.RowsReturned = len(result)
	return result, stats, nil
}

// ResolveVariableMetadataOwners binds exact headers after relation cursors close.
// OwnerTables must contain only physically present tables. Keeping this phase
// separate lets Access avoid probes for unreferenced tables in latest mode.
func (model *Model) ResolveVariableMetadataOwners(ctx context.Context, spec rowstore.VariableMetadataRead, result []VariableMetadataUse) ([]VariableMetadataUse, LoadStats, error) {
	stats := LoadStats{}
	byTable := map[string][]RelationOwner{}
	for _, item := range result {
		tn, _ := item.OwnerTN.Text()
		if table := spec.OwnerTables[strings.TrimSpace(tn)]; table != "" && item.OwnerOI != 0 && item.OwnerVersion != 0 {
			byTable[table] = append(byTable[table], RelationOwner{OI: item.OwnerOI, Version: item.OwnerVersion})
		}
	}
	names := make([]string, 0, len(byTable))
	for table := range byTable {
		names = append(names, table)
	}
	sort.Strings(names)
	owners := map[string]rowstore.Row{}
	for _, table := range names {
		pairs := byTable[table]
		sort.Slice(pairs, func(i, j int) bool {
			if pairs[i].OI != pairs[j].OI {
				return pairs[i].OI < pairs[j].OI
			}
			return pairs[i].Version < pairs[j].Version
		})
		unique := pairs[:0]
		for _, pair := range pairs {
			if len(unique) == 0 || unique[len(unique)-1] != pair {
				unique = append(unique, pair)
			}
		}
		for start := 0; start < len(unique); start += model.referenceBatchSize() {
			projection := rowstore.Projection{Fields: []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}, TextFields: []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}, Order: []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}}}
			wanted := map[ObjectVersion]bool{}
			for _, pair := range unique[start:min(start+model.referenceBatchSize(), len(unique))] {
				wanted[ObjectVersion{OI: int32(pair.OI), Version: int32(pair.Version)}] = true
				projection.Any = append(projection.Any, rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(pair.OI))}}, {Column: "VERSION", Values: []rowstore.Value{rowstore.Int32Value(int32(pair.Version))}}})
			}
			headers, read, err := model.readIdentityProjection(ctx, table, projection)
			addReferenceStats(&stats, read)
			if err != nil {
				return nil, stats, err
			}
			// The shared policy consumes typed identities; retain original scalar
			// transport text (including padded ODBC values) in the owner facts.
			var identities []rowstore.Row
			raw := map[ObjectVersion]rowstore.Row{}
			for _, header := range headers {
				ids, err := variableRequiredLongs(header, "OI", "VERSION")
				if err != nil {
					return nil, stats, err
				}
				if !variableReadLong(ids[0]) || !variableReadLong(ids[1]) {
					return nil, stats, fmt.Errorf("Variable metadata owner identity exceeds signed 32-bit range")
				}
				pair := ObjectVersion{OI: int32(ids[0]), Version: int32(ids[1])}
				if _, held := raw[pair]; !held {
					raw[pair] = header
				}
				identities = append(identities, rowstore.Row{"OI": rowstore.Int32Value(pair.OI), "VERSION": rowstore.Int32Value(pair.Version)})
			}
			identities, err = SelectExactVersion.exactRows(identities, wanted)
			if err != nil {
				return nil, stats, err
			}
			for _, identity := range identities {
				oi, _ := int32FromValue(identity["OI"])
				version, _ := int32FromValue(identity["VERSION"])
				key := fmt.Sprintf("%s:%d:%d", table, oi, version)
				if _, held := owners[key]; !held {
					owners[key] = raw[ObjectVersion{OI: oi, Version: version}]
				}
			}
		}
	}
	selected := result[:0]
	for _, item := range result {
		tn, _ := item.OwnerTN.Text()
		table := spec.OwnerTables[strings.TrimSpace(tn)]
		item.Owner = owners[table+":"+strconv.FormatInt(item.OwnerOI, 10)+":"+strconv.FormatInt(item.OwnerVersion, 10)]
		status, _ := strconv.ParseInt(strings.TrimSpace(item.Owner["VERSION_STATUS"].ReadText()), 10, 64)
		if item.Owner != nil && spec.Approved && status != 2 {
			continue
		}
		selected = append(selected, item)
	}
	stats.RowsReturned = len(selected)
	return selected, stats, nil
}

func variableRequiredLongs(row rowstore.Row, fields ...string) ([]int64, error) {
	ids := make([]int64, len(fields))
	for i, field := range fields {
		value := row[field]
		if value.IsNull() {
			return nil, fmt.Errorf("Variable relation %s: must not be NULL", field)
		}
		id, err := RelationLong(value)
		if err != nil {
			return nil, fmt.Errorf("Variable relation %s: %w", field, err)
		}
		ids[i] = id
	}
	return ids, nil
}
