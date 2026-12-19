package catalog

// SQLServerCatalog holds the SQL Server column facts of a repository.
type SQLServerCatalog struct {
	schemaVersion int
	observations  SQLServerObservations
	tables        []SQLServerTable
	tableByName   map[string]int
	version       string
	available     bool
}
