package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hajekt2/ccmlens/internal/config"
)

type Client struct {
	db      *sql.DB
	driver  string
	dialect string
	profile config.DatabaseProfile
	// counters is shared with the transactions this client opens only in the
	// sense that both count the same way; each has its own instance, so a
	// transaction reports what it cost rather than adding to the client's run
	// total.
	counters *counters
}

// TargetDescriptor contains only credential-free database coordinates. FilePath
// is canonical for local file databases; Coordinates is used for server targets.
type TargetDescriptor struct {
	Backend     string            `json:"backend"`
	FilePath    string            `json:"file_path,omitempty"`
	Coordinates map[string]string `json:"coordinates,omitempty"`
}

// counters records what a sequence of statements cost. It is a named type
// because Client and Tx both carry one and must count identically: a statement
// count is only comparable across commands if the same thing is being counted.
type counters struct {
	statements      atomic.Uint64
	statementMicros atomic.Uint64
	familiesMu      sync.Mutex
	families        map[string]uint64
}

func newCounters() *counters { return &counters{} }

func (c *counters) observe(query string, dispatch time.Duration) {
	c.statements.Add(1)
	c.statementMicros.Add(uint64(dispatch.Microseconds()))
	c.recordFamily(query)
}

func (c *counters) Count() uint64 { return c.statements.Load() }

func (c *counters) Micros() uint64 { return c.statementMicros.Load() }

func (c *counters) recordFamily(query string) {
	family := statementFamily(query)
	c.familiesMu.Lock()
	if c.families == nil {
		c.families = map[string]uint64{}
	}
	c.families[family]++
	c.familiesMu.Unlock()
}

// Families returns the per-family counts, most frequent first.
func (c *counters) Families() []QueryFamilyCount {
	c.familiesMu.Lock()
	defer c.familiesMu.Unlock()
	result := make([]QueryFamilyCount, 0, len(c.families))
	for family, count := range c.families {
		result = append(result, QueryFamilyCount{Family: family, Count: count})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Family < result[j].Family
	})
	return result
}

// ConnectionStatus reports what `connect` learned about the profile. Driver is
// the transport that carried the connection and Dialect is the SQL syntax sent
// over it. They differ whenever a SQL Server repository is reached through
// ODBC, and reporting only the transport would leave an operator no way to
// confirm from the CLI's own output that `dialect: sqlserver` had taken effect.
type ConnectionStatus struct {
	Driver  string `json:"driver"`
	Dialect string `json:"dialect"`
	Status  string `json:"status"`
	Latency string `json:"latency"`
}

type TableInfo struct {
	Schema string `json:"schema,omitempty"`
	Name   string `json:"name"`
	Type   string `json:"type"`
}

type ColumnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable string `json:"nullable"`
	Length   string `json:"length,omitempty"`
}

// Wrap takes ownership of an existing pool and configures it from profile.
// The caller must supply a pool using the profile's transport. Open is the
// usual entry point; Wrap also supports caller-provided database/sql connectors.
func Wrap(db *sql.DB, profile config.DatabaseProfile) *Client {
	if profile.MaxOpenConns > 0 {
		db.SetMaxOpenConns(profile.MaxOpenConns)
	}
	if profile.MaxIdleConns > 0 {
		db.SetMaxIdleConns(profile.MaxIdleConns)
	}
	if profile.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(profile.ConnMaxLifetime)
	}

	return &Client{db: db, driver: profile.Driver, dialect: profileDialect(profile), profile: profile, counters: newCounters()}
}

// profileDialect resolves the SQL dialect the client speaks. The rule lives in
// the config package so that validation, this client, and the query builder in
// exstream all read the same one; this wrapper exists only to keep the call
// site here readable.
func profileDialect(profile config.DatabaseProfile) string {
	return config.NormalizeDialect(profile.Driver, profile.Dialect)
}

func (c *Client) Close() error {
	return c.db.Close()
}

func (c *Client) Driver() string {
	return c.driver
}

func (c *Client) Dialect() string {
	return c.dialect
}

// Schema returns the configured SQL schema, or an empty string when the
// profile leaves schema selection to the adapter's default.
func (c *Client) Schema() string { return c.profile.Schema }

// MaxOpenConnections reports the pool limit configured for this client. Zero
// means database/sql's unlimited default.
func (c *Client) MaxOpenConnections() int { return c.profile.MaxOpenConns }

// TargetDescriptor returns the resolved target coordinates without exposing
// the profile DSN or credentials. Access targets require an explicit DBQ, which names
// the one file the target refers to.
func (c *Client) TargetDescriptor() (TargetDescriptor, error) {
	result := TargetDescriptor{Backend: c.dialect}
	switch c.dialect {
	case "access":
		coordinates := DSNTargetFields(c.profile.DSN)
		path := coordinates["dbq"]
		if path == "" || !filepath.IsAbs(path) {
			return TargetDescriptor{}, fmt.Errorf("Access target requires an explicit absolute DBQ path")
		}
		canonical, err := canonicalFilePath(path)
		if err != nil {
			return TargetDescriptor{}, err
		}
		if _, err := os.Stat(canonical); err != nil {
			return TargetDescriptor{}, fmt.Errorf("Access target file is unavailable: %w", err)
		}
		result.FilePath = canonical
		delete(coordinates, "dbq")
		result.Coordinates = coordinates
	case "sqlite":
		path, err := sqliteTargetPath(c.profile.DSN)
		if err != nil {
			return TargetDescriptor{}, err
		}
		canonical, err := canonicalFilePath(path)
		if err != nil {
			return TargetDescriptor{}, err
		}
		result.FilePath = canonical
	case "sqlserver":
		coordinates := DSNTargetFields(c.profile.DSN)
		if c.profile.Driver == "sqlserver" {
			var err error
			coordinates, err = SQLServerTargetFields(c.profile.DSN)
			if err != nil {
				return TargetDescriptor{}, err
			}
		}
		if strings.TrimSpace(coordinates["database"]) == "" {
			return TargetDescriptor{}, fmt.Errorf("SQL Server target requires an explicit database coordinate")
		}
		result.Coordinates = coordinates
	default:
		return TargetDescriptor{}, fmt.Errorf("unsupported database target backend %q", c.dialect)
	}
	return result, nil
}

func canonicalFilePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	return NormalizeFilePathCase(canonical), nil
}

func sqliteTargetPath(dsn string) (string, error) {
	if strings.HasPrefix(dsn, "file:") {
		parsed, err := url.Parse(dsn)
		if err != nil {
			return "", fmt.Errorf("invalid SQLite file DSN")
		}
		if parsed.Host != "" && parsed.Host != "localhost" {
			return "", fmt.Errorf("SQLite file DSN must name a local file")
		}
		if parsed.Opaque != "" {
			dsn = parsed.Opaque
		} else {
			dsn = parsed.Path
		}
	} else if strings.Contains(dsn, "?") {
		dsn, _, _ = strings.Cut(dsn, "?")
	}
	if filepath.Separator == '\\' && len(dsn) >= 4 && dsn[0] == '/' && dsn[2] == ':' && dsn[3] == '/' {
		dsn = dsn[1:]
	}
	dsn = filepath.FromSlash(dsn)
	if dsn == "" || dsn == ":memory:" || !filepath.IsAbs(dsn) {
		return "", fmt.Errorf("SQLite target requires an absolute on-disk path")
	}
	return dsn, nil
}

// QueryRows dispatches a read and records what it cost.
//
// The timing covers dispatch only - the driver's round trip and the first
// result batch - not the caller's scan loop, because a streamed result keeps
// arriving while the caller reads it. On a repository reached over the network
// that dispatch is the round trip, which is the number worth watching: query
// count says how many times the wire was crossed, and this says what the
// crossings cost. Exec records the same two numbers for a statement that
// returns no rows, so every statement is counted.
func (c *Client) QueryRows(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := c.db.QueryContext(ctx, query, args...)
	c.counters.observe(query, time.Since(started))
	return rows, err
}

// QueryMicros returns the total microseconds spent dispatching statements
// through QueryRows and Exec. It is intended for opt-in command diagnostics,
// not application behavior.
func (c *Client) QueryMicros() uint64 {
	return c.counters.Micros()
}

// QueryCount returns the number of statements dispatched through QueryRows and
// Exec. It is intended for opt-in command diagnostics, not application behavior.
func (c *Client) QueryCount() uint64 {
	return c.counters.Count()
}

type QueryFamilyCount struct {
	Family string `json:"family"`
	Count  uint64 `json:"count"`
}

// QueryFamilyCounts returns statement counts grouped by the first table after
// FROM, with statements lacking FROM grouped as "other". It is intended for
// opt-in command diagnostics, not application behavior.
func (c *Client) QueryFamilyCounts() []QueryFamilyCount {
	return c.counters.Families()
}

// statementFamily names the first table after FROM, upper-cased and
// unqualified. A statement with no FROM is "other": it read no single table by
// name, and reporting one anyway would name a table the statement did not read.
func statementFamily(query string) string {
	fields := strings.Fields(query)
	for i := 0; i+1 < len(fields); i++ {
		if !strings.EqualFold(fields[i], "from") {
			continue
		}
		family := strings.Trim(fields[i+1], "[]`\"")
		if dot := strings.LastIndex(family, "."); dot >= 0 {
			family = strings.Trim(family[dot+1:], "[]`\"")
		}
		return strings.ToUpper(family)
	}
	return "other"
}

func (c *Client) Ping(ctx context.Context) (ConnectionStatus, error) {
	start := time.Now()
	if err := c.db.PingContext(ctx); err != nil {
		return ConnectionStatus{}, err
	}

	return ConnectionStatus{
		Driver:  c.driver,
		Dialect: c.dialect,
		Status:  "ok",
		Latency: time.Since(start).Round(time.Millisecond).String(),
	}, nil
}

func (c *Client) Tables(ctx context.Context) ([]TableInfo, error) {
	if c.dialect == "access" {
		return c.accessRepositoryTables(ctx), nil
	}

	query, err := c.tablesQuery()
	if err != nil {
		return nil, err
	}

	rows, err := c.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []TableInfo
	for rows.Next() {
		var item TableInfo
		if err := rows.Scan(&item.Schema, &item.Name, &item.Type); err != nil {
			return nil, err
		}
		tables = append(tables, item)
	}
	return tables, rows.Err()
}

// AccessRelationTables enumerates physical Access tables through ODBC metadata,
// without reading a data row.
func (c *Client) AccessRelationTables(ctx context.Context) ([]TableInfo, error) {
	if c.dialect != "access" {
		return nil, fmt.Errorf("Access relation enumeration requires an Access client")
	}
	return listAccessODBCTables(ctx, c.profile.DSN)
}

func (c *Client) accessRepositoryTables(ctx context.Context) []TableInfo {
	candidates := []string{
		"APPLICATION", "APPLICATION_VIEW", "APPL_X_COMDESPREV", "APPL_X_DATAFILE", "APPL_X_DOCUMENT",
		"APPL_X_EMPDESIGN", "APPL_X_PAPERTYPE", "APPL_X_QUEUE", "APPL_X_STYLESHEET", "APPL_X_VARIABLE",
		"BANNER_PAGE", "COMPONENT", "COMPONENT_X_VAR", "DATAAREA", "DOCUMENT", "DOCUMENT_X_MESSAGE",
		"DOCUMENT_X_SECTION", "E_DEFAULT_VALUE", "E_LANGUAGE", "E_PAPERTYPE", "E_TEMPLATE", "E_VAR_X_E_VAR",
		"E_VAR_X_FUNC", "E_VAR_X_LOOKUP", "E_VARIABLE", "EFUNCTION", "EVERSION", "EX_DATAFILE", "EX_DATAFILE_AUX",
		"EX_DATAFILE_X_VAR", "FOLDER", "FORM_FIELD", "INSERT_DEVICE", "LAYOUT", "LIBRARYCOMPONENT", "LIBRARYRULE",
		"MESSAGE", "MESSAGETYPE", "NAMED_FLOW", "OUTDEV", "OUTPUT_QUEUE", "OUTPUT_Q_X_BANNER", "OUTPUT_Q_X_MESSAGE",
		"OUTQ_X_INSERTER", "PAGEFRAME", "PAGETEMPLATE", "REGIONAL_SETTINGS", "SECTION", "SECTION_X_PARA",
		"STYLE_SHEET", "SYSTEMTBL", "XMLAREA", "XMLLAYOUT",
	}
	tables := make([]TableInfo, 0, len(candidates))
	for _, table := range candidates {
		if err := ctx.Err(); err != nil {
			return tables
		}
		rows, err := c.db.QueryContext(ctx, fmt.Sprintf("SELECT TOP 1 * FROM %s", c.SQLDialect().QuoteIdent(table)))
		if err != nil {
			continue
		}
		_ = rows.Close()
		tables = append(tables, TableInfo{Name: table, Type: "TABLE"})
	}
	return tables
}

func (c *Client) Describe(ctx context.Context, table string) ([]ColumnInfo, error) {
	switch c.dialect {
	case "sqlserver":
		schema, name := c.splitSQLServerTable(table)
		rows, err := c.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
  COLUMN_NAME,
  DATA_TYPE,
  IS_NULLABLE,
  COALESCE(CAST(CHARACTER_MAXIMUM_LENGTH AS varchar(30)), '')
FROM INFORMATION_SCHEMA.COLUMNS
WHERE TABLE_SCHEMA = %s AND TABLE_NAME = %s
ORDER BY ORDINAL_POSITION`, c.parameter(1), c.parameter(2)), schema, name)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanColumns(rows)
	case "sqlite":
		rows, err := c.db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", c.SQLDialect().QuoteIdent(table)))
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var columns []ColumnInfo
		for rows.Next() {
			var cid int
			var name, dataType string
			var notNull int
			var defaultValue sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
				return nil, err
			}
			nullable := "yes"
			if notNull == 1 || pk == 1 {
				nullable = "no"
			}
			columns = append(columns, ColumnInfo{Name: name, Type: dataType, Nullable: nullable})
		}
		return columns, rows.Err()
	case "access":
		rows, err := c.db.QueryContext(ctx, fmt.Sprintf("SELECT TOP 1 * FROM %s", c.SQLDialect().QuoteIdent(table)))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		columnTypes, err := rows.ColumnTypes()
		if err != nil {
			return nil, err
		}
		columns := make([]ColumnInfo, 0, len(columnTypes))
		for _, columnType := range columnTypes {
			nullable := ""
			if value, ok := columnType.Nullable(); ok {
				if value {
					nullable = "yes"
				} else {
					nullable = "no"
				}
			}
			length := ""
			if value, ok := columnType.Length(); ok {
				length = fmt.Sprint(value)
			}
			columns = append(columns, ColumnInfo{
				Name:     columnType.Name(),
				Type:     columnType.DatabaseTypeName(),
				Nullable: nullable,
				Length:   length,
			})
		}
		return columns, nil
	default:
		return nil, fmt.Errorf("schema describe is not implemented for dialect %q (driver %q)", c.dialect, c.driver)
	}
}

// SQLDialect returns the syntax family and transport configured for this client.
func (c *Client) SQLDialect() Dialect {
	return NewDialect(c.driver, c.dialect, c.profile.Schema)
}

func (c *Client) parameter(index int) string { return c.SQLDialect().Param(index) }

// TablesQueryForDialect is the one table-listing statement a dialect has. An
// adapter that must enumerate inside its own transaction runs this on the
// transaction, never on the pool: a SQL Server profile pins one connection in
// total, so a pool read would wait for the connection the transaction holds.
func TablesQueryForDialect(dialect Dialect) (string, error) {
	return (&Client{dialect: dialect.sqlDialect}).tablesQuery()
}

func (c *Client) tablesQuery() (string, error) {
	switch c.dialect {
	case "sqlserver":
		return `
SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE
FROM INFORMATION_SCHEMA.TABLES
ORDER BY TABLE_SCHEMA, TABLE_NAME`, nil
	case "sqlite":
		return `
SELECT '' AS table_schema, name, type
FROM sqlite_master
WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite_%'
ORDER BY name`, nil
	default:
		return "", fmt.Errorf("schema table listing is not implemented for dialect %q (driver %q)", c.dialect, c.driver)
	}
}

func scanColumns(rows *sql.Rows) ([]ColumnInfo, error) {
	var columns []ColumnInfo
	for rows.Next() {
		var item ColumnInfo
		if err := rows.Scan(&item.Name, &item.Type, &item.Nullable, &item.Length); err != nil {
			return nil, err
		}
		columns = append(columns, item)
	}
	return columns, rows.Err()
}

// splitSQLServerTable resolves a table argument into the schema and table name
// to look up in INFORMATION_SCHEMA. An unqualified name belongs to the schema
// the profile configures, not to dbo: a repository that lives in a named schema
// is the case this CLI is pointed at, and defaulting to dbo would answer
// `describe APPLICATION` with an empty column list rather than with the table's
// columns. dbo remains the fallback when the profile names no schema, which is
// what SQL Server itself would resolve the bare name to.
func (c *Client) splitSQLServerTable(table string) (string, string) {
	parts := strings.SplitN(table, ".", 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	if schema := strings.TrimSpace(c.profile.Schema); schema != "" {
		return schema, strings.TrimSpace(table)
	}
	return "dbo", strings.TrimSpace(table)
}
