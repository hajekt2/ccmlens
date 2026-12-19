package pub

import (
	"encoding/binary"
	"math"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/hajekt2/ccmlens/internal/payload"
)

var marker = []byte{0x57, 0x07, 0xf0, 0x42}

var oleBase = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

func u32(data []byte, offset int) uint32 {
	return binary.LittleEndian.Uint32(data[offset : offset+4])
}

func u16(data []byte, offset int) uint16 {
	return binary.LittleEndian.Uint16(data[offset : offset+2])
}

// decodeWideText decodes a UTF-16LE run. The compiled code blob stores its names
// and text either one or two bytes per character, and nothing in the file says
// which.
func decodeWideText(buf []byte) string {
	var out strings.Builder
	out.Grow(len(buf) / 2)
	for offset := 0; offset+1 < len(buf); offset += 2 {
		value := binary.LittleEndian.Uint16(buf[offset:])
		if utf16.IsSurrogate(rune(value)) {
			if offset+3 < len(buf) {
				next := binary.LittleEndian.Uint16(buf[offset+2:])
				if r := utf16.DecodeRune(rune(value), rune(next)); r != utf8.RuneError {
					out.WriteRune(r)
					offset += 2
					continue
				}
			}
			out.WriteRune(utf8.RuneError)
			continue
		}
		out.WriteRune(rune(value))
	}
	return out.String()
}

func f64(data []byte, offset int) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(data[offset : offset+8]))
}

func visibleTextBytes(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	for _, value := range buf {
		if value < 32 || value == 127 {
			return false
		}
	}
	return true
}

func nameTextBytes(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	for _, value := range buf {
		if value == 0x1f {
			continue
		}
		if value < 32 || value == 127 {
			return false
		}
	}
	return true
}

// decodeText decodes a single-byte run in the Windows ANSI code page. The
// package and the design repository carry the same single-byte strings, so the
// decoder is shared.
func decodeText(buf []byte) string { return payload.DecodeANSI(buf) }

func oleToTime(value float64) time.Time {
	// Times round to the microsecond, as the package report prints them, rather
	// than truncating to the nanosecond.
	days, fraction := math.Modf(value)
	micros := int64(math.Round(fraction * 24 * 60 * 60 * 1_000_000))
	return oleBase.AddDate(0, 0, int(days)).Add(time.Duration(micros) * time.Microsecond)
}

func oleToISO(value float64) string {
	return oleToTime(value).Format("2006-01-02 15:04:05")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func stringPtr(value string) *string    { return &value }
func float64Ptr(value float64) *float64 { return &value }

// copyUint32 copies an optional word rather than sharing the pointer, so a
// public projection never aliases the parsed model it was built from.
func copyUint32(value *uint32) *uint32 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func catalogVersionPtr(value int) *float64 {
	return float64Ptr(float64(value) / 100)
}
