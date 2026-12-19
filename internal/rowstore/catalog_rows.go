package rowstore

import "context"

// CatalogRowSelector names the one required exact-row selection mode. The
// caller supplies exactly one; there is no implicit enumeration and no caller
// WHERE, ORDER BY or SQL expression.
type CatalogRowSelector string

const (
	// CatalogRowSelectKey addresses one row by every primary-key component.
	// Zero and negative stored keys are addressable: this is a read seam, not a
	// positive-OI policy.
	CatalogRowSelectKey CatalogRowSelector = "key"
	// CatalogRowSelectHistory pages every stored VERSION of one OI, but only on
	// a table whose catalog primary key is exactly (OI, VERSION). It means
	// physically stored versions, never approved/latest lifecycle selection.
	CatalogRowSelectHistory CatalogRowSelector = "history"
	// CatalogRowSelectPage enumerates a whole table in complete primary-key order.
	CatalogRowSelectPage CatalogRowSelector = "page"
)

// CatalogRowRead carries selection mechanics only. The model owns the semantic
// policy: it resolves the table through the catalog, drops excluded and
// un-opted sensitive columns from Columns, and resolves the byte and row bounds.
// The adapter owns configured schema qualification, quoting and parameter
// grammar, and never accepts caller SQL.
//
// Columns lists the catalog columns the adapter may fetch, in catalog order.
// It must contain every primary-key column, because keyset paging compares the
// complete key. Key columns may therefore cross this boundary even when their
// values are restricted; the model keeps them out of default output.
type CatalogRowRead struct {
	Table    string
	Selector CatalogRowSelector
	// Key holds the selector's key cells: every primary-key column for the key
	// selector, or just OI for the history selector.
	Key Row
	// AfterKey holds a complete primary key from the previous page. It is input
	// data, never trusted SQL, and is re-validated before use.
	AfterKey Row
	Columns  []string
	Limit    int
	// MaxCellBytes bounds raw payload (with a fixed scalar allowance).
	// Variable-size values require a SQL-side bound before client
	// materialization; adapters without that transport refuse the read.
	MaxCellBytes int64
	// MaxPageBytes uses conservative JSON-aware accounting, including cell
	// structure, escaping, base64, descriptors and continuation. It is not the
	// sum of raw cell sizes.
	MaxPageBytes int64
}

// CatalogRowPage is one bounded page of stored rows in complete primary-key
// order. Rows carry one value per requested column and no other column.
//
// The key probe and the value fetch are independent reads, not a transaction-
// consistent snapshot. A probed key that disappears before the value fetch is a
// retryable refusal, never a silently skipped row.
type CatalogRowPage struct {
	Rows         []Row
	HasMore      bool
	NextAfterKey Row
	// Statements counts the SQL statements this read dispatched, including the
	// physical closure check, the key probe and every value batch.
	Statements uint64
}

// CatalogRowReader is the store-level exact-row read port. It is optional:
// adapters without exact-row scanning and in-memory test stores need not
// implement it. It reads stored rows with no approval/latest, Trashcan, expiry
// or owner filter, and it supplies neither effective defaults, decoded
// payloads, nor complete stored rows.
type CatalogRowReader interface {
	ReadCatalogRows(context.Context, CatalogRowRead) (CatalogRowPage, error)
}
