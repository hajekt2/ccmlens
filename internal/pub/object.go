package pub

import (
	"bytes"
	"encoding/binary"
)

// Object records are framed by the archive's container grammar.
//	Object := u32 version
//	          <class plain fields, which may embed nested objects>
//	          Block(base+2) Block(base+3) ... Block(version)
//	          u32 0x42F00757
//
//	Block  := u32 level, u32 byte_length, byte[byte_length]
//
// Three properties make a run walkable without knowing the class:
//
//   - Levels rise by exactly one, with no gaps.
//   - Every block declares its own byte length, so the next header sits exactly
//     where the previous block ends.
//   - `version`, stored as the object's first u32, is the level of the last
//     block, so the run's end is declared rather than inferred.
//
// `base` is a constant of the owning class, and the first block a class stores
// is base+2.

const objectTerminator = 0x42F00757

// blockSpan locates one block's payload by the length the block declares.
type blockSpan struct {
	payload int
	length  int
}

// objectRun is the block run of one serialized object, keyed by block level.
type objectRun struct {
	first  int // offset of the first block header
	end    int // offset just past the object terminator
	blocks map[uint32]blockSpan
}

// readObjectRun walks blocks firstLevel..version starting at offset.
//
// Every header must carry the next level in sequence, every declared length must
// tile onto the following header, and the run must end on the terminator. A run
// therefore either reads exactly or is rejected; nothing is resynchronised.
func readObjectRun(data []byte, offset int, firstLevel, version uint32) (objectRun, bool) {
	if offset < 0 || firstLevel > version {
		return objectRun{}, false
	}
	blocks := make(map[uint32]blockSpan, int(version-firstLevel)+1)
	position := offset
	for level := firstLevel; level <= version; level++ {
		if position+8 > len(data) || u32(data, position) != level {
			return objectRun{}, false
		}
		length := int(u32(data, position+4))
		if length < 0 || position+8+length > len(data) {
			return objectRun{}, false
		}
		blocks[level] = blockSpan{position + 8, length}
		position += 8 + length
	}
	if position+4 > len(data) || u32(data, position) != objectTerminator {
		return objectRun{}, false
	}
	return objectRun{offset, position + 4, blocks}, true
}

// readPartialObjectRun walks blocks firstLevel..lastLevel without requiring the
// object terminator to follow. Some classes interleave plain fields with their later
// blocks, so a contiguous prefix of the run is all that can be walked; the levels and
// declared lengths still have to tile exactly.
func readPartialObjectRun(data []byte, offset int, firstLevel, lastLevel uint32) (objectRun, bool) {
	if offset < 0 || firstLevel > lastLevel {
		return objectRun{}, false
	}
	blocks := make(map[uint32]blockSpan, int(lastLevel-firstLevel)+1)
	position := offset
	for level := firstLevel; level <= lastLevel; level++ {
		if position+8 > len(data) || u32(data, position) != level {
			return objectRun{}, false
		}
		length := int(u32(data, position+4))
		if length < 0 || position+8+length > len(data) {
			return objectRun{}, false
		}
		blocks[level] = blockSpan{position + 8, length}
		position += 8 + length
	}
	return objectRun{offset, position, blocks}, true
}

// findObjectRun returns the first complete run of firstLevel..version whose first
// header starts in [low, high).
//
// The search is bounded and every candidate is confirmed by readObjectRun, so a
// position is accepted because the declared levels, lengths and terminator all
// agree, never because it looks plausible. Payload bytes may extend past high;
// only the header position is bounded.
func findObjectRun(data []byte, low, high int, firstLevel, version uint32) (objectRun, bool) {
	if low < 0 {
		low = 0
	}
	if high > len(data) {
		high = len(data)
	}
	if low >= high {
		return objectRun{}, false
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], firstLevel)
	for at := low; at < high; {
		relative := bytes.Index(data[at:high], header[:])
		if relative < 0 {
			return objectRun{}, false
		}
		at += relative
		if run, ok := readObjectRun(data, at, firstLevel, version); ok {
			return run, true
		}
		at++
	}
	return objectRun{}, false
}

// Every design object opens with the identity record. It declares record type
// 100, writes the literal version 0x68, the type code, the local id, the name, a
// u64 and a u32, then blocks 0x66..0x68. The whole record is therefore
// positional, and the record the derived class writes begins where it ends.
const (
	identityVersion    uint32 = 0x68
	identityFirstBlock uint32 = 0x66
	// identityTrailerSize is the u64 and u32 written between the name and the
	// first block.
	identityTrailerSize = 12
)

// readIdentityRecord walks the identity record a catalog row points at and returns
// the offset just past it, which is where the derived class's record starts.
func readIdentityRecord(data []byte, row catalogRow) (int, bool) {
	base, ok := objectRecordBase(data, row)
	if !ok || u32(data, base) != identityVersion {
		return 0, false
	}
	_, afterName, ok := readEncodedString(data, base+objectHeaderSize)
	if !ok {
		return 0, false
	}
	run, ok := readObjectRun(data, afterName+identityTrailerSize, identityFirstBlock, identityVersion)
	if !ok {
		return 0, false
	}
	return run.end, true
}

// trailingString is a record tail that stores a class's last field outside any
// block: a run of zero-length block headers, one length-prefixed string, and the
// object terminator.
//
// Function and usage-rule records both end this way. The blocks declare length
// 0, so the string is not inside one; it sits between the last block and the
// terminator, and the terminator is read directly after it.
type trailingString struct {
	text     string
	offset   int // where the string's bytes start
	markerAt int // where the zero-length block run starts
	end      int // offset just past the object terminator
}

// readTrailingString reads such a tail at an exact offset, with no search. The
// levels, their declared zero lengths, and the string ending exactly where the
// terminator begins all have to agree.
func readTrailingString(data []byte, at int, levels ...uint32) (trailingString, bool) {
	position := at
	for _, level := range levels {
		if position+8 > len(data) || u32(data, position) != level || u32(data, position+4) != 0 {
			return trailingString{}, false
		}
		position += 8
	}
	start, _, _, spanOK := encodedStringDetails(data, position)
	text, next, ok := readEncodedString(data, position)
	if !spanOK || !ok || next+4 > len(data) || u32(data, next) != objectTerminator {
		return trailingString{}, false
	}
	return trailingString{
		text:     text,
		offset:   start,
		markerAt: at,
		end:      next + 4,
	}, true
}

// findTrailingString locates such a tail whose marker starts in [low, high).
//
// The string must end exactly where the terminator begins. Together with the fixed
// block levels and their declared zero lengths that is a sixteen- or twenty-byte
// pattern plus an exact length agreement, so the position is confirmed rather than
// judged. Callers add the record's own identity as a further cross-check.
func findTrailingString(data []byte, low, high int, levels ...uint32) (trailingString, bool) {
	if low < 0 {
		low = 0
	}
	if high > len(data) {
		high = len(data)
	}
	marker := make([]byte, 0, 8*len(levels))
	for _, level := range levels {
		var header [8]byte
		binary.LittleEndian.PutUint32(header[0:], level)
		marker = append(marker, header[:]...)
	}
	for at := low; at < high; {
		relative := bytes.Index(data[at:high], marker)
		if relative < 0 {
			return trailingString{}, false
		}
		at += relative
		start, _, _, spanOK := encodedStringDetails(data, at+len(marker))
		text, next, ok := readEncodedString(data, at+len(marker))
		if spanOK && ok && next+4 <= len(data) && u32(data, next) == objectTerminator {
			return trailingString{
				text:     text,
				offset:   start,
				markerAt: at,
				end:      next + 4,
			}, true
		}
		at++
	}
	return trailingString{}, false
}

// blockString reads a block whose whole payload is one length-prefixed string,
// returning the text and the offset its bytes start at. The string must end
// exactly where the block does, which is what proves the block was read as its
// class writes it.
func (run objectRun) blockString(data []byte, level uint32) (string, int, bool) {
	span, ok := run.blocks[level]
	if !ok {
		return "", 0, false
	}
	start, _, _, spanOK := encodedStringDetails(data, span.payload)
	text, next, ok := readEncodedString(data, span.payload)
	if !spanOK || !ok || next != span.payload+span.length {
		return "", 0, false
	}
	return text, start, true
}
