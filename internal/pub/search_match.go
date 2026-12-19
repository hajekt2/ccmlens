package pub

import (
	"strings"
	"unicode"
)

// foldRunes lowercases a string one rune at a time.
//
// Folding rune-by-rune rather than with strings.ToLower is what lets a match
// position be read back against the original text: a per-rune fold never
// changes the rune count, while a byte-level lower can (an uppercase dotted I
// becomes two runes), and a snippet cut at a byte index from the folded string
// would then start in the wrong place.
func foldRunes(value string) []rune {
	runes := []rune(value)
	for index, r := range runes {
		runes[index] = unicode.ToLower(r)
	}
	return runes
}

// matchFolded reports where the folded needle occurs in this searchable value,
// and which of its strings the snippet should be cut from.
//
// The value's own text is tried first. A variable setting also carries its name
// as a label, so asking which variables hold a setting finds them even when the
// answer is in the setting's name rather than its value; a setting whose name
// and value both match still yields one hit.
func matchFolded(value searchableValue, needle []rune) (int, string) {
	if len(needle) == 0 {
		return -1, ""
	}
	if index := findFolded(foldRunes(value.text), needle); index >= 0 {
		return index, value.text
	}
	if value.label != "" && value.label != value.text {
		if index := findFolded(foldRunes(value.label), needle); index >= 0 {
			return index, value.label
		}
	}
	return -1, ""
}

// findFolded returns the rune index of the first occurrence of needle in the
// already-folded haystack, or -1.
//
// The term is literal: every character of it has to appear, in order, so a
// caller cannot write a pattern by accident and read an empty result as an
// absent value.
func findFolded(haystack, needle []rune) int {
	if len(needle) > len(haystack) {
		return -1
	}
	for start := 0; start+len(needle) <= len(haystack); start++ {
		matched := true
		for offset, r := range needle {
			if haystack[start+offset] != r {
				matched = false
				break
			}
		}
		if matched {
			return start
		}
	}
	return -1
}

// snippet cuts a display fragment of at most SearchSnippetLimit characters that
// contains the match, marking each cut side with an ellipsis.
//
// A snippet is a display fragment, not a quote of the stored bytes: a line
// break inside it is shown as a space, because the text form renders one hit
// per line and a stored wording can hold a break. The match position comes from
// the unfolded text, so the fragment is the wording around the match.
func snippet(text string, matchIndex, matchLen int) string {
	runes := []rune(collapseLineBreaks(text))
	if len(runes) <= SearchSnippetLimit {
		return string(runes)
	}
	budget := SearchSnippetLimit - 2
	if matchLen > budget {
		matchLen = budget
	}
	start := matchIndex - (budget-matchLen)/2
	if start < 0 {
		start = 0
	}
	end := start + budget
	if end > len(runes) {
		end = len(runes)
		start = end - budget
	}
	prefix, suffix := "…", "…"
	if start == 0 {
		prefix = ""
	}
	if end == len(runes) {
		suffix = ""
	}
	return prefix + string(runes[start:end]) + suffix
}

// collapseLineBreaks renders the line breaks of a stored wording as one space
// each. The two-step order keeps the rune count stable, so a match index found
// in the original text still points at the same place in the fragment.
func collapseLineBreaks(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", " ")
}
