package config

import "time"

type DatabaseProfile struct {
	Driver string `mapstructure:"driver" json:"driver"`
	// Dialect selects the SQL syntax family when the transport driver is
	// ambiguous. ODBC defaults to Access; set this to sqlserver for a SQL
	// Server repository reached through a Windows ODBC DSN.
	Dialect         string        `mapstructure:"dialect" json:"dialect,omitempty"`
	DSN             string        `mapstructure:"dsn" json:"dsn,omitempty"`
	Schema          string        `mapstructure:"schema" json:"schema,omitempty"`
	MaxOpenConns    int           `mapstructure:"max_open_conns" json:"max_open_conns,omitempty"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns" json:"max_idle_conns,omitempty"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime" json:"conn_max_lifetime,omitempty"`
}
