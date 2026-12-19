package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
)

func singleConnectionAccessProfile(profile config.DatabaseProfile) config.DatabaseProfile {
	if profile.Driver == "odbc" && config.NormalizeDialect(profile.Driver, profile.Dialect) == "access" {
		// Access reads inside one read transaction need a single physical
		// connection.
		profile.MaxOpenConns = 1
	}
	return profile
}
