package exstream

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// MESSAGE.CONTENT framing.
//
// The gate is the sequential reader. payload.ReadMessageBlob walks the object
// by its declared structure - a version word, a leading word, the counted tab
// lists, then blocks that declare their own sizes - and lands on the payload's
// last byte. A payload it consumes exactly is well formed whatever its values
// are, and one it does not is refused whatever they are.
//
// # What the reported framing is, and what it is not
//
// The fields below describe the segmentation the record writes. The head is
// twelve bytes - version, leading word, tab-list count - and the nested
// terminal object starts immediately after the counted tab lists.
//
// The terminal records are read from their own headers: they are the four
// blocks of the metadata object nested inside the message's own last block, so a
// message whose text or table-header strings change the block sizes still
// relocates the later fields.
const (
	// messageHeadBytes covers the version, leading word, and tab-list count
	// written before the counted extension records.
	messageHeadBytes = 12
	// messageExtensionAlignment is the smallest tab list: a selector word and
	// an empty list's count.
	messageExtensionAlignment = 8
	// messageNestedFirstOrdinal is the first block ordinal that object writes,
	// and messageNestedRecords how many it has.
	messageNestedFirstOrdinal = 102
	messageNestedRecords      = 4
)

func decodeMessageContentFraming(raw []byte) (*DecodedMessageContent, error) {
	got := payload.ReadMessageBlob(raw)
	if got.Stopped != "" {
		return nil, fmt.Errorf("MESSAGE.CONTENT stopped at %s", got.Stopped)
	}
	if got.End != len(raw) {
		return nil, fmt.Errorf("MESSAGE.CONTENT read ended at +%d of %d bytes", got.End, len(raw))
	}
	if got.MessageTailOffset < messageHeadBytes || got.MessageTailBytes < 0 {
		return nil, fmt.Errorf("MESSAGE.CONTENT did not expose its post-tab block region")
	}

	records, err := messageTerminalRecords(got.MessageMetadataRecord, got.MessageMetadataRecordOffset)
	if err != nil {
		return nil, err
	}
	return &DecodedMessageContent{
		ExtensionOffset:             messageHeadBytes,
		ExtensionBytes:              int64(got.MessageTailOffset - messageHeadBytes),
		ExtensionAlignment:          messageExtensionAlignment,
		TerminalEnvelopeOffset:      int64(got.MessageTailOffset),
		TerminalEnvelopeBytes:       int64(got.MessageTailBytes),
		TerminalRecords:             records,
		StoredLiveControlProperties: decodedMessageStoredLiveControlProperties(got.MessageStoredLiveControlProperties),
		Accessibility:               decodedAccessibility(got.MessageMetadataRecord),
	}, nil
}

func decodedMessageStoredLiveControlProperties(value *payload.StoredLiveControlProperties) *DecodedMessageStoredLiveControlProperties {
	if value == nil {
		return nil
	}
	return &DecodedMessageStoredLiveControlProperties{
		Version:            int64(value.Version),
		EditablePropertyOI: int64(value.EditablePropertyOI),
	}
}

// messageTerminalRecords converts the metadata reader's bounded block records to
// the public MESSAGE.CONTENT framing model.
//
// Each block is an ordinal and a declared size followed by that many bytes. The
// low-level metadata reader already consumed the fields and landed on its
// terminator; the ordinals must still run consecutively here because that is the
// archive's own block rule and the public framing contract.
func messageTerminalRecords(meta *payload.MetadataRecord, metaOffset int) ([]DecodedMessageContentRecord, error) {
	if meta == nil {
		return nil, nil
	}
	if len(meta.Blocks) != messageNestedRecords {
		return nil, fmt.Errorf("MESSAGE.CONTENT metadata record has %d blocks, want %d", len(meta.Blocks), messageNestedRecords)
	}
	records := make([]DecodedMessageContentRecord, 0, messageNestedRecords)
	for index, block := range meta.Blocks {
		ordinal := block.Marker
		if want := int32(messageNestedFirstOrdinal + index); ordinal != want {
			return nil, fmt.Errorf("MESSAGE.CONTENT terminal record %d is ordinal %d, not %d", index, ordinal, want)
		}
		if block.PayloadBytes < 0 {
			return nil, fmt.Errorf("MESSAGE.CONTENT terminal record %d declares a negative size", index)
		}
		records = append(records, DecodedMessageContentRecord{
			Marker:        int64(ordinal),
			RecordOffset:  int64(metaOffset + block.RecordOffset),
			PayloadOffset: int64(metaOffset + block.PayloadOffset),
			PayloadBytes:  int64(block.PayloadBytes),
		})
	}
	return records, nil
}
