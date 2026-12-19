package catalog

import "sync"

var physicalSQLServerCatalog = sync.OnceValue(func() *SQLServerCatalog {
	source, err := sqlServerFromPhysicalSpec(generatedSQLServerPhysical, generatedSQLServerVersion, Current())
	if err != nil {
		panic(err)
	}
	return source
})

// SQLServerSource returns the embedded SQL Server column facts: one line of
// column types, byte widths and nullability per table, with table and column
// names taken from the logical catalog.
func SQLServerSource() *SQLServerCatalog { return physicalSQLServerCatalog() }
