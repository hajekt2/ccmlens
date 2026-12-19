package exstream

// Decoder batches retain at most 512 rows and 8 MiB of payload bytes, except
// one independently larger BLOB. Consumption is synchronous; no batch escapes.
type contentHealthBatch struct {
	rows  []contentDecodeHealthRow
	bytes int
}

func newContentHealthBatch() *contentHealthBatch {
	return &contentHealthBatch{rows: make([]contentDecodeHealthRow, 0, contentDecodeHealthBatchSize)}
}

func (batch *contentHealthBatch) append(row contentDecodeHealthRow, consume func([]contentDecodeHealthRow)) {
	if len(batch.rows) > 0 && len(row.content) > contentDecodeHealthBatchBytes-batch.bytes {
		batch.flush(consume)
	}
	batch.rows = append(batch.rows, row)
	batch.bytes += len(row.content)
	if len(batch.rows) == contentDecodeHealthBatchSize || batch.bytes >= contentDecodeHealthBatchBytes {
		batch.flush(consume)
	}
}

func (batch *contentHealthBatch) flush(consume func([]contentDecodeHealthRow)) {
	if len(batch.rows) == 0 {
		return
	}
	consume(batch.rows)
	// Clear the whole used slice so a shorter next batch retains no old BLOBs.
	clear(batch.rows)
	batch.rows = batch.rows[:0]
	batch.bytes = 0
}
