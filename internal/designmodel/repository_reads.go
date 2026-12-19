package designmodel

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

var repositoryCoreTables = []string{
	"APPLICATION", "DOCUMENT", "MESSAGE", "SECTION", "COMPONENT",
	"EX_DATAFILE", "E_VARIABLE", "OUTPUT_QUEUE", "OUTDEV",
	"APPL_X_DOCUMENT", "APPL_X_QUEUE", "APPL_X_DATAFILE", "APPL_X_VARIABLE",
}

// RepositoryTable retains the physical layout, not the catalog's. A sparse or
// unfamiliar repository must remain inspectable.
type RepositoryTable struct {
	Name    string
	Exists  bool
	Rows    int64
	Columns []string
}

// RepositoryInventory is what db inspect reads. VersionRows contains all
// physical EVERSION histories for the verdict; VersionSamples independently
// retains the first five rows in driver order, including unregistered fields.
type RepositoryInventory struct {
	CoreTables                  []RepositoryTable
	VersionTableExists          bool
	VersionRows, VersionSamples []rowstore.PhysicalRow
	SystemRows                  int64
}

// RepositoryReadStats includes adapter metadata enumeration. PooledStatements
// is the subset already included in Client.QueryCount: add Statements minus
// PooledStatements to that counter, not Statements again. RowsRead counts data
// rows returned by SQL (including count scalars), not metadata names/layouts
// or rows examined by aggregates.
type RepositoryReadStats struct {
	LoadStats
	PooledStatements uint64
}

// InspectRepository reads only core layouts/counts, SYSTEMTBL's count and
// EVERSION. It does not load any object CONTENT. Reads remain separate pooled
// statements, as in the published diagnostic contract; this is not a
// transaction-consistent repository snapshot.
func (model *Model) InspectRepository(ctx context.Context) (RepositoryInventory, RepositoryReadStats, error) {
	result := RepositoryInventory{}
	stats := RepositoryReadStats{}
	exists, statements, err := model.hasPhysicalTable(ctx, "EVERSION")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return result, stats, err
	}
	result.VersionTableExists = exists
	if exists {
		rows, count, err := model.store.ReadPhysicalRows(ctx, "EVERSION", nil, 0)
		stats.addPooled(count, len(rows))
		if err != nil {
			return result, stats, err
		}
		result.VersionRows = rows
	}
	for _, name := range repositoryCoreTables {
		table := RepositoryTable{Name: name}
		var count uint64
		table.Exists, count, err = model.hasPhysicalTable(ctx, name)
		stats.Statements += count
		stats.PhysicalSchemaStatements += count
		if err != nil {
			return result, stats, err
		}
		if table.Exists {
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
		result.CoreTables = append(result.CoreTables, table)
	}
	exists, statements, err = model.hasPhysicalTable(ctx, "SYSTEMTBL")
	stats.Statements += statements
	stats.PhysicalSchemaStatements += statements
	if err != nil {
		return result, stats, err
	}
	if exists {
		result.SystemRows, statements, err = model.store.CountPhysicalRows(ctx, "SYSTEMTBL")
		stats.addPooled(statements, 0)
		if err != nil {
			return result, stats, err
		}
		stats.RowsRead++
	}
	if result.VersionTableExists {
		rows, count, err := model.store.ReadPhysicalRows(ctx, "EVERSION", nil, 5)
		stats.addPooled(count, len(rows))
		if err != nil {
			return result, stats, err
		}
		result.VersionSamples = rows
	}
	stats.RowsReturned = len(result.CoreTables) + len(result.VersionSamples)
	return result, stats, nil
}

func (stats *RepositoryReadStats) addPooled(statements uint64, rows int) {
	stats.Batches++
	stats.Statements += statements
	stats.PooledStatements += statements
	stats.RowsRead += rows
}
