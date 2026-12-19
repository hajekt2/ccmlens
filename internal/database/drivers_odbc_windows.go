//go:build windows && (386 || amd64)

package database

import _ "github.com/alexbrainman/odbc"

func init() {
	supportedDrivers["odbc"] = struct{}{}
}
