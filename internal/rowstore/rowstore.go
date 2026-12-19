// Package rowstore defines the typed read port used by the design model. Text
// and Memo values preserve NULL and zero-length strings as distinct states.
package rowstore

import (
	"context"
)

// Row maps catalog column names to typed values. Adapters emit SQL columns and
// decode selected values in the catalog's declared order.
type Row map[string]Value

// Comparison names how a Term compares its column with Values. The zero value
// is equality.
type Comparison string

const (
	// MatchEqual keeps a column equal to the single value, or one of the values of
	// an IN list. Three-valued logic drops a row whose column is NULL.
	MatchEqual Comparison = ""
	// MatchAtLeast keeps a column that is not below the single value (>=), which
	// states an identity floor without listing every value above it.
	MatchAtLeast Comparison = "at_least"
	// MatchNotEqual keeps a column that is NULL or differs from every value, so a
	// hierarchy's root namespace stays a match where the equality negation would
	// drop it as unknown. It states the stored `folder.IsNull() || value != x`
	// test without reading the row x names.
	MatchNotEqual Comparison = "not_equal"
)

// Term matches one column against one value, one identity floor, or a set of
// values it must differ from.
type Term struct {
	Column string
	Values []Value
	// Comparison is how the column is compared with Values. A term with more than
	// one value states an IN list, which only MatchEqual and MatchNotEqual admit.
	Comparison Comparison
}

// Predicate is a conjunction of equality or IN terms. A term with one value is
// equality; one with multiple values is an IN list. Empty lists are invalid.
// Text predicates use backend comparison rules: case-insensitive on Access and
// case-sensitive on SQLite. SQL Server adapters follow their configured
// collation. Text operands need valid UTF-8 but need not fit the column's
// stored width; comparisons bind the full caller value without truncation.
// DateTime values use one canonical `T` spelling, which matches the stored date
// spelling. SQLite predicates match that and space spelling as equal calendar
// values; text ordering across mixed spellings has no chronological meaning and
// must not be used for ordering.
type Predicate []Term

// OrderTerm orders a projection by a catalog column. Callers include key columns
// to break ties. Omitted ordering retains ascending primary-key order.
type OrderTerm struct {
	Column     string
	Descending bool
}

// TextMatch is a case-folded search on one text column. Literal quotes LIKE
// metacharacters; otherwise Pattern uses the backend's wildcard grammar. Exact
// compares the whole value instead of containing it, which is how a name
// selects one object without letting the count of names that contain it decide
// whether it resolves; Literal has no meaning once Exact is set.
type TextMatch struct {
	Column  string
	Pattern string
	Literal bool
	Exact   bool
}

// GreatestPerKey selects rows whose Column equals the maximum for Key in the
// same table. Predicate filters that history independently of outer filters.
type GreatestPerKey struct {
	Key, Column string
	Predicate   Predicate
	// IncludeNull selects a NULL row when every matching history value is NULL.
	// False retains SQL MAX equality semantics, which omit that identity.
	IncludeNull bool
}

// Projection is a scalar field read with optional search and per-key selection.
// A zero Limit reads a complete filtered or greatest-per-key set; unfiltered
// projections need a bound. TextFields decode scalar and Memo columns as
// transport text, not typed values. Blob and unknown columns are refused. This
// permits discovery to report unrecorded lifecycle codes without inventing
// zero, including old converted INTEGER columns containing empty text.
type Projection struct {
	Fields     []string
	TextFields []string
	Predicate  Predicate
	// Any matches a disjunction of nonempty conjunctions (for paired owner keys).
	Any []Predicate
	// NonNull filters catalog columns before ordering and the bound.
	NonNull []string
	// Distinct applies to the selected fields before ordering and the bound.
	Distinct bool
	// Exclude drops a row that matches any term, so one projection can state
	// independent exclusions; each term is an equality or IN list, and three-valued
	// logic drops a row whose comparison is unknown.
	Exclude Predicate
	// AntiJoin requires that no row of Table names this row through Column.
	// Predicate narrows which reference rows count, which is how one caller
	// states that no row places this object in the Trashcan. The family is read
	// once per statement and compared against the bound set, so a NULL reference
	// column, or a NULL key, keeps the row rather than dropping it as an equality
	// would.
	AntiJoin []AntiJoin
	Match    *TextMatch
	Greatest *GreatestPerKey
	Limit    int
	Order    []OrderTerm
}

// AntiJoin states that no row in another table may point at the projection's
// own row. Column is the reference column and KeyColumn is the column it
// compares with, both in Table; an absent KeyColumn means the primary identity
// column OI.
type AntiJoin struct {
	Table     string
	Column    string
	KeyColumn string
	Predicate Predicate
}

type Isolation string

const (
	IsolationSerializable  Isolation = "serializable"
	IsolationDriverDefault Isolation = "driver-default"
)

// TargetDescriptor identifies the database without carrying credentials.
// FilePath is set for local Access and SQLite files; server adapters put only
// explicit, non-secret target coordinates in Coordinates.
type TargetDescriptor struct {
	Backend     string            `json:"backend"`
	FilePath    string            `json:"file_path,omitempty"`
	Coordinates map[string]string `json:"coordinates,omitempty"`
}

// Counters count SQL statements dispatched within one transaction.
type Counters struct {
	Statements uint64
}

// ScalarScanner visits catalog scalar rows in primary-key order without
// retaining them or supplying complete stored rows. A visitor returns false to
// stop; the cursor is closed before the method returns. Visitors must not issue
// nested database reads. Blob, Memo and unknown columns are refused. It is
// optional so in-memory test transactions need not support scans.
type ScalarScanner interface {
	ScanScalarColumns(context.Context, string, []string, []string, func(Row) (bool, error)) error
}
