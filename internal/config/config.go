package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/spf13/viper"
)

const AppName = buildinfo.DesignTool

type Config struct {
	ConfigFile     string                     `mapstructure:"-"`
	DefaultProfile string                     `mapstructure:"default_profile"`
	Profile        string                     `mapstructure:"profile"`
	Output         string                     `mapstructure:"output"`
	JSON           bool                       `mapstructure:"json"`
	Timeout        time.Duration              `mapstructure:"timeout"`
	LogLevel       string                     `mapstructure:"log_level"`
	Profiles       map[string]DatabaseProfile `mapstructure:"profiles"`
	ActiveProfile  DatabaseProfile            `mapstructure:"-"`
}

func DefaultConfigPath() string {
	if configHome := os.Getenv("XDG_CONFIG_HOME"); configHome != "" {
		return filepath.Join(configHome, AppName, "config.yaml")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "config.yaml")
	}

	return filepath.Join(home, ".config", AppName, "config.yaml")
}

func ConfigureViper(v *viper.Viper, configFile string) {
	v.SetConfigType("yaml")
	v.SetEnvPrefix(buildinfo.DesignEnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()

	v.SetDefault("default_profile", "default")
	v.SetDefault("output", "table")
	v.SetDefault("timeout", 30*time.Second)
	v.SetDefault("log_level", "info")

	if configFile != "" {
		v.SetConfigFile(configFile)
		return
	}

	v.SetConfigFile(DefaultConfigPath())
}

func Load(v *viper.Viper, explicitConfig bool) (Config, error) {
	var cfg Config

	err := v.ReadInConfig()
	if err != nil {
		var notFound viper.ConfigFileNotFoundError
		if explicitConfig || (!errors.As(err, &notFound) && !os.IsNotExist(err)) {
			return cfg, err
		}
	}

	if err := v.Unmarshal(&cfg, viper.DecodeHook(mapstructure.StringToTimeDurationHookFunc())); err != nil {
		return cfg, err
	}

	cfg.ConfigFile = v.ConfigFileUsed()
	if cfg.ConfigFile == "" {
		cfg.ConfigFile = v.ConfigFileUsed()
	}
	if cfg.Output == "" {
		cfg.Output = "table"
	}
	if cfg.JSON {
		cfg.Output = "json"
	}
	cfg.Output = strings.ToLower(cfg.Output)
	cfg.LogLevel = strings.ToLower(cfg.LogLevel)

	if err := ValidateRuntimeOptions(cfg.Output, cfg.Timeout, cfg.LogLevel); err != nil {
		return cfg, err
	}
	for name, profile := range cfg.Profiles {
		if err := validateDatabaseProfileSettings(name, profile); err != nil {
			return cfg, err
		}
	}

	profileName := cfg.Profile
	if profileName == "" {
		profileName = cfg.DefaultProfile
	}
	cfg.Profile = profileName

	if len(cfg.Profiles) > 0 {
		profile, ok := cfg.Profiles[profileName]
		if !ok {
			return cfg, fmt.Errorf("profile %q not found", profileName)
		}
		profile.Driver = NormalizeDriver(profile.Driver)
		profile.Dialect = NormalizeDialect(profile.Driver, profile.Dialect)
		cfg.ActiveProfile = profile
	}

	return cfg, nil
}

func RequireDatabaseProfile(cfg Config) (DatabaseProfile, error) {
	if cfg.ActiveProfile.Driver == "" {
		return DatabaseProfile{}, fmt.Errorf("database profile %q is not configured; create %s or pass --config", cfg.Profile, DefaultConfigPath())
	}
	if cfg.ActiveProfile.DSN == "" {
		return DatabaseProfile{}, fmt.Errorf("database profile %q is missing dsn", cfg.Profile)
	}
	return cfg.ActiveProfile, nil
}

func DatabaseProfileByName(cfg Config, name string) (DatabaseProfile, error) {
	profile, ok := cfg.Profiles[name]
	if !ok {
		return DatabaseProfile{}, fmt.Errorf("profile %q not found", name)
	}
	profile.Driver = NormalizeDriver(profile.Driver)
	profile.Dialect = NormalizeDialect(profile.Driver, profile.Dialect)
	if profile.Driver == "" {
		return DatabaseProfile{}, fmt.Errorf("database profile %q is not configured", name)
	}
	if profile.DSN == "" {
		return DatabaseProfile{}, fmt.Errorf("database profile %q is missing dsn", name)
	}
	return profile, nil
}

func ValidateRuntimeOptions(format string, timeout time.Duration, logLevel string) error {
	if err := ValidateOutput(format); err != nil {
		return err
	}
	if timeout <= 0 {
		return fmt.Errorf("timeout must be greater than zero")
	}
	switch strings.ToLower(logLevel) {
	case "debug", "info", "warn", "warning", "error":
		return nil
	default:
		return fmt.Errorf("unsupported log level %q; expected debug, info, warn, or error", logLevel)
	}
}

func ValidateOutput(format string) error {
	switch format {
	case "table", "json", "csv", "markdown", "html":
		return nil
	default:
		return fmt.Errorf("unsupported output format %q; expected table, json, csv, markdown, or html", format)
	}
}

func validateDatabaseProfileSettings(name string, profile DatabaseProfile) error {
	if profile.MaxOpenConns < 0 {
		return fmt.Errorf("profile %q max_open_conns must not be negative", name)
	}
	if profile.MaxIdleConns < 0 {
		return fmt.Errorf("profile %q max_idle_conns must not be negative", name)
	}
	if profile.ConnMaxLifetime < 0 {
		return fmt.Errorf("profile %q conn_max_lifetime must not be negative", name)
	}

	driver := NormalizeDriver(profile.Driver)
	if strings.TrimSpace(profile.Dialect) == "" && driver != "odbc" && driver != "sqlserver" && driver != "sqlite" {
		// An unknown driver is not an error here. The database package reports
		// which drivers this build contains when the profile is actually
		// opened.
		return nil
	}
	dialect := NormalizeDialect(driver, profile.Dialect)
	switch dialect {
	case "access":
		if driver != "odbc" {
			return fmt.Errorf("profile %q dialect %q requires driver odbc", name, dialect)
		}
	case "sqlserver":
		if driver != "sqlserver" && driver != "odbc" {
			return fmt.Errorf("profile %q dialect %q requires driver sqlserver or odbc", name, dialect)
		}
	case "sqlite":
		if driver != "sqlite" {
			return fmt.Errorf("profile %q dialect %q requires driver sqlite", name, dialect)
		}
	default:
		return fmt.Errorf("profile %q has unsupported dialect %q; expected access, sqlserver, or sqlite", name, dialect)
	}
	return nil
}

// NormalizeDialect resolves a profile's SQL dialect from its driver and its
// optional dialect override. It is the only place that decides what an unset
// dialect means, because that rule has to hold identically in three packages:
// config validates against it, database stamps the resolved value onto the
// client, and exstream builds its query syntax from it. Three copies of the
// rule would agree until one of them learned an alias the others did not, and
// the disagreement would surface as SQLite syntax sent to SQL Server rather
// than as an error.
//
// An unset dialect follows the driver, except for ODBC: that transport reaches
// either an Access file or a SQL Server instance, and Access is the default.
func NormalizeDialect(driver, dialect string) string {
	driver = NormalizeDriver(driver)
	dialect = strings.ToLower(strings.TrimSpace(dialect))
	if dialect == "" {
		if driver == "odbc" {
			return "access"
		}
		return driver
	}
	switch dialect {
	case "access", "msaccess", "ms-access", "odbc":
		return "access"
	case "sqlserver", "sql-server", "mssql":
		return "sqlserver"
	case "sqlite", "sqlite3":
		return "sqlite"
	default:
		return dialect
	}
}

// NormalizeDriver maps a profile's driver spelling onto the name the database
// package registers the transport under.
func NormalizeDriver(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "mssql", "sqlserver", "sql-server":
		return "sqlserver"
	case "sqlite", "sqlite3":
		return "sqlite"
	case "odbc", "access", "msaccess", "ms-access":
		return "odbc"
	default:
		return strings.ToLower(strings.TrimSpace(driver))
	}
}
