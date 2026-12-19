package exstream

import "github.com/hajekt2/ccmlens/internal/database"

// Dialect is the database syntax shared by readers and row stores.
type Dialect = database.Dialect

// NewDialect preserves the reader constructor while database owns SQL syntax.
func NewDialect(transport, sqlDialect, schema string) Dialect {
	return database.NewDialect(transport, sqlDialect, schema)
}
