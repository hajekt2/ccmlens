package payload

// ReadGroupRecord reads the derived part of a group component: its version and
// the identifiers of its members, in stored order.
func ReadGroupRecord(c *Cursor) GroupRecord {
	group := GroupRecord{}
	visit := func(scope string, field *codecField, v codecProjectionValue, listItem bool) {
		if scope == "" && field.name == "Members" && listItem {
			group.Members = append(group.Members, 0)
			return
		}
		if scope == "Members" && field.name == "Identifier" {
			group.Members[len(group.Members)-1] = int32(v.word)
		}
	}
	value := decodeCodecContext(c, &groupRecordCodec, 0, false, visit, "", databaseContext())
	group.Version = value.version
	if c.Ok() {
		group.End = value.end
	}
	return group
}
