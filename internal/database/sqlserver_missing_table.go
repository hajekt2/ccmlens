package database

import (
	"errors"
	mssql "github.com/microsoft/go-mssqldb"
)

// IsSQLServerMissingTable accepts only typed invalid-object diagnostics. A
// permission-filtered catalog, an untyped message, or mixed diagnostics cannot
// establish that the table is absent.
func IsSQLServerMissingTable(err error) bool {
	var diagnostic mssql.Error
	if !errors.As(err, &diagnostic) {
		var pointer *mssql.Error
		if !errors.As(err, &pointer) || pointer == nil {
			return false
		}
		diagnostic = *pointer
	}
	if diagnostic.Number != 208 {
		return false
	}
	for _, record := range diagnostic.All {
		if record.Number != 208 {
			return false
		}
	}
	return true
}
