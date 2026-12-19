package database

import (
	"database/sql"
)

// Tx is a transaction with the same QueryRows shape as Client. The counters are
// its own rather than the client's, so a command that opens a transaction
// reports what the transaction cost it, not what the whole run cost.
type Tx struct {
	tx       *sql.Tx
	counters *counters
}

func (t *Tx) Rollback() error { return t.tx.Rollback() }
