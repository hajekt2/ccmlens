package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// DictionaryDetails transports one exact stored version, not effective spelling
// words. Neither ENTRY transformation nor dictionary save semantics are
// decoded. This read returns the stored columns it names and no complete row.
type DictionaryDetails struct {
	ScalarReadRow
	OI, Version int32
	Entries     []DictionaryEntry
}

// DictionaryEntry keeps NULL and empty ENTRY distinct. Transform describes the
// stored flag, not whether the toolkit can decrypt or interpret the stored text.
type DictionaryEntry struct {
	ScalarReadRow
	OwnerOI, OwnerVersion, Sequence int32
	Transform                       rowstore.BoolState
}

// ReadDictionary reads an exact header and only its owned entry rows. It
// neither selects a newer version nor renumbers sequences. Isolation is the
// backend's read transaction policy, not an exclusive consistent snapshot.
func (model *Model) ReadDictionary(ctx context.Context, target ObjectVersion) (*DictionaryDetails, LoadStats, error) {
	var stats LoadStats
	if err := ctx.Err(); err != nil {
		return nil, stats, err
	}
	if target.OI <= 0 || target.Version <= 0 {
		return nil, stats, fmt.Errorf("dictionary read requires positive OI and VERSION")
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, stats, err
	}
	defer tx.Rollback()
	header, err := tx.ReadByPrimaryKey(ctx, "DICTIONARY", rowstore.Row{
		"OI": rowstore.Int32Value(target.OI), "VERSION": rowstore.Int32Value(target.Version),
	})
	stats.Batches++
	stats.Statements = tx.Counters().Statements
	if err != nil {
		return nil, stats, err
	}
	stats.RowsRead++
	oi, oiOK := header["OI"].Int32()
	version, versionOK := header["VERSION"].Int32()
	if !oiOK || !versionOK || oi != target.OI || version != target.Version {
		return nil, stats, fmt.Errorf("DICTIONARY identity differs from requested OI and VERSION")
	}
	rows, more, err := tx.ReadFieldsWhere(ctx, "DICTIONARY_X_ENTRY",
		[]string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "BTRANSFORM", "ENTRY"},
		rowstore.Predicate{
			{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}},
			{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(version)}},
		}, 0, rowstore.OrderTerm{Column: "SEQ_NUM"})
	stats.Batches++
	stats.RowsRead += len(rows)
	stats.Statements = tx.Counters().Statements
	if err != nil {
		return nil, stats, err
	}
	if more {
		return nil, stats, fmt.Errorf("DICTIONARY_X_ENTRY read is incomplete")
	}
	entries, err := dictionaryEntries(rows, target)
	if err != nil {
		return nil, stats, err
	}
	if err := tx.Rollback(); err != nil {
		return nil, stats, err
	}
	stats.RowsReturned = 1 + len(entries)
	return &DictionaryDetails{ScalarReadRow: ScalarReadRow{fields: cloneRow(header)}, OI: oi, Version: version, Entries: entries}, stats, nil
}

func dictionaryEntries(rows []rowstore.Row, target ObjectVersion) ([]DictionaryEntry, error) {
	entries := make([]DictionaryEntry, 0, len(rows))
	for _, row := range rows {
		entry := DictionaryEntry{ScalarReadRow: ScalarReadRow{fields: cloneRow(row)}}
		for _, field := range []struct {
			column string
			target *int32
		}{{"OWNER_OI", &entry.OwnerOI}, {"OWNER_VERSION", &entry.OwnerVersion}, {"SEQ_NUM", &entry.Sequence}} {
			value, ok := row[field.column].Int32()
			if !ok {
				return nil, fmt.Errorf("DICTIONARY_X_ENTRY has missing or malformed integer %s", field.column)
			}
			*field.target = value
		}
		if entry.OwnerOI != target.OI || entry.OwnerVersion != target.Version {
			return nil, fmt.Errorf("DICTIONARY_X_ENTRY owner differs from selected DICTIONARY")
		}
		if len(entries) > 0 && entry.Sequence <= entries[len(entries)-1].Sequence {
			return nil, fmt.Errorf("DICTIONARY_X_ENTRY rows are not in unique SEQ_NUM order")
		}
		transform, ok := row["BTRANSFORM"].Bool()
		if !ok || transform == rowstore.BoolNull {
			return nil, fmt.Errorf("DICTIONARY_X_ENTRY has missing or malformed BTRANSFORM")
		}
		entry.Transform = transform
		text, ok := row["ENTRY"]
		if !ok || text.Kind() != catalog.TypeText {
			return nil, fmt.Errorf("DICTIONARY_X_ENTRY has missing or malformed ENTRY")
		}
		entries = append(entries, entry)
	}
	return entries, nil
}
