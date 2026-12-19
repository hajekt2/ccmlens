//go:build odbc && cgo && (linux || darwin || freebsd)

package database

import _ "github.com/alexbrainman/odbc"

func init() {
	supportedDrivers["odbc"] = struct{}{}
}
