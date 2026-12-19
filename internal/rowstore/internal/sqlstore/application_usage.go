package sqlstore

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) ReadApplicationProjection(ctx context.Context, projection rowstore.Projection) ([]rowstore.Row, uint64, error) {
	before := store.client.QueryCount()
	view := transaction{store: store}
	rows, _, err := view.readFieldsWhereOn(ctx, "APPLICATION", projection.Fields, projection.Predicate, nil, projection.Limit, projection.Order, &projection, false, store.client)
	return rows, store.client.QueryCount() - before, err
}

func (store *Store) ReadApplicationOwners(ctx context.Context, spec rowstore.ApplicationOwnerRead) ([]rowstore.Row, uint64, error) {
	if spec.RelationTable != "APPL_X_APPL" && spec.RelationTable != "APPL_X_DOCUMENT" {
		return nil, 0, fmt.Errorf("unsupported APPLICATION owner relation %s", spec.RelationTable)
	}
	filter := ""
	if spec.Approved {
		// An application with no approved version keeps its newest stored
		// version, the fallback every reference read applies in approved mode.
		filter = fmt.Sprintf(" and (app.VERSION_STATUS = %d or (app.VERSION_STATUS <> %d and not %s))", rowstore.ApprovedVersionStatus, rowstore.ApprovedVersionStatus, unapprovedOwnerSuperseded("app", store.config.TableName("APPLICATION")))
	} else {
		// Latest mode names the owner at its newest stored version, the version
		// object where-used reports, instead of one entry per version that ever
		// held the relation row.
		filter = fmt.Sprintf(" and not exists (select 1 from %s as newer where newer.OI = app.OI and newer.VERSION > app.VERSION)", store.config.TableName("APPLICATION"))
	}
	// No text column belongs in this ORDER BY. Jet folds case and sorts
	// non-ASCII text by locale, a SQL Server repository follows its own
	// collation, and SQLite compares bytes, so ordering by app.NAME here would
	// publish a different list per backend. The numeric keys below compare the
	// same way everywhere and keep the wire order reproducible; the published
	// order of the list is set once in designmodel.Model.ApplicationOwners.
	ordering := "app.OI, app.VERSION, rel.SEQ_NUM"
	query := fmt.Sprintf(`select rel.SEQ_NUM, app.OI, app.VERSION, app.NAME, app.VERSION_STATUS
from %s as rel inner join %s as app on app.OI = rel.OWNER_OI and app.VERSION = rel.OWNER_VERSION
where rel.REF_OI = %s%s order by %s`, store.config.TableName(spec.RelationTable), store.config.TableName("APPLICATION"), store.config.Parameter(1), filter, ordering)
	rows, err := store.client.QueryRows(ctx, query, spec.ReferenceOI)
	if err != nil {
		return nil, 1, err
	}
	defer rows.Close()
	var result []rowstore.Row
	for rows.Next() {
		// These joined views require non-NULL integer identities and status.
		// Keep that stricter shape distinct from nullable headers.
		var seq, oi, version, status int32
		var name string
		if err := rows.Scan(&seq, &oi, &version, &name, &status); err != nil {
			return nil, 1, err
		}
		result = append(result, rowstore.Row{"SEQ_NUM": rowstore.Int32Value(seq), "OI": rowstore.Int32Value(oi), "VERSION": rowstore.Int32Value(version), "NAME": rowstore.TextValue(name), "VERSION_STATUS": rowstore.Int32Value(status)})
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	if err := rows.Close(); err != nil {
		return nil, 1, err
	}
	return result, 1, nil
}
