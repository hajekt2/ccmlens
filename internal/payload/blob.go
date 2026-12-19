package payload

// The blob families: SECTION, MESSAGE and STYLE_USE.
//
// A SECTION.CONTENT value is not the section class itself: it is a framed
// object at class base 100 read by the section blob reader. MESSAGE.CONTENT
// uses the same arrangement for messages. Both put their fields into
// variable-length blocks, so a payload is a version word, a short run of plain
// fields, and then blocks that declare their own sizes.

// A BlobPayload is one whole SECTION, MESSAGE or STYLE_USE value.
type BlobPayload struct {
	Version Version
	// Words are the plain fields between the version and the first block. A
	// message stores two: an unnamed leading word and the count of the tab
	// lists below.
	Words []int32
	// TabLists are a message's tab-order tables, in stored order. Empty on the
	// other two families.
	TabLists []MessageTabList
	// MessageMetadataRecord is the metadata-properties object carried by MESSAGE block
	// 104. It is absent when the message version predates the block.
	MessageMetadataRecord *MetadataRecord
	// MessageStoredLiveControlProperties is the bounded stored editable-properties object
	// carried by MESSAGE block 103. Its one stored member is the live
	// editable-property OI.
	MessageStoredLiveControlProperties *StoredLiveControlProperties
	// MessageTailOffset and MessageTailBytes bound the block region after the
	// tab lists. They are zero for a failed read.
	MessageTailOffset int
	MessageTailBytes  int
	// MessageMetadataRecordOffset is the start of the nested metadata-properties body
	// inside outer message block 104, relative to the complete MESSAGE payload.
	MessageMetadataRecordOffset int
	// Blocks is the number of blocks the reader stepped over.
	Blocks int
	// ParagraphFormat is the paragraph formatting a STYLE_USE row wraps.
	ParagraphFormat *ParagraphFormat
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset after the object's terminator, which for these
	// families is the end of the payload.
	End int
}

// A MessageTabList is one of the tab-order tables a page carries.
//
// A message holds a map of them keyed by Selector, the same word stored ahead
// of each list. The key is carried as a number rather than a label because the
// format names no values.
//
// The list itself is the ordinary TabOrderList: the objects on the page that
// take focus, and the position each holds in the sequence.
type MessageTabList struct {
	Selector int32
	Order    []TabOrderEntry
}

// SectionBlobBase and MessageBlobBase are the class bases of the two blob
// readers. Both are 100, so their first block ordinal is 102.
//
// StyleUseBlobBase is the outer object of a STYLE_USE row, which wraps a
// paragraph value rather than carrying fields of its own.
const (
	SectionBlobBase  int32 = 100
	MessageBlobBase  int32 = 100
	StyleUseBlobBase int32 = 91
)

// ReadMessageBlob reads a MESSAGE.CONTENT value.
//
// A message blob is a word, a count, and then that many tab lists, each one a
// selector word followed by a TabOrderList. That list is the same one a drawing
// object carries: a count and that many pairs of words, with no framing.
//
// Below version messageLiveControlPropertiesBelow a message stores a presence
// word before the count, followed by an editable-properties record when the
// word is non-zero. The reader reads that record so an older message is read
// field by field.
func ReadMessageBlob(data []byte) BlobPayload {
	c := New(data)
	obj := ReadObject(c, MessageBlobBase)
	RequireVersion(c, MessageBlobVersions, obj.Version)
	words := make([]int32, 0, 2)
	words = append(words, c.I32())

	if int32(obj.Version) < messageLiveControlPropertiesBelow {
		if c.I32() != 0 {
			ReadLiveControlProperties(c)
		}
	}
	count := c.I32()
	words = append(words, count)
	if c.Err() != nil {
		return BlobPayload{Version: obj.Version, Words: words}
	}
	if count < 0 || int64(count)*messageTabRecordMinBytes > int64(c.Remaining()) {
		c.Fail(ErrMismatch)
		return BlobPayload{Version: obj.Version, Words: words}
	}
	lists := make([]MessageTabList, 0, count)
	for i := int32(0); i < count && c.Ok(); i++ {
		list := MessageTabList{Selector: c.I32()}
		list.Order = ReadTabOrderList(c)
		lists = append(lists, list)
	}
	tailOffset := c.At()
	out := readMessageBlobTail(c, obj, words)
	if c.Err() == nil {
		out.TabLists = lists
		out.MessageTailOffset = tailOffset
		out.MessageTailBytes = out.End - tailOffset
	}
	return out
}

// readMessageBlobTail reads the three post-tab blocks.
//
// Outer block 102 is stepped over by its declared size. Block 103
// is read as its bounded nested stored editable-properties object. Block 104
// carries a nested metadata-properties object read by the same reader used for
// drawing objects and text links.
func readMessageBlobTail(c *Cursor, obj *Object, words []int32) BlobPayload {
	out := BlobPayload{Version: obj.Version, Words: words}
	for block := int32(102); block <= 104 && c.Ok(); block++ {
		if !obj.Version.Has(block) {
			continue
		}
		end, present := obj.BlockBody(SizeVariable)
		if !present {
			continue
		}
		body := c.Bytes(end - c.At())
		bodyOffset := c.At() - len(body)
		obj.EndBlock(end)
		if body == nil {
			continue
		}
		if block == 103 {
			nested := New(body)
			editable := ReadStoredLiveControlProperties(nested)
			if nested.Err() != nil || nested.At() != len(body) {
				if nested.Err() != nil {
					c.Fail(nested.Err())
				} else {
					c.Fail(ErrMismatch)
				}
				continue
			}
			out.MessageStoredLiveControlProperties = &editable
		}
		if block != 104 {
			continue
		}
		out.MessageMetadataRecordOffset = bodyOffset
		nested := New(body)
		meta := ReadMetadataRecord(nested)
		if nested.Err() != nil || nested.At() != len(body) {
			if nested.Err() != nil {
				c.Fail(nested.Err())
			} else {
				c.Fail(ErrMismatch)
			}
			continue
		}
		out.MessageMetadataRecord = &meta
	}
	obj.End()
	if c.Err() == nil {
		out.End = c.At()
	}
	return out
}

// messageLiveControlPropertiesBelow gates the editable properties a message can
// carry, and messageTabRecordMinBytes is the smallest tab record: one word and
// an empty list's count.
const (
	messageLiveControlPropertiesBelow int32 = 103
	messageTabRecordMinBytes                = 8
)
