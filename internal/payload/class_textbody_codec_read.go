package payload

// ReadTextRecord reads one text-body record. The paragraph values and runs are
// projected as they are read instead of being kept as a tree: on a large
// package those two lists hold most of the record's nodes.
func ReadTextRecord(c *Cursor) TextRecord {
	return readTextRecordBody(c, databaseContext())
}
