package sqlstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.LibraryRuleReader = (*Store)(nil)

func (store *Store) ReadLibraryRuleProjection(ctx context.Context, table string, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	if table != "LIBRARYRULE" && table != "COMPONENT_X_RULE" && !strings.HasPrefix(table, "LIBRARYRULE_X_") && !strings.HasSuffix(table, "_X_RULE") {
		return nil, 0, fmt.Errorf("unsupported LIBRARYRULE projection %s", table)
	}
	return store.readNullableMemoProjection(ctx, table, projection)
}

func (store *Store) ReadLibraryRuleDescription(ctx context.Context, predicate rowstore.Predicate) (rowstore.PhysicalRow, uint64, error) {
	table, err := store.table("LIBRARYRULE")
	if err != nil {
		return nil, 0, err
	}
	if len(predicate) == 0 {
		return nil, 0, fmt.Errorf("LIBRARYRULE description requires a predicate")
	}
	view := transaction{store: store}
	where, args, err := view.predicateWhere(table, predicate)
	if err != nil {
		return nil, 0, err
	}
	q := store.config.QuoteIdentifier
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName(table.Name) + " where " + where + " order by " + q("VERSION") + " desc," + q("OI") + store.config.LimitSuffix(1)
	rows, err := store.readFamilyPhysical(ctx, table.Name, query, nil, args...)
	if err != nil || len(rows) == 0 {
		return nil, 1, err
	}
	return rows[0], 1, nil
}

func (store *Store) ReadLibraryRuleSelectedVersions(ctx context.Context, predicate rowstore.Predicate) ([]rowstore.Row, uint64, error) {
	return store.ReadVersionSelection(ctx, rowstore.VersionSelectionRead{Table: "LIBRARYRULE", Predicate: predicate, HasVersion: true, Transport: rowstore.SelectionCatalogNumeric})
}

func (store *Store) ReadLibraryRuleLastEdits(ctx context.Context, predicate rowstore.Predicate, versioned bool) ([]rowstore.PhysicalRow, uint64, error) {

	return store.readLastEdits(ctx, "LIBRARYRULE", "LIBRARYRULE", predicate, versioned, true)
}
