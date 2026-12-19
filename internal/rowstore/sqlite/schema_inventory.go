package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/rowstore/internal/sqlstore"
)

// One snapshot-consistent metadata statement supplies the complete table/view
// inventory and ordered column layouts. It works on both the client and Tx.
func inspectPhysicalSchema(ctx context.Context, query sqlstore.SchemaQuerier) ([]rowstore.TableSchema, uint64, error) {
	rows, err := query.QueryRows(ctx, `select m.name,m.type,coalesce(p.name,'') from sqlite_master m left join pragma_table_info(m.name) p on 1=1 where m.type in ('table','view') and m.name not like 'sqlite\_%' escape '\' order by upper(m.name),p.cid`)
	if err != nil {
		return nil, 1, fmt.Errorf("inspect SQLite relation inventory: %w", err)
	}
	defer rows.Close()
	var result []rowstore.TableSchema
	for rows.Next() {
		var name, kind, column string
		if err := rows.Scan(&name, &kind, &column); err != nil {
			return nil, 1, err
		}
		name, kind, column = strings.ToUpper(name), strings.ToUpper(kind), strings.ToUpper(column)
		if len(result) == 0 || result[len(result)-1].Name != name {
			result = append(result, rowstore.TableSchema{Name: name, Type: kind})
		}
		if column != "" {
			result[len(result)-1].Columns = append(result[len(result)-1].Columns, column)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 1, err
	}
	if err := rows.Close(); err != nil {
		return nil, 1, err
	}
	return result, 1, nil
}
