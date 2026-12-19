package sqlstore

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (store *Store) StreamIntBlob(ctx context.Context, tableName, integerField, blobField string, visit func(int64, []byte) error) (rowstore.BlobStreamStats, error) {
	stats := rowstore.BlobStreamStats{}
	if err := ctx.Err(); err != nil {
		return stats, err
	}
	table, err := store.table(tableName)
	if err != nil {
		return stats, err
	}
	integer, integerOK := table.Column(integerField)
	blob, blobOK := table.Column(blobField)
	if visit == nil || !integerOK || (integer.Type.Kind != catalog.TypeInt32 && integer.Type.Kind != catalog.TypeInt16) || !blobOK || blob.Type.Kind != catalog.TypeBlob {
		return stats, storeErr(rowstore.ErrorUnsupported, "stream", table.Name, "registered integer and BLOB fields and a callback required")
	}
	// Qualifying fields prevents absent SQLite quoted identifiers from becoming
	// string literals. No alias is put on the selected fields (ACE Memo/BLOB).
	alias := store.config.QuoteIdentifier("streamed")
	scalar := alias + "." + store.config.QuoteIdentifier(integer.Name)
	payload := alias + "." + store.config.QuoteIdentifier(blob.Name)
	query := "select " + scalar + ", " + payload + " from " + store.config.TableName(table.Name) + " AS " + alias + " where " + payload + " is not null"
	stats.Statements = 1
	rows, err := store.client.QueryRows(ctx, query)
	if err != nil {
		return stats, store.wrapDBError("stream", table.Name, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		var code int64
		var content []byte
		// database/sql copies a []byte destination; the callback may retain it
		// across subsequent scans without depending on a driver's scratch buffer.
		if err := rows.Scan(&code, &content); err != nil {
			return stats, store.wrapDBError("stream", table.Name, err)
		}
		stats.Rows++
		stats.Bytes += int64(len(content))
		if err := visit(code, content); err != nil {
			return stats, err
		}
	}
	if err := rows.Err(); err != nil {
		return stats, store.wrapDBError("stream", table.Name, err)
	}
	if err := ctx.Err(); err != nil {
		return stats, err
	}
	return stats, rows.Close()
}

var _ rowstore.IntBlobReader = (*Store)(nil)
