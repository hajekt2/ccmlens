package access

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/database"
)

// readTableNames uses ODBC metadata when available, then the system catalog. It
// never selects a data row or CONTENT.
func readTableNames(ctx context.Context, client *database.Client) ([]database.TableInfo, error) {
	tables, metadataErr := client.AccessRelationTables(ctx)
	if metadataErr == nil {
		return tables, nil
	}
	rows, err := client.QueryRows(ctx, "select Name,Type from MSysObjects where Type in (1,5,6) and Left(Name,4) <> 'MSys' order by Name")
	if err != nil {
		return nil, fmt.Errorf("enumerate Access read tables: %w", err)
	}
	defer rows.Close()
	var result []database.TableInfo
	for rows.Next() {
		var name string
		var kind int64
		if err := rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		if strings.HasPrefix(strings.ToLower(name), "msys") {
			continue
		}
		typeName := "TABLE"
		if kind == 5 {
			typeName = "VIEW"
		}
		result = append(result, database.TableInfo{Name: name, Type: typeName})
	}
	return result, rows.Err()
}
