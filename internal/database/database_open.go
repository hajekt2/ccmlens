package database

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
)

func Open(profile config.DatabaseProfile) (*Client, error) {
	if profile.Driver == "" {
		return nil, fmt.Errorf("database driver is required")
	}
	if !IsDriverSupported(profile.Driver) {
		return nil, fmt.Errorf("database driver %q is not included in this build; compiled drivers: %s", profile.Driver, strings.Join(SupportedDrivers(), ", "))
	}
	if profile.DSN == "" {
		return nil, fmt.Errorf("database dsn is required")
	}

	db, err := sql.Open(profile.Driver, profile.DSN)
	if err != nil {
		return nil, err
	}
	return Wrap(db, profile), nil
}
