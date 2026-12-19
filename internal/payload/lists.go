package payload

// Counted lists fail before allocating when their size exceeds the payload.

// readWordList reads a run of count words, failing rather than allocating when
// the count cannot fit in what is left.
func readWordList(c *Cursor, count int32) []int32 {
	if c.Err() != nil {
		return nil
	}
	if count < 0 || int64(count)*4 > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return nil
	}
	if count == 0 {
		return nil
	}
	list := make([]int32, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		list = append(list, c.I32())
	}
	return list
}
