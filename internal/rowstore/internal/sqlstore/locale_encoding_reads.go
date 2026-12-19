package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.RegionalSettingsReader = (*Store)(nil)
var _ rowstore.UserEncodingReader = (*Store)(nil)

func (store *Store) ReadRegionalSettingsDescription(ctx context.Context, field string, value any, approved bool) (rowstore.PhysicalRow, []string, uint64, error) {
	return store.ReadOrderedDescription(ctx, "REGIONAL_SETTINGS", field, value, approved)
}

func (store *Store) ReadUserEncodingDescription(ctx context.Context, field string, value any, approved bool) (rowstore.PhysicalRow, []string, uint64, error) {
	return store.ReadOrderedDescription(ctx, "USER_ENCODING", field, value, approved)
}

func (store *Store) ReadUserEncodingDeltas(ctx context.Context, oi, version int32) ([]rowstore.Row, uint64, error) {
	return store.readNullableMemoProjection(ctx, "USER_ENCODE_DELTA", rowstore.Projection{
		Fields: []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "CODEPAGE_VALUE", "UNICODE_VALUE", "MAPPING_PRECISION"},
		Predicate: rowstore.Predicate{
			{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(oi)}},
			{Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(version)}},
		},
		Order: []rowstore.OrderTerm{{Column: "SEQ_NUM"}},
	})
}

func (store *Store) ReadUserEncodingUses(ctx context.Context, table string, oi int32, approved bool) ([]rowstore.Row, uint64, error) {
	column := "USER_ENCODING_OI"
	switch table {
	case "EX_DATAFILE", "OUTDEV":
	case "E_VARIABLE":
		column = "IMPORT_ENCODING_OI"
	default:
		return nil, 0, fmt.Errorf("unsupported user encoding owner table %q", table)
	}
	projection := rowstore.Projection{
		Fields:    []string{"OI", "VERSION", "NAME", "VERSION_STATUS", column},
		Predicate: rowstore.Predicate{{Column: column, Values: []rowstore.Value{rowstore.Int32Value(oi)}}},
		Greatest:  &rowstore.GreatestPerKey{Key: "OI", Column: "VERSION"},
		Order:     []rowstore.OrderTerm{{Column: "OI"}, {Column: "VERSION"}},
	}
	if approved {
		status := rowstore.Term{Column: "VERSION_STATUS", Values: []rowstore.Value{rowstore.Int32Value(rowstore.ApprovedVersionStatus)}}
		projection.Predicate = append(projection.Predicate, status)
		projection.Greatest.Predicate = rowstore.Predicate{status}
	}
	return store.readNullableMemoProjection(ctx, table, projection)
}

func (store *Store) ReadEncodingSourceDescription(ctx context.Context, oi int64) (rowstore.PhysicalRow, uint64, error) {
	return store.ReadDescription(ctx, "BASE_ENCODING", "OI", oi, false)
}
