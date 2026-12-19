package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// RepositoryCoverageInventory retains profiles in the requested registry order,
// including repeated table names. ComponentTypes counts every stored COMPONENT
// row, independently of owner/version visibility. No CONTENT is fetched.
type RepositoryCoverageInventory struct {
	Tables         []RepositoryTable
	ComponentTypes []rowstore.ScalarCount
}

// ReadRepositoryCoverage reads physical profiles for the view's registered
// families. Layouts and counts remain independent pooled statements, not
// complete stored rows or a transaction-consistent snapshot. Unknown columns
// stay visible.
func (model *Model) ReadRepositoryCoverage(ctx context.Context, names []string) (RepositoryCoverageInventory, RepositoryReadStats, error) {
	result := RepositoryCoverageInventory{}
	stats := RepositoryReadStats{}
	if err := ctx.Err(); err != nil {
		return result, stats, err
	}
	for _, name := range names {
		table := RepositoryTable{Name: name}
		exists, count, err := model.hasPhysicalTable(ctx, name)
		stats.Statements += count
		stats.PhysicalSchemaStatements += count
		if err != nil {
			return result, stats, err
		}
		table.Exists = exists
		if exists {
			table.Rows, count, err = model.store.CountPhysicalRows(ctx, name)
			stats.addPooled(count, 0)
			if err != nil {
				return result, stats, err
			}
			stats.RowsRead++
			table.Columns, count, err = model.store.DescribePhysicalTable(ctx, name)
			stats.addPooled(count, 0)
			stats.PhysicalSchemaStatements += count
			if err != nil {
				return result, stats, err
			}
		}
		result.Tables = append(result.Tables, table)
	}
	exists, count, err := model.hasPhysicalTable(ctx, "COMPONENT")
	stats.Statements += count
	stats.PhysicalSchemaStatements += count
	if err != nil {
		return result, stats, err
	}
	if exists {
		result.ComponentTypes, count, err = model.store.CountGroups(ctx, "COMPONENT", "COMPTYPE")
		stats.addPooled(count, len(result.ComponentTypes))
		if err != nil {
			return result, stats, err
		}
	}
	stats.RowsReturned = len(result.Tables) + len(result.ComponentTypes)
	return result, stats, nil
}
