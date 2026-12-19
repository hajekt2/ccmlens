//go:build !(windows && (386 || amd64))

package database

import (
	"context"
	"fmt"
)

func listAccessODBCTables(context.Context, string) ([]TableInfo, error) {
	return nil, fmt.Errorf("Access ODBC table enumeration requires Windows ODBC metadata support")
}
