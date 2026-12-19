package payload

// readReferenceRecord reads the derived class using the parent drawing-object
// version for its field gates, and returns the decoded field tree with it.
func readReferenceRecord(c *Cursor, baseVersion int32) (ReferenceRecord, codecValue) {
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	value := decodeCodecContext(c, &referenceRecordCodec, 0, true, nil, "", context)
	field := func(name string) *codecValue { return value.field(name) }
	word := func(name string) int32 {
		if f := field(name); f != nil {
			return int32(f.word)
		}
		return 0
	}
	list := func(name string) []int32 {
		f := field(name)
		if f == nil {
			return nil
		}
		out := make([]int32, len(f.words))
		for i, item := range f.words {
			out[i] = int32(item)
		}
		if f.words == nil {
			out = make([]int32, len(f.children))
			for i, item := range f.children {
				out[i] = int32(item.field("RawWord").word)
			}
		}
		return out
	}

	r := ReferenceRecord{Version: value.version, HasVersion: value.hasVersion}
	r.RuleOverridden = word("RuleOverridden")
	present := func(name string) bool {
		f := field(name)
		return f != nil && f.end > f.start
	}
	r.ImageOI, r.HasImageOI = word("ImageOI"), present("ImageOI")
	r.SortVariableOI, r.SortVariableIndex = word("SortVariableOI"), word("SortVariableIndex")
	r.HasSortVariable = present("SortVariableOI") && present("SortVariableIndex")
	r.TabIndex, r.HasTabIndex = word("TabIndex"), present("TabIndex")
	r.PageNumber, r.HasPageNumber = word("PageNumber"), present("PageNumber")
	r.Field1 = word("Field1")
	if f := field("Field1"); f != nil {
		r.Field1At = f.start
	}
	r.HasField1 = present("Field1")
	r.List1, r.List2, r.List3 = list("List1"), list("List2"), list("List3")
	if c.Err() == nil {
		r.End = c.At()
	}
	return r, value
}
