package pub

import (
	"encoding/binary"
	"testing"
)

// appendBlock writes one block header and its payload.
func appendBlock(out []byte, level uint32, payload []byte) []byte {
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header[0:], level)
	binary.LittleEndian.PutUint32(header[4:], uint32(len(payload)))
	return append(append(out, header...), payload...)
}

func appendU32(out []byte, value uint32) []byte {
	word := make([]byte, 4)
	binary.LittleEndian.PutUint32(word, value)
	return append(out, word...)
}

// encodedString encodes a byte string with the MFC length prefix the format uses.
func encodedString(text string) []byte {
	if len(text) < 0xFF {
		return append([]byte{byte(len(text))}, text...)
	}
	out := []byte{0xFF, 0, 0}
	binary.LittleEndian.PutUint16(out[1:], uint16(len(text)))
	return append(out, text...)
}

func TestReadObjectRunWalksDeclaredLengths(t *testing.T) {
	data := appendBlock(nil, 0x66, []byte{1, 2, 3, 4})
	data = appendBlock(data, 0x67, nil)
	data = appendBlock(data, 0x68, encodedString("body"))
	data = appendU32(data, objectTerminator)

	run, ok := readObjectRun(data, 0, 0x66, 0x68)
	if !ok {
		t.Fatal("run rejected")
	}
	if run.first != 0 || run.end != len(data) {
		t.Fatalf("run bounds = %d..%d, want 0..%d", run.first, run.end, len(data))
	}
	if span := run.blocks[0x66]; span.payload != 8 || span.length != 4 {
		t.Fatalf("block 0x66 = %#v", span)
	}
	if got, at, ok := run.blockString(data, 0x68); !ok || got != "body" || string(data[at:at+4]) != "body" {
		t.Fatalf("block 0x68 string = %q at %d %v", got, at, ok)
	}
	if _, _, ok := run.blockString(data, 0x67); ok {
		t.Fatal("empty block accepted as a string")
	}
	if _, _, ok := run.blockString(data, 0x99); ok {
		t.Fatal("absent block accepted")
	}
}

func TestReadObjectRunRejectsBrokenFraming(t *testing.T) {
	valid := appendBlock(nil, 0x66, []byte{0, 0, 0, 0})
	valid = appendBlock(valid, 0x67, []byte{0, 0, 0, 0})
	valid = appendU32(valid, objectTerminator)

	tests := []struct {
		name   string
		mutate func([]byte) []byte
		first  uint32
		last   uint32
	}{
		{"level out of sequence", func(d []byte) []byte {
			out := append([]byte(nil), d...)
			binary.LittleEndian.PutUint32(out[12:], 0x69)
			return out
		}, 0x66, 0x67},
		{"declared length past end", func(d []byte) []byte {
			out := append([]byte(nil), d...)
			binary.LittleEndian.PutUint32(out[4:], 1<<20)
			return out
		}, 0x66, 0x67},
		{"missing terminator", func(d []byte) []byte { return d[:len(d)-4] }, 0x66, 0x67},
		{"wrong terminator", func(d []byte) []byte {
			out := append([]byte(nil), d...)
			binary.LittleEndian.PutUint32(out[len(out)-4:], 0xDEADBEEF)
			return out
		}, 0x66, 0x67},
		{"version below the first level", func(d []byte) []byte { return d }, 0x67, 0x66},
		{"version beyond what is stored", func(d []byte) []byte { return d }, 0x66, 0x68},
		{"negative offset", func(d []byte) []byte { return d }, 0x66, 0x67},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			offset := 0
			if test.name == "negative offset" {
				offset = -1
			}
			if _, ok := readObjectRun(test.mutate(valid), offset, test.first, test.last); ok {
				t.Fatal("expected the run to be rejected")
			}
		})
	}
}

func TestFindObjectRunSkipsCoincidentalLevels(t *testing.T) {
	// A plain field that happens to hold the first block level, followed by the
	// real run. The decoy cannot tile onto a terminator, so it is passed over.
	data := appendU32(nil, 0x66)
	data = appendU32(data, 0x11223344)
	real := len(data)
	data = appendBlock(data, 0x66, []byte{9, 9, 9, 9})
	data = appendBlock(data, 0x67, nil)
	data = appendU32(data, objectTerminator)

	run, ok := findObjectRun(data, 0, len(data), 0x66, 0x67)
	if !ok || run.first != real {
		t.Fatalf("run first = %d, want %d (ok=%v)", run.first, real, ok)
	}
	if _, ok := findObjectRun(data, 0, real, 0x66, 0x67); ok {
		t.Fatal("run found although its header is outside the search bound")
	}
	if _, ok := findObjectRun(data, 0, len(data), 0x70, 0x71); ok {
		t.Fatal("run found for a level the data does not contain")
	}
	if _, ok := findObjectRun(data, 10, 5, 0x66, 0x67); ok {
		t.Fatal("empty search window accepted")
	}
}

func TestFindTrailingStringRequiresTheTerminatorToFollow(t *testing.T) {
	// A decoy marker whose string does not end on the terminator, then the real
	// tail. The decoy is passed over because the length does not agree.
	data := appendBlock(nil, 0x6A, nil)
	data = appendBlock(data, 0x6B, nil)
	data = append(data, encodedString("decoy")...)
	data = append(data, 0, 0, 0, 0)
	real := len(data)
	data = appendBlock(data, 0x6A, nil)
	data = appendBlock(data, 0x6B, nil)
	data = append(data, encodedString("body")...)
	data = appendU32(data, objectTerminator)

	tail, ok := findTrailingString(data, 0, len(data), 0x6A, 0x6B)
	if !ok || tail.text != "body" || tail.markerAt != real || tail.end != len(data) {
		t.Fatalf("tail = %#v (ok=%v), want markerAt %d", tail, ok, real)
	}
	if string(data[tail.offset:tail.offset+4]) != "body" {
		t.Fatalf("tail offset %d does not point at the string", tail.offset)
	}
	if _, ok := findTrailingString(data, 0, real, 0x6A, 0x6B); ok {
		t.Fatal("tail found although its marker is outside the search bound")
	}
	if _, ok := findTrailingString(data, 0, len(data), 0x6A); ok {
		t.Fatal("a single-level marker matched a two-level tail")
	}
	if _, ok := findTrailingString(data, len(data), 0, 0x6A, 0x6B); ok {
		t.Fatal("empty search window accepted")
	}
}

func TestFindObjectRunAllowsPayloadPastTheSearchBound(t *testing.T) {
	// Only the header position is bounded: a block's payload may run past `high`,
	// which is what lets a large compiled body be read from a small plain region.
	data := appendBlock(nil, 0x7D, encodedString("a long stored payload"))
	data = appendU32(data, objectTerminator)
	if _, ok := findObjectRun(data, 0, 4, 0x7D, 0x7D); !ok {
		t.Fatal("run rejected because its payload extends past the search bound")
	}
}
