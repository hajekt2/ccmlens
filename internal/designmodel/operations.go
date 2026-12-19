package designmodel

func addStats(destination *LoadStats, source LoadStats) {
	destination.Batches += source.Batches
	destination.RowsRead += source.RowsRead
	destination.RowsReturned += source.RowsReturned
	destination.Statements += source.Statements
	destination.PhysicalSchemaStatements += source.PhysicalSchemaStatements
}
