package pub

import (
	"bytes"
	"encoding/binary"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// The compiled code blob is the self-describing container a formula, function or
// rule record carries in its plain field region. It holds the compiled body's
// constant pool and, as its second-to-last field, the Exstream Design source the
// author typed.
//
// The layout below is the stored form.
//
//	u32 magic = 0x03669F21
//	u32 version
//	u32 _, _
//	u32 symbolCount                   // named list 1
//	u32 aliasCount                    // named list 2
//	u32 pairCount                     // 2 * pairCount records follow
//	u32 _, _
//	u32 stepCount                     // the trailing step table
//	u16 _ x4
//	i16 numberCount, dateCount, longCount, literalCount
//	if version >= 0x160 {
//	    u32 localCount                // named list 3
//	    u32 quadCount                 // 4 * quadCount records follow
//	    u16 _
//	    u8  _
//	}
//	symbolCount x named(extra: version > 0x15e)
//	aliasCount  x named(extra: false)
//	if version >= 0x160 { localCount x named(extra: false) }
//	2 * pairCount x 12 bytes
//	if version >= 0x160 { 4 * quadCount x 8 bytes }
//	numberCount  x String
//	dateCount    x 12 bytes
//	longCount    x 8 bytes
//	literalCount x literal
//	u32 sourceLength; byte source[sourceLength]
//	stepCount x step
//
//	named   := u32 _, _, _, _; u32 nameLength; byte name[nameLength]; u32 id
//	           [ u32 _ ]
//	literal := u32 kind; u32 length
//	           if kind != 0 {
//	               u32 inline
//	               if inline == 0 { byte text[length] }
//	               else { u32 a; u32 b; a x u32; b x (12 when version >= 0x163 else 8) }
//	           }
//	step    := u32 _, _, _, _; u32 _; u16 ordinal; u16 _; u8 _[7]
//	           [ u8 _ when version > 0x160 ]
//
// The step table is what bounds the source: its element count is declared in the
// header and its ordinals run 0..count-1, so the source's bytes have to end
// exactly where it begins.
const codeBlobMagic = 0x03669F21

// codeBlob is one walked compiled code blob.
type codeBlob struct {
	start int // offset of the magic
	end   int // offset just past the last step record
	// source is the stored Design source, the field immediately before the step
	// table.
	source string
	// symbols are the names the three named lists carry, each with the word that
	// follows it. A record's own name and local id appear here, which is what
	// confirms a blob was walked for the object it belongs to.
	symbols []codeBlobSymbol
}

type codeBlobSymbol struct {
	name string
	id   uint32
}

// walkCodeBlob walks one blob starting at the magic at offset, bounded by limit.
//
// The blob's layout is not decoded here. It is the same structure the design
// repository's payloads carry, so it is read by internal/payload and this
// function supplies only what is specific to finding one in a package: the
// character width to read it at, the bound it may not cross, and the checks that
// say the walk landed on a real blob rather than on four bytes that happened to
// match the magic.
//
// Nothing here is chosen because it looks right: every list length is declared in
// the header, every string carries its own length, and the walk either consumes
// its fields exactly or fails. Callers confirm the result against a boundary the
// record already knows.
func walkCodeBlob(data []byte, offset, limit int, wide bool) (codeBlob, bool) {
	if offset < 0 || limit > len(data) || offset >= limit {
		return codeBlob{}, false
	}
	width := payload.NarrowChars
	if wide {
		width = payload.WideChars
	}
	// Bounding the cursor's data at limit is what keeps a walk from running past
	// the region the record owns; the cursor cannot read what it cannot see.
	cursor := payload.NewWithWidth(data[:limit], width)
	cursor.Seek(offset)
	blob := payload.ReadCodeBlob(cursor)
	if cursor.Err() != nil {
		return codeBlob{}, false
	}

	// The trace table is a counted list of fixed-width records whose ordinals run
	// 0..count-1. Checking them is what makes the source's right bound a read
	// rather than an inference, and it is the check that rejects a false magic
	// whose header happens to walk.
	for i, trace := range blob.Traces {
		if int(trace.Halves[0]) != i {
			return codeBlob{}, false
		}
	}

	symbols := make([]codeBlobSymbol, 0, len(blob.Variables)+len(blob.Functions)+len(blob.Labels))
	for _, list := range [...][]payload.CodeBlobRef{blob.Variables, blob.Functions, blob.Labels} {
		for _, ref := range list {
			symbols = append(symbols, codeBlobSymbol{ref.Name, uint32(ref.Word)})
		}
	}
	return codeBlob{start: offset, end: cursor.At(), source: blob.Source, symbols: symbols}, true
}

// findCodeBlob returns the one blob in [low, high) that walks.
//
// The magic is a four-byte signature, so it is searched for; what makes the
// result deterministic is that every candidate is walked in full and the walk has
// to be unique. Two candidates, or none, report nothing rather than a preference.
// Both character widths are tried because nothing in the file states which one
// the blob uses.
func findCodeBlob(data []byte, low, high int) (codeBlob, bool) {
	if low < 0 {
		low = 0
	}
	if high > len(data) {
		high = len(data)
	}
	if low >= high {
		return codeBlob{}, false
	}
	var signature [4]byte
	binary.LittleEndian.PutUint32(signature[:], codeBlobMagic)

	var found codeBlob
	matches := 0
	for at := low; at < high; {
		relative := bytes.Index(data[at:high], signature[:])
		if relative < 0 {
			break
		}
		at += relative
		for _, wide := range [...]bool{false, true} {
			if blob, ok := walkCodeBlob(data, at, high, wide); ok {
				matches++
				if matches > 1 {
					return codeBlob{}, false
				}
				found = blob
			}
		}
		at++
	}
	return found, matches == 1
}
