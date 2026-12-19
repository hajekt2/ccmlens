package database

import (
	"sort"

	_ "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

var supportedDrivers = map[string]struct{}{
	"sqlserver": {},
	"sqlite":    {},
}

func IsDriverSupported(name string) bool {
	_, ok := supportedDrivers[name]
	return ok
}

func SupportedDrivers() []string {
	result := make([]string, 0, len(supportedDrivers))
	for name := range supportedDrivers {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}
