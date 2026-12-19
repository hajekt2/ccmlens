package payload

func readDeclaredTableRecord(c *Cursor, baseVersion int32, reader codecListItemReader) (TableRecord, codecValue) {
	context := tableContext(baseVersion)
	value := decodeCodecContextWithListItemReader(c, &tableRecordCodec, 0, true, nil, "", context, nil, "", reader)
	table := projectTableRecord(value, baseVersion)
	if !c.Ok() {
		table.Stopped = c.Stop()
		if table.Stopped == "" {
			table.Stopped = boundaryTableRecordRecord
		}
	}
	return table, value
}
