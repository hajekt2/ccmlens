package exstream

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// What an encoding can actually emit.
//
// An output device converts a design's characters into the code points its
// target format understands. When the encoding cannot represent a character it
// emits a substitution sequence instead. Which characters those are is decided
// by a mapping table, and the table is in BASE_ENCODING.ENCODING_SOURCE - a
// proprietary blob with no relational form. Some base encodings carry no table;
// there the stored name is the identity and the repertoire is the one the
// named standard defines.
//
// This is the summary of one encoding's repertoire. It is a summary rather than
// the mappings because the mappings are not useful at that size. What a migration
// needs to know is the shape - how many characters the encoding covers, what it
// does with the ones it does not, and whether the ranges that matter for the
// estate's language are complete.

// An EncodingCoverage summarises one base encoding's repertoire.
type EncodingCoverage struct {
	// Status is `decoded` when the repertoire is known: a mapping table read
	// whole, or a converter with no table whose name is a standard this CLI can
	// read the repertoire from. `unavailable` means the encoding has no table
	// and its name identifies no measurable standard, and `unknown` means a
	// table is present but could not be read.
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`

	EncodingSourceOI  int64  `json:"base_encoding_oi,omitempty"`
	EncodingSource    string `json:"base_encoding,omitempty"`
	ConverterTypeCode string `json:"converter_type_code,omitempty"`
	ConverterType     string `json:"converter_type,omitempty"`
	// EncodingTypeCode is the raw type code from the stored ENCODING_SOURCE
	// record. This reader names no label for it, so the code is retained without
	// borrowing the relational CONVERTER_TYPE label.
	EncodingTypeCode string `json:"encoding_type_code,omitempty"`

	// MappedCharacters is how many code points the table can emit.
	MappedCharacters int `json:"mapped_characters,omitempty"`
	// MinBytes and MaxBytes are derived from the mappings for the coverage
	// summary. The payload reader also exposes the format's serialized values,
	// but this summary retains its established mapping-derived definition.
	MinBytes int `json:"min_bytes_per_character,omitempty"`
	MaxBytes int `json:"max_bytes_per_character,omitempty"`
	// BytesPerCharacter counts the characters at each target width, keyed by
	// the width as a string so the JSON object is stable.
	BytesPerCharacter map[string]int `json:"bytes_per_character,omitempty"`

	// Substitution is what the device emits for a character the encoding
	// cannot represent, as hex, with the printable form beside it when it has
	// one. `3f` is `?` and `1a` is the ASCII substitute control.
	Substitution     string `json:"substitution_bytes,omitempty"`
	SubstitutionText string `json:"substitution_text,omitempty"`

	// Checkpoints are the ranges whose completeness decides whether ordinary
	// text survives the conversion.
	Checkpoints []EncodingCheckpoint `json:"checkpoints,omitempty"`
}

// An EncodingCheckpoint is one range of characters and how much of it the
// encoding covers.
type EncodingCheckpoint struct {
	Name    string `json:"name"`
	First   string `json:"first"`
	Last    string `json:"last"`
	Mapped  int    `json:"mapped"`
	Total   int    `json:"total"`
	Covered bool   `json:"covered"`
	// Missing lists the unmapped code points, capped. A checkpoint that is
	// covered lists none.
	Missing        []string `json:"missing,omitempty"`
	MissingOmitted int      `json:"missing_omitted,omitempty"`
}

// encodingCheckpoints are the ranges worth reporting on every encoding.
//
// They are deliberately few and each earns its place operationally rather than
// by being a tidy Unicode block. ASCII is the baseline every format claims and
// some EBCDIC pages do not actually meet. The Latin-1 letters are the accented
// European set, which is where a page that lacks them loses characters. The
// euro sign is the single character most often missing from a code page old
// enough to predate it, and its absence is invisible until an invoice prints.
var encodingCheckpoints = []struct {
	name        string
	first, last rune
}{
	{"ascii-printable", 0x0020, 0x007E},
	{"latin-1-letters", 0x00C0, 0x00FF},
	{"euro-sign", 0x20AC, 0x20AC},
}

// encodingMissingCap bounds the missing list, which is otherwise the whole
// range for an encoding that covers none of it.
const encodingMissingCap = 16

// converterTypeLabels names BASE_ENCODING.CONVERTER_TYPE.
//
// The names are derived from what the members are: type 1 is every encoding that
// carries a mapping table, type 3 is the ISO-2022, HZ and LMBCS families, which
// are all escape or shift driven, and type 4 is the encoding that stores no
// table. The code is reported
// beside the label, so a type this does not name is still legible.
var converterTypeLabels = map[int64]string{
	1: "mapping-table",
	3: "escape-sequence",
	4: "built-in",
}

// converterTypeBuiltin is the CONVERTER_TYPE of an encoding whose converter the
// format's ICU library supplies, so no mapping table is stored. It is part of
// the identity of such a row: the stored name alone decides nothing, because the
// base encoding list mixes internal, assumed and ICU names.
const converterTypeBuiltin int64 = 4

// summariseEncoding builds the coverage summary from a read mapping table.
func summariseEncoding(source payload.EncodingSource) EncodingCoverage {
	out := EncodingCoverage{
		Status:            "decoded",
		EncodingTypeCode:  formatEnumCode(int64(source.EncodingType)),
		MappedCharacters:  len(source.Mappings),
		BytesPerCharacter: map[string]int{},
	}
	if len(source.Substitute) > 0 {
		out.Substitution = fmt.Sprintf("%x", source.Substitute)
		out.SubstitutionText = printableASCII(source.Substitute)
	}
	mapped := make(map[rune]bool, len(source.Mappings))
	for _, m := range source.Mappings {
		mapped[rune(m.Code)] = true
		width := len(m.Bytes)
		out.BytesPerCharacter[fmt.Sprintf("%d", width)]++
		if out.MinBytes == 0 || width < out.MinBytes {
			out.MinBytes = width
		}
		if width > out.MaxBytes {
			out.MaxBytes = width
		}
	}
	out.Checkpoints = encodingCheckpointsFor(mappedTableRepertoire(mapped))
	return out
}

// A repertoire answers the one question a coverage check asks: can this
// encoding emit one character?
//
// The format has two ways to name a converter, so there are two kinds of
// repertoire and nothing else. A BASE_ENCODING with a stored table carries its
// own mapping list, and that list is its repertoire. A BASE_ENCODING with no
// stored table is a type-4 row whose converter the format's ICU library supplies
// (the Installation, Upgrade and Administration Guide, 2.6.2: the ICU library
// handles code point to Unicode translation for about 250 encodings, and the
// base encoding list mixes internal, assumed and ICU names). Only rows whose
// standard this CLI can read the repertoire from are admitted here; an escape or
// shift driven family depends on the bytes around a character, and a row this
// CLI cannot place stays unknown rather than being guessed.
type repertoire interface {
	canEmit(r rune) bool
}

// mappedTableRepertoire is a stored mapping list, keyed by code point.
//
// The serialized entry carries a 16-bit code point, so a character above the
// basic multilingual plane is outside any stored table by construction rather
// than by this table's contents.
type mappedTableRepertoire map[rune]bool

func (mapped mappedTableRepertoire) canEmit(r rune) bool { return mapped[r] }

// A builtinConverter is a repertoire whose domain and encoded width follow from
// the charset its name denotes, which is what summarising it needs.
type builtinConverter interface {
	repertoire
	// maxCodePoint is the highest code point the converter can represent.
	maxCodePoint() rune
	// width is how many bytes one representable character takes.
	width(r rune) int
}

// utf8Converter is UTF-8: every Unicode character up to U+FFFF, in one to three
// bytes.
//
// The stored character model is 16-bit. Every stored base-encoding table keys
// characters by a u16 code, and a UTF-8 character outside the 16-bit range has
// no stored representation. A character above U+FFFF is therefore reported
// unmappable here, exactly as it is for every table-backed encoding, rather
// than claimed as emitted from the standard's repertoire. A lone surrogate is
// not a character the table carries either.
type utf8Converter struct{}

func (utf8Converter) canEmit(r rune) bool {
	return r >= 0 && r <= 0xFFFF && (r < 0xD800 || r > 0xDFFF)
}

func (utf8Converter) maxCodePoint() rune { return 0xFFFF }

func (utf8Converter) width(r rune) int {
	switch {
	case r < 0x80:
		return 1
	case r < 0x800:
		return 2
	}
	return 3
}

// latin1Converter is ISO-8859-1: the 256 characters whose code point is their
// own encoded byte, which is why it needs no table. The control range and the
// C1 range are in it, and the euro sign is not - that arrived with ISO-8859-15.
type latin1Converter struct{}

func (latin1Converter) canEmit(r rune) bool { return r >= 0 && r <= 0xFF }

func (latin1Converter) maxCodePoint() rune { return 0xFF }

func (latin1Converter) width(rune) int { return 1 }

// builtinConverters are the converter names this CLI can check without a stored
// table, keyed the way ICU matches them: case-insensitively.
//
// Two families are admitted because two are proved. US-ASCII, the other UTF
// forms, SCSU, UTF-7 and the multi-byte tables the format also ships without an
// ENCODING_SOURCE are standard charsets too, so each is a small addition here
// once its repertoire is wanted; they stay unavailable until then rather than
// being reported from a name alone.
var builtinConverters = map[string]builtinConverter{
	"utf-8":      utf8Converter{},
	"iso-8859-1": latin1Converter{},
}

// builtinConverterFor resolves a stored BASE_ENCODING row to the converter this
// CLI can measure.
//
// The row has to be a built-in converter with no stored source and a name this
// CLI has proved; a name on its own proves nothing about how the source stores
// the row. ICU names are case-insensitive and may carry surrounding whitespace,
// so both are tolerated while the name itself is matched whole.
func builtinConverterFor(name string, converterType int64, hasSource bool) (builtinConverter, bool) {
	if hasSource || converterType != converterTypeBuiltin {
		return nil, false
	}
	converter, ok := builtinConverters[strings.ToLower(strings.TrimSpace(name))]
	return converter, ok
}

// summariseBuiltinEncoding builds the coverage summary from a converter whose
// repertoire follows from its name.
func summariseBuiltinEncoding(converter builtinConverter) EncodingCoverage {
	out := EncodingCoverage{Status: "decoded", BytesPerCharacter: map[string]int{}}
	for code := rune(0); code <= converter.maxCodePoint(); code++ {
		if !converter.canEmit(code) {
			continue
		}
		width := converter.width(code)
		out.MappedCharacters++
		out.BytesPerCharacter[fmt.Sprintf("%d", width)]++
		if out.MinBytes == 0 || width < out.MinBytes {
			out.MinBytes = width
		}
		if width > out.MaxBytes {
			out.MaxBytes = width
		}
	}
	out.Checkpoints = encodingCheckpointsFor(converter)
	return out
}

// encodingCheckpointsFor measures every reported range against one repertoire.
func encodingCheckpointsFor(rep repertoire) []EncodingCheckpoint {
	out := make([]EncodingCheckpoint, 0, len(encodingCheckpoints))
	for _, checkpoint := range encodingCheckpoints {
		out = append(out, encodingCheckpointCoverage(checkpoint.name, checkpoint.first, checkpoint.last, rep))
	}
	return out
}

// encodingCheckpointCoverage measures one range against the repertoire.
func encodingCheckpointCoverage(name string, first, last rune, rep repertoire) EncodingCheckpoint {
	out := EncodingCheckpoint{
		Name:  name,
		First: formatCodePoint(first),
		Last:  formatCodePoint(last),
		Total: int(last-first) + 1,
	}
	for r := first; r <= last; r++ {
		if rep.canEmit(r) {
			out.Mapped++
			continue
		}
		if len(out.Missing) < encodingMissingCap {
			out.Missing = append(out.Missing, formatCodePoint(r))
			continue
		}
		out.MissingOmitted++
	}
	out.Covered = out.Mapped == out.Total
	return out
}

// formatCodePoint renders a code point the way Unicode references do, which is
// what a reader comparing this against a character table expects.
func formatCodePoint(r rune) string { return fmt.Sprintf("U+%04X", r) }

// printableASCII renders a substitution sequence as text when every byte is a
// printable ASCII character, and the empty string otherwise. A control byte
// such as the ASCII substitute has no useful text form and the hex beside it
// already carries the value.
func printableASCII(value []byte) string {
	for _, b := range value {
		if b < 0x20 || b > 0x7e {
			return ""
		}
	}
	return string(value)
}
