package database

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// BeginTx starts a transaction and returns it as a Tx.
//
// The caller ends the transaction; nothing here ends it implicitly.
//
// sql.Tx pins one pooled connection, and a pool of one is a deadlock for any
// code that opens a nested cursor on the same profile. Reads inside a
// transaction must therefore drain and close their rows before the next
// statement; that is the constraint this package's design respects.
func (c *Client) BeginTx(ctx context.Context, opts *sql.TxOptions) (*Tx, error) {
	sqlTx, err := c.db.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: sqlTx, counters: newCounters()}, nil
}

func (t *Tx) QueryRows(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := t.tx.QueryContext(ctx, query, args...)
	t.counters.observe(query, time.Since(started))
	return rows, err
}

// QueryCount reports how many statements this transaction dispatched.
func (t *Tx) QueryCount() uint64 { return t.counters.Count() }

func splitConnectionStringFields(dsn string) []string {
	fields := make([]string, 0, strings.Count(dsn, ";")+1)
	start := 0
	hasEquals := false
	valueStarted := false
	inBraces := false
	inQuotes := false
	for i := 0; i < len(dsn); i++ {
		character := dsn[i]
		if inBraces {
			if character == '}' {
				if i+1 < len(dsn) && dsn[i+1] == '}' {
					i++
					continue
				}
				inBraces = false
			}
			continue
		}
		if inQuotes {
			if character == '"' {
				if i+1 < len(dsn) && dsn[i+1] == '"' {
					i++
					continue
				}
				inQuotes = false
			}
			continue
		}
		switch character {
		case ';':
			fields = append(fields, dsn[start:i])
			start = i + 1
			hasEquals = false
			valueStarted = false
		case '=':
			hasEquals = true
		default:
			if hasEquals && !valueStarted && character != ' ' && character != '\t' && character != '\r' && character != '\n' {
				valueStarted = true
				inBraces = character == '{'
				inQuotes = character == '"'
			}
		}
	}
	return append(fields, dsn[start:])
}

// SQLServerDateTimeParameter preserves SQL Server's 1/300-second DATETIME
// ticks. Plain time.Time is sent as datetimeoffset(7), which can make an equal
// DATETIME compare unequal after the driver's millisecond decoding.
func SQLServerDateTimeParameter(value time.Time) any { return mssql.DateTime1(value) }

// SQLServerTargetFields uses the native driver's own parser, including instance
// paths, query ports and ADO aliases. Only explicit target coordinates escape;
// never return the Config (which also carries credentials) or raw parse errors.
func SQLServerTargetFields(dsn string) (map[string]string, error) {
	cfg, err := msdsn.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid SQL Server DSN; cannot determine the target coordinates")
	}
	return map[string]string{
		"server": cfg.Host, "instance": cfg.Instance,
		"port": strconv.FormatUint(cfg.Port, 10), "database": cfg.Database,
		"protocols":     strings.Join(cfg.Protocols, ","),
		"server_target": cfg.Parameters["server"], "pipe": cfg.Parameters["pipe"],
		"failover_partner": cfg.FailOverPartner, "failover_port": strconv.FormatUint(cfg.FailOverPort, 10),
	}, nil
}

// DSNTargetFields returns only database coordinates, never credentials or an
// arbitrary connection string. It respects ODBC braced/quoted semicolons.
func DSNTargetFields(dsn string) map[string]string {
	result := map[string]string{}
	for _, field := range splitConnectionStringFields(dsn) {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		name := normalizeDSNKey(key)
		if name == "initialcatalog" {
			name = "database"
		}
		switch name {
		case "server", "database", "dsn", "dbq", "port", "instance", "address", "addr", "networkaddress", "datasource", "pipe", "protocol", "failoverpartner", "failoverport":
			value = strings.TrimSpace(value)
			if len(value) >= 2 {
				if value[0] == '{' && value[len(value)-1] == '}' {
					value = strings.ReplaceAll(value[1:len(value)-1], "}}", "}")
				} else if value[0] == '"' && value[len(value)-1] == '"' {
					value = strings.ReplaceAll(value[1:len(value)-1], `""`, `"`)
				}
			}
			result[name] = value
		}
	}
	return result
}

func normalizeDSNKey(key string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "\t", "").Replace(key))
}
