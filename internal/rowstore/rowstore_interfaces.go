package rowstore

import "context"

// Capabilities describes what an adapter supports for reads.
type Capabilities struct {
	// ReadBatchSize is the adapter's batch hint. Compound predicates must also
	// account for their total parameter count.
	ReadBatchSize int
	Backend       string
	LOBComparison bool
	Isolation     Isolation
}

// Store is the persistence contract for reads.
type Store interface {
	// ListTables enumerates physical names without loading columns or payloads.
	// The returned count includes adapter metadata statements.
	ListTables(context.Context) ([]TableSchema, uint64, error)
	// Capabilities reports backend syntax, comparison and transaction behavior.
	Capabilities() Capabilities
	// Begin starts an explicit read transaction. Callers must roll it back when
	// done.
	Begin(context.Context) (Transaction, error)
}

// Transaction is a read transaction.
type Transaction interface {
	ReadByPrimaryKey(context.Context, string, Row) (Row, error)
	ReadWhere(context.Context, string, Predicate, int) ([]Row, bool, error)
	ReadFieldsWhere(context.Context, string, []string, Predicate, int, ...OrderTerm) ([]Row, bool, error)
	ReadProjection(context.Context, string, Projection) ([]Row, error)
	ReadScalarColumns(context.Context, string, []string, []string) ([]Row, error)
	CountWhere(context.Context, string, Predicate) (int64, error)
	Counters() Counters
	Rollback() error
}
