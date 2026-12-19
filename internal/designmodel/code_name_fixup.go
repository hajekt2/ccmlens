package designmodel

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

// CodeNameReference carries one compiled reference: its position and length in
// UTF-16 code units, not bytes, and the resolved object name.
type CodeNameReference struct {
	OI, Offset, Length int64
	Name               string
}

// FixupCodeNames repairs compiled reference names in place. Variable refs keep
// child-array order; function refs sort by position and win ties. Positions
// include CRLF and receive the running replacement delta. Nonpositive positions
// and spans outside the current source are skipped. Missing targets,
// unsupported spellings, surrogate splits and overlapping spans return a
// reason, never partially repaired text.
func FixupCodeNames(source string, variables, functions []CodeNameReference, preserveValue bool) (string, error) {
	if source == "" {
		return "", nil
	}
	functions = append([]CodeNameReference(nil), functions...)
	sort.SliceStable(functions, func(i, j int) bool { return functions[i].Offset < functions[j].Offset })
	refs := make([]CodeNameReference, 0, len(variables)+len(functions))
	for v, f := 0, 0; v < len(variables) || f < len(functions); {
		if v < len(variables) && (f == len(functions) || variables[v].Offset < functions[f].Offset) {
			refs = append(refs, variables[v])
			v++
		} else {
			refs = append(refs, functions[f])
			f++
		}
	}
	units := utf16.Encode([]rune(source))
	var delta int64
	var spans [][2]int64
	for _, ref := range refs {
		if ref.OI <= 0 || ref.Name == "" {
			return "", fmt.Errorf("name fixup: missing target identity %d", ref.OI)
		}
		if ref.Offset <= 0 {
			continue
		}
		position := ref.Offset - 1 + delta
		if position < 0 || position > int64(len(units)) {
			continue
		}
		start := int(position)
		length := ref.Length
		// Both cases compare VALUE before consulting LENGTH. Function type 0 and
		// formula variables enable the preservation rule; this is a read-time rule.
		value := preserveValue && start+5 <= len(units) && strings.EqualFold(string(utf16.Decode(units[start:start+5])), "VALUE")
		if value {
			length = 5
		}
		if length < 0 {
			return "", fmt.Errorf("name fixup: invalid reference span at %d length %d", ref.Offset, length)
		}
		if length > int64(len(units)-start) {
			continue
		}
		if length > 0 {
			span := [2]int64{ref.Offset - 1, ref.Offset - 1 + length}
			at := sort.Search(len(spans), func(i int) bool { return spans[i][0] >= span[0] })
			if at > 0 && spans[at-1][1] > span[0] || at < len(spans) && span[1] > spans[at][0] {
				return "", fmt.Errorf("name fixup: overlapping reference span at %d", ref.Offset)
			}
			spans = append(spans, [2]int64{})
			copy(spans[at+1:], spans[at:])
			spans[at] = span
		}
		stop := start + int(length)
		if splitsCodeSurrogate(units, start) || splitsCodeSurrogate(units, stop) {
			return "", fmt.Errorf("name fixup: reference span splits a UTF-16 surrogate pair at %d", ref.Offset)
		}
		fragment := string(utf16.Decode(units[start:stop]))
		if length > 0 && (!codeReferenceSpelling.MatchString(fragment) || (start > 0 && codeNameUnit(units[start-1]) && codeNameUnit(units[start])) || (!value && stop < len(units) && codeNameUnit(units[stop-1]) && codeNameUnit(units[stop]))) {
			return "", fmt.Errorf("name fixup: stored span is not a complete reference spelling at %d", ref.Offset)
		}
		// Apostrophes are normalized only for a temporary comparison.
		if value || strings.ReplaceAll(fragment, "'", "\"") == ref.Name {
			continue
		}
		name := utf16.Encode([]rune(ref.Name))
		updated := make([]uint16, 0, len(units)-int(length)+len(name))
		updated = append(updated, units[:start]...)
		updated = append(updated, name...)
		units = append(updated, units[stop:]...)
		delta += int64(len(name)) - length
	}
	return string(utf16.Decode(units)), nil
}

var codeReferenceSpelling = regexp.MustCompile(`^(?:[\pL\pN_]+|"[^"\r\n]+"|'[^'\r\n]+')(?:\. ?(?:[\pL\pN_]+|"[^"\r\n]+"|'[^'\r\n]+'))*$`)

func splitsCodeSurrogate(units []uint16, at int) bool {
	return at > 0 && at < len(units) && units[at-1] >= 0xd800 && units[at-1] <= 0xdbff && units[at] >= 0xdc00 && units[at] <= 0xdfff
}
func codeNameUnit(unit uint16) bool {
	return unit == '_' || unicode.IsLetter(rune(unit)) || unicode.IsNumber(rune(unit)) || unit >= 0xd800 && unit <= 0xdfff
}
