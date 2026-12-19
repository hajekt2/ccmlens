package database

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
)

// Dialect builds SQL for the reader, row store and database client.
// It separates the transport from the statement's syntax family,
// because ODBC carries both Access and SQL Server: parameter markers follow the
// transport (ODBC is positional whatever it reaches), while table quoting,
// schema qualification and every function name follow the syntax family.
type Dialect struct {
	driver     string
	sqlDialect string
	schema     string
}

// NewDialect builds the dialect for a transport and the SQL syntax family
// reached over it. An empty sqlDialect resolves the same way a profile's does,
// through the one rule in the config package.
func NewDialect(transport, sqlDialect, schema string) Dialect {
	return Dialect{
		driver:     strings.ToLower(strings.TrimSpace(transport)),
		sqlDialect: config.NormalizeDialect(transport, sqlDialect),
		schema:     strings.TrimSpace(schema),
	}
}

// Driver returns the transport, which is what decides parameter marker syntax.
// Anything that depends on SQL syntax must ask IsAccess or IsSQLServer instead:
// the transport does not identify the syntax family once ODBC carries two.
func (d Dialect) Driver() string {
	return d.driver
}

func (d Dialect) IsAccess() bool {
	return d.sqlDialect == "access"
}

func (d Dialect) IsSQLServer() bool {
	return d.sqlDialect == "sqlserver"
}

// IsSQLite reports whether this dialect uses SQLite syntax.
func (d Dialect) IsSQLite() bool {
	return d.sqlDialect == "sqlite"
}

func (d Dialect) Table(name string) string {
	switch d.sqlDialect {
	case "sqlserver":
		if d.schema == "" {
			return quoteBracket("dbo") + "." + quoteBracket(name)
		}
		return quoteBracket(d.schema) + "." + quoteBracket(name)
	case "access":
		return quoteBracket(name)
	default:
		return quoteSQLite(name)
	}
}

// QuoteIdent quotes a column or alias for the SQL syntax family in use. It
// keys on the family rather than the transport because a SQL Server repository
// reached through ODBC needs SQL Server quoting; that the bracket form happens
// to be identical to Access's is a coincidence, not something to rely on.
func (d Dialect) QuoteIdent(identifier string) string {
	switch d.sqlDialect {
	case "sqlserver":
		return quoteBracket(identifier)
	case "access":
		return quoteBracket(identifier)
	default:
		return quoteSQLite(identifier)
	}
}

func (d Dialect) Param(index int) string {
	if d.driver == "sqlserver" {
		return fmt.Sprintf("@p%d", index)
	}
	return "?"
}

func (d Dialect) LimitSuffix(limit int) string {
	if limit <= 0 || d.usesTopClause() {
		return ""
	}
	return fmt.Sprintf(" LIMIT %d", limit)
}

func (d Dialect) TopClause(limit int) string {
	if limit <= 0 || !d.usesTopClause() {
		return ""
	}
	if d.IsAccess() {
		return fmt.Sprintf("TOP %d ", limit)
	}
	return fmt.Sprintf("TOP (%d) ", limit)
}

func (d Dialect) ByteLength(expr string) string {
	switch d.sqlDialect {
	case "sqlserver":
		return "DATALENGTH(" + expr + ")"
	case "access":
		return "LenB(" + expr + ")"
	default:
		return "length(" + expr + ")"
	}
}

// Coalesce returns expr unless it is null, in which case it returns fallback.
//
// Access has no COALESCE. Nz is not the substitute either: it belongs to the
// Access application, not to the database engine ODBC talks to, so a statement
// that names it fails outside Access itself. IIf and IsNull are engine
// functions and are what a query sent over ODBC can rely on.
func (d Dialect) Coalesce(expr, fallback string) string {
	if d.IsAccess() {
		return "IIf(IsNull(" + expr + "), " + fallback + ", " + expr + ")"
	}
	return "coalesce(" + expr + ", " + fallback + ")"
}

func (d Dialect) usesTopClause() bool {
	return d.IsSQLServer() || d.IsAccess()
}

func quoteBracket(identifier string) string {
	return "[" + strings.ReplaceAll(identifier, "]", "]]") + "]"
}

func quoteSQLite(identifier string) string {
	return `"` + strings.ReplaceAll(identifier, `"`, `""`) + `"`
}

// Schema returns the configured schema, without substituting the table fallback.
func (d Dialect) Schema() string { return d.schema }

// Present distinguishes a non-NULL payload from NULL, including empty payloads.
func (d Dialect) Present(expr string) string {
	if d.IsAccess() {
		return "IIf(IsNull(" + expr + "),0,1)"
	}
	return "case when " + expr + " is null then 0 else 1 end"
}

// BytesOrZero counts binary bytes and maps NULL to zero.
func (d Dialect) BytesOrZero(expr string) string {
	if d.IsAccess() {
		return "IIf(IsNull(" + expr + "),0,LenB(" + expr + "))"
	}
	return "case when " + expr + " is null then 0 else " + d.ByteLength(expr) + " end"
}

// ContentBytes projects the byte count of a binary payload and reports whether
// the projection is the payload itself, whose bytes the caller must count.
//
// Only Access answers the second return value true: it has no expression for
// the byte count of an OLE value. LenB coerces the stored bytes to UTF-16 text
// and reports twice the character count, so it needs a whole code unit for the
// last byte: an even byte count is reported exactly and an odd one is rounded
// up by one. The coercion pads by one byte at most, and that is indistinguishable
// from a real trailing zero byte, so no SQL form can recover the count exactly.
func (d Dialect) ContentBytes(expr string) (projection string, payload bool) {
	if d.IsAccess() {
		return expr, true
	}
	return d.BytesOrZero(expr), false
}

// Empty reports a non-NULL payload with zero bytes.
func (d Dialect) Empty(expr string) string {
	if d.IsAccess() {
		return "IIf(Not IsNull(" + expr + ") And LenB(" + expr + ")=0,1,0)"
	}
	return "case when " + expr + " is not null and " + d.ByteLength(expr) + " = 0 then 1 else 0 end"
}
