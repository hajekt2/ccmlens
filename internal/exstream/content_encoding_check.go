package exstream

import (
	"context"
	"fmt"
	"sort"
)

// Which characters an application uses that its encoding cannot emit.
//
// This is the question the encoding summary only answers by proxy. A summary
// says a code page has no euro sign; it does not say whether anything in the
// design needs one. Answering that needs both halves - the characters the
// design actually uses and the set the encoding can represent - and the second
// half is known only where the mapping table is readable.
//
// The result is bounded by what this package can decode. Text inside a payload
// it could not read is not checked and cannot be, so an empty finding list is
// not a clean bill of health on its own: it means nothing was found in the text
// that was read. The accounting travels with the result for exactly that
// reason, and `checked_coverage` states it as a fraction rather than leaving
// the caller to compute it. A clean UTF-8 result says the target encoding drops
// nothing; it says nothing about characters still sitting in undecoded payloads.
//
// A user encoding may also carry its own mapping rows, which override the base
// encoding's defaults where the base has none. This check measures the base
// encoding only, so a customised encoding is reported as the encoding it is
// built on.

// A ContentEncodingCheckResult is one application's text measured against one
// encoding.
type ContentEncodingCheckResult struct {
	Application ContentObjectLocation `json:"application"`
	Mode        string                `json:"mode"`
	// Encoding is the encoding the text was measured against, including its
	// own coverage summary.
	EncodingOI   int64             `json:"encoding_oi,omitempty"`
	EncodingName string            `json:"encoding_name,omitempty"`
	Encoding     *EncodingCoverage `json:"encoding,omitempty"`
	// Status is `decoded` when the check ran, and `unavailable` when the
	// encoding's repertoire is not known - which is not a failure but does mean
	// there is no finding either way. A converter the format's ICU library
	// supplies is checkable when its name is a standard this CLI can read the
	// repertoire from, and stays `unavailable` when it is not.
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`

	Accounting ContentPayloadAccounting `json:"accounting"`
	// CheckedCoverage is the share of payload rows whose text was decoded and
	// therefore actually checked, as a fraction rounded to three places. A
	// finding list is only as complete as this number.
	CheckedCoverage float64 `json:"checked_coverage"`

	TextItems          int `json:"text_items"`
	CharactersChecked  int `json:"characters_checked"`
	DistinctCharacters int `json:"distinct_characters"`

	// Unmappable are the characters the encoding cannot emit, most frequent
	// first. Each would become the encoding's substitution sequence in
	// production output.
	Unmappable            []UnmappableCharacter `json:"unmappable,omitempty"`
	UnmappableOccurrences int                   `json:"unmappable_occurrences"`
	UnmappableOmitted     int                   `json:"unmappable_omitted,omitempty"`
}

// An UnmappableCharacter is one character the encoding cannot represent, with
// where it was first seen so it can be found and fixed.
type UnmappableCharacter struct {
	CodePoint   string              `json:"code_point"`
	Character   string              `json:"character,omitempty"`
	Occurrences int                 `json:"occurrences"`
	FirstSeen   ContentTextLocation `json:"first_seen"`
}

// unmappableCharacterCap bounds the finding list. A design whose encoding is
// wholly wrong for it produces thousands of distinct characters, and the first
// few dozen say so as clearly as all of them.
const unmappableCharacterCap = 50

// CheckContentEncoding measures one application's decoded text against the
// characters a named user encoding can emit.
func (s Store) CheckContentEncoding(ctx context.Context, application, encoding, mode string) (ContentEncodingCheckResult, error) {
	s = s.WithMode(mode)
	return checkContentEncoding(ctx, storeContentPayloadSource{store: s}, s, NewContentPayloadDecoder(), application, encoding, mode)
}

// encodingResolver is the part of Store this check needs, named so the check
// can be exercised without a database.
type encodingResolver interface {
	ResolveUserEncoding(ctx context.Context, name, mode string) (int64, *resolvedEncoding, error)
}

// ResolveUserEncoding looks a user encoding up by name and reads the base
// encoding behind it.
func (s Store) ResolveUserEncoding(ctx context.Context, name, mode string) (int64, *resolvedEncoding, error) {
	s = s.WithMode(mode)
	row, err := s.selectNamedSupportRow(ctx, "USER_ENCODING", name, mode)
	if err != nil {
		return 0, nil, err
	}
	resolved, err := s.resolveEncoding(ctx, parseInt(row["BASE_ENCODING_OI"]))
	return parseInt(row["OI"]), resolved, err
}

func checkContentEncoding(ctx context.Context, source contentPayloadSource, encodings encodingResolver, decoder ContentPayloadDecoder, application, encoding, mode string) (ContentEncodingCheckResult, error) {
	result := ContentEncodingCheckResult{Mode: mode, EncodingName: encoding}

	// --mode selects the application's state, not the encoding's: a package built
	// from an approved application uses a USER_ENCODING row even when that row is
	// stored as WIP, so an approved-mode lookup would refuse every encoding a
	// package carries.
	encodingOI, resolved, err := encodings.ResolveUserEncoding(ctx, encoding, "latest")
	if err != nil {
		return result, err
	}
	if resolved == nil {
		return result, fmt.Errorf("encoding %q resolves to no base encoding", encoding)
	}
	result.EncodingOI = encodingOI
	result.Encoding = &resolved.Coverage

	scopes, err := source.ContentScopes(ctx, application, mode)
	if err != nil {
		return result, err
	}
	if len(scopes) != 1 {
		return result, fmt.Errorf("application %q resolved to %d content scopes", application, len(scopes))
	}
	result.Application = scopes[0].Application

	if resolved.Repertoire == nil {
		// No measurable repertoire means no check, and saying so is the honest
		// answer. Reporting zero unmappable characters here would read as a pass.
		result.Status = "unavailable"
		result.Reason = resolved.Coverage.Reason
		if result.Reason == "" {
			result.Reason = "the encoding has no mapping table to check against"
		}
		return result, nil
	}
	result.Status = "decoded"

	unmappable := map[rune]*unmappableSighting{}
	distinct := map[rune]bool{}
	accountedRows := map[contentPayloadRowKey]bool{}
	decodedRows := map[contentPayloadRowKey]decodedContentTextRow{}
	err = visitDecodedContentPayloads(ctx, source, scopes[0], decoder, decodedRows, func(row contentPayloadRow, decoded decodedContentTextRow) error {
		key := row.key()
		if !accountedRows[key] {
			addContentAccounting(&result.Accounting, decoded.status)
			accountedRows[key] = true
		}
		for _, fragment := range decoded.fragments {
			result.TextItems++
			for _, r := range fragment.Text {
				result.CharactersChecked++
				distinct[r] = true
				if resolved.Repertoire.canEmit(r) {
					continue
				}
				result.UnmappableOccurrences++
				if entry := unmappable[r]; entry != nil {
					entry.occurrences++
					continue
				}
				unmappable[r] = &unmappableSighting{occurrences: 1, first: row.Location}
			}
		}
		return nil
	}, nil)
	if err != nil {
		return result, err
	}
	result.DistinctCharacters = len(distinct)
	result.CheckedCoverage = checkedCoverage(result.Accounting)

	result.Unmappable, result.UnmappableOmitted = summariseUnmappable(unmappable)
	return result, nil
}

// unmappableSighting is one character's running tally while the scan is in
// progress.
type unmappableSighting struct {
	occurrences int
	first       ContentTextLocation
}

// summariseUnmappable orders the findings and caps them, returning the list and
// how many it left out.
//
// Most frequent first, because the character that appears most often is the one
// to fix. Ties break on the code point so that two runs over the same
// repository produce the same list in the same order - a caller diffing them
// needs that, and map iteration alone would not give it.
func summariseUnmappable(sightings map[rune]*unmappableSighting) ([]UnmappableCharacter, int) {
	found := make([]UnmappableCharacter, 0, len(sightings))
	for r, entry := range sightings {
		found = append(found, UnmappableCharacter{
			CodePoint:   formatCodePoint(r),
			Character:   printableCharacter(r),
			Occurrences: entry.occurrences,
			FirstSeen:   entry.first,
		})
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].Occurrences != found[j].Occurrences {
			return found[i].Occurrences > found[j].Occurrences
		}
		return found[i].CodePoint < found[j].CodePoint
	})
	if len(found) <= unmappableCharacterCap {
		return found, 0
	}
	return found[:unmappableCharacterCap], len(found) - unmappableCharacterCap
}

// printableCharacter renders a character for display, or the empty string for
// one that would corrupt the output it is printed into.
func printableCharacter(r rune) string {
	if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
		return ""
	}
	return string(r)
}

// checkedCoverage is the share of payload rows whose text was decoded.
func checkedCoverage(accounting ContentPayloadAccounting) float64 {
	if accounting.PayloadRows == 0 {
		return 0
	}
	share := float64(accounting.Decoded) / float64(accounting.PayloadRows)
	return float64(int(share*1000+0.5)) / 1000
}
