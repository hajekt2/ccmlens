package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var _ rowstore.LibraryComponentReader = (*Store)(nil)

func (store *Store) ReadLibraryComponentDescription(ctx context.Context, field string, value any, approved bool) (rowstore.PhysicalRow, uint64, error) {
	if field != "OI" && field != "NAME" {
		return nil, 0, fmt.Errorf("unsupported LIBRARYCOMPONENT lookup field %q", field)
	}
	// One schema-bound VERSION/OI query, without a metadata round trip.
	q := store.config.QuoteIdentifier
	alias := "librarycomponent"
	where := alias + "." + q(field) + " = " + store.config.Parameter(1)
	if approved {
		where += " and " + alias + "." + q("VERSION_STATUS") + " = " + fmt.Sprint(rowstore.ApprovedVersionStatus)
	}
	query := "select " + store.config.TopClause(1) + "* from " + store.config.TableName("LIBRARYCOMPONENT") + " " + alias +
		" where " + where + " order by " + alias + "." + q("VERSION") + " desc, " + alias + "." + q("OI") + store.config.LimitSuffix(1)
	rows, err := store.readFamilyPhysical(ctx, "LIBRARYCOMPONENT", query, nil, value)
	if err != nil || len(rows) == 0 {
		return nil, 1, err
	}
	return rows[0], 1, nil
}
