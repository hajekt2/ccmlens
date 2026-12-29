package pub

import (
	"bytes"
	"strings"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// Catalog type 71: the logical-content record.
//
// A Page or Page Template Contents record usually carries its wording inside
// the graphic wrapper, which is what content.go walks. Some pages instead store
// their composition in one of these records - a catalog row keyed by the page's
// own local id whose payload self-names the owner and carries the composed text
// pieces. The graphic wrapper of such a page reads whole and yields no text box
// at all, so without this record the page reports no wording.
//
// After the name the record writes three scalars, one or two drawing lists, a
// scalar, presence-gated logical-page roots, a final scalar, and the terminator.
// The wording recovery below does not project those drawing lists as boxes.
// Its established header is:
//
//	[u32 0x6f]                 version word, the value the Contents record writes too
//	[u32 0]                    single-sided form; nonzero adds a side
//	[u32 width][u32 height]    page dimensions, zero on non-page owners
//	[u32 0]
//	[String name]              the owner object's name
//	...                        drawing lists and optional logical trees
//
// The name is the attribution gate: it must equal the catalog name of the
// object the row's local id points at, so a record can only ever attach to the
// owner it names. Everything between the name and the trees is skipped; the
// trees are located by their own framing, a supported child-type word followed
// by the logical-object store version's -131 base, and each candidate has to
// walk whole before any of its text is kept.
type logicalContentTexts struct {
	name  string
	texts []string
	// composedPresentation marks wording recovered from the positioned-glyph
	// form, which stores no space characters; the availability declaration
	// names that limit when it is set.
	composedPresentation bool
}

// logicalContentHeaderSize covers the version, second-side flag, dimensions
// and the header scalars before the stored name.
const logicalContentHeaderSize = 20

// logicalTreeVersionBytes is little-endian logical-object store version, the
// second word of every tree start: a candidate is [supported child type][-131].
var logicalTreeVersionBytes = func() []byte {
	version := int32(payload.LogicalObjectStoreVersion)
	return []byte{byte(version), byte(version >> 8), byte(version >> 16), byte(version >> 24)}
}()

// readLogicalContentTexts collects the wording one type-71 record carries.
//
// The walk is bounded by the record span the catalog declares and consumes each
// candidate tree sequentially: a tree that parses whole advances past its end,
// so nested children are read once inside their parent and never re-rooted. A
// candidate that does not parse is stepped over, not reported; the record's own
// framing, not a guess, decides what is text.
func readLogicalContentTexts(data []byte, row catalogRow, bound int, wide bool) (logicalContentTexts, bool) {
	offset := int(row.pointer)
	if !row.hasPointer() || offset < 0 || bound <= offset || bound > len(data) ||
		offset+logicalContentHeaderSize > len(data) {
		return logicalContentTexts{}, false
	}
	if got := u32(data, offset); got != contentsVersion {
		return logicalContentTexts{}, false
	}
	// This reader reads the single-sided header only. A record whose second-side
	// word is nonzero is refused.
	if secondSide := u32(data, offset+4); secondSide != 0 {
		return logicalContentTexts{}, false
	}
	name, nameEnd, ok := readBoundedEncodedString(data, offset+logicalContentHeaderSize, bound)
	if !ok || name == "" {
		return logicalContentTexts{}, false
	}

	width := payload.NarrowChars
	if wide {
		width = payload.WideChars
	}
	var texts []string
	composed := false
	seen := map[string]bool{}
	// The name's own end, not a recomputed one: the string's length prefix and
	// its character width both make offset+header+len(name) too early, and a
	// scan that starts inside the name can match on the name's own bytes.
	position := nameEnd
	for position+8 <= bound {
		relative := bytes.Index(data[position:bound], logicalTreeVersionBytes)
		if relative < 0 {
			break
		}
		start := position + relative - 4
		if start < nameEnd {
			position += relative + 4
			continue
		}
		childType := int32(u32(data, start))
		cursor := payload.NewWithWidth(data[start+4:bound], width)
		tree := payload.ReadPackagedLogicalChild(cursor, childType)
		if cursor.Err() == nil {
			for _, text := range tree.Texts {
				if strings.TrimSpace(text) == "" || seen[text] {
					continue
				}
				seen[text] = true
				texts = append(texts, text)
			}
			position = start + 4 + cursor.At()
			continue
		}
		// Step past the type word and the version word: the failed candidate's
		// own bytes must not become its own next candidate.
		position = start + 8
	}
	// A record whose trees held no text may instead flatten its composition
	// into positioned glyph runs. That scan is only reached when the tree scan
	// established nothing, so a record can never report wording from both forms.
	if len(texts) == 0 {
		texts = readComposedNodeTexts(data, nameEnd, bound)
		composed = len(texts) > 0
	}
	return logicalContentTexts{name: name, texts: texts, composedPresentation: composed}, true
}

// logicalContentWording is the wording one page owner's type-71 records carry,
// in stored order, plus whether any of it came from the positioned-glyph form.
type logicalContentWording struct {
	pieces               []string
	composedPresentation bool
}

// resolveLogicalContentWording reads every type-71 record that names a page in
// this package and resolves its wording per owner. A record attaches only to the
// owner its stored name equals, and one owner may hold several copies of the
// same record: a copy is dropped whole, and the pieces one record stores are
// kept as stored, because a page that draws a heading twice stores it twice.
func resolveLogicalContentWording(objects []PackageObject, data []byte, catalog *packageCatalog) map[ownerKey]logicalContentWording {
	pageNames := make(map[uint32]string, len(objects))
	for index := range objects {
		object := &objects[index]
		if object.TypeCode == nil || *object.TypeCode != pageTypeCode || object.LocalID == nil {
			continue
		}
		if _, exists := pageNames[*object.LocalID]; !exists {
			pageNames[*object.LocalID] = object.Name
		}
	}
	resolved := make(map[ownerKey]logicalContentWording)
	seen := make(map[ownerKey]map[string]bool)
	for _, row := range catalog.rows {
		if row.typeCode != logicalContentTypeCode {
			continue
		}
		key := ownerKey{pageTypeCode, row.localID}
		name, ok := pageNames[row.localID]
		if !ok {
			continue
		}
		record, ok := readLogicalContentTexts(data, row, catalog.recordBounds(row), catalog.wideStrings)
		if !ok || record.name != name {
			continue
		}
		signature := strings.Join(record.texts, "\n\x00\n")
		if seen[key] == nil {
			seen[key] = map[string]bool{}
		}
		if seen[key][signature] {
			continue
		}
		seen[key][signature] = true
		entry := resolved[key]
		entry.pieces = append(entry.pieces, record.texts...)
		if record.composedPresentation {
			entry.composedPresentation = true
		}
		resolved[key] = entry
	}
	return resolved
}

// attachLogicalContentWording attaches the wording type-71 records carry to the
// pages they name.
//
// This is deliberately a fallback for owners whose graphic wrapper yielded no
// projected wording: an owner with wording from its Contents streams keeps that
// wording, an owner whose wrapper crossed a logical-content root stays withheld,
// and an owner another structure stopped short stays declared by that structure.
// For owners that do fire, the wording replaces the wrapper's no-formatted-text
// declaration. It names the wording source and the unmapped formatting; it does
// not claim the composed-form record carries no text-box structure. The
// composed-text answer keeps its separate declaration: wording and composition
// are different facts, and recovering one says nothing about the other.
func attachLogicalContentWording(resolved map[ownerKey]logicalContentWording,
	byOwner map[ownerKey][]string, limitByOwner map[ownerKey]string,
	own *textBoxCollapse[ownerKey]) map[ownerKey]string {
	fired := make(map[ownerKey]string)
	for key, entry := range resolved {
		if len(entry.pieces) == 0 || len(byOwner[key]) > 0 || len(own.runs[key]) > 0 {
			continue
		}
		if limit, limited := limitByOwner[key]; limited &&
			limit != "" && !contentsAllowsLogicalFallback(limit) {
			continue
		}
		byOwner[key] = entry.pieces
		if entry.composedPresentation {
			fired[key] = composedPresentationWordingReason
		} else {
			fired[key] = logicalContentWordingReason
		}
	}
	return fired
}

// attachLogicalComposedWording puts the wording type-71 records carry into the
// composition the page reports, ahead of what the Contents wrapper reached.
//
// A type-71 record carries the page's own drawing, which holds the wording a
// component group draws when the Contents wrapper does not flatten it: a group
// that declares no child edge draws its members from this record, and their
// wording never reaches the wrapper's stream. Reporting the wrapper alone
// therefore publishes a composition that omits wording the page draws.
// A piece is added only when the composition does not already draw that whole
// run, because the wrapper does flatten a group that declares child edges and
// restating that run would draw it twice. A blank piece is kept: the wrapper
// collapses blanks of its own and the record is the only statement of how many
// the page draws. The pieces are literal runs: the record stores characters and
// no formatted text box, which the owner's declaration names.
//
// They sit ahead of the wrapper's runs because the record states no position
// among the wrapper's drawing: the wording is read in stored order and the
// place a recovered piece is drawn relative to the wrapper is not established.
// That placement and their missing font and colour are what the shared diff
// reads as unplaced on a partial composed stream, so a recovered run must stay
// ahead of every formatted one and must never gain a presentation of its own.
func attachLogicalComposedWording(resolved map[ownerKey]logicalContentWording,
	composed *textBoxCollapse[ownerKey], limitByOwner map[ownerKey]string) map[ownerKey]bool {
	carried := make(map[ownerKey]bool)
	for key, entry := range resolved {
		if len(entry.pieces) == 0 {
			continue
		}
		if limit, limited := limitByOwner[key]; limited &&
			limit != "" && !contentsAllowsLogicalFallback(limit) {
			continue
		}
		var added []TextRun
		if entry.composedPresentation {
			// The positioned-glyph form chunks the drawing by position, so its
			// pieces are not runs of the wrapper's drawing and cannot be matched
			// one for one: a piece is added only when the wrapper does not
			// already carry its characters somewhere.
			carriedText := logicalWordingKey(literalText(composed.runs[key]))
			for _, piece := range entry.pieces {
				reduced := logicalWordingKey(piece)
				if reduced == "" || strings.Contains(carriedText, reduced) {
					continue
				}
				carriedText += reduced
				added = append(added, TextRun{Kind: "literal", Text: piece})
			}
		} else {
			// A run is added only for the times the record states it beyond what
			// the composition already draws: the wrapper flattens a group that
			// declares a child edge and the record restates it, while a page that
			// draws a heading or a blank twice stores it twice. The count is per
			// run, not per character, so a piece whose words merely occur inside
			// a longer carried run is still a run of its own.
			carriedRuns := map[string]int{}
			for _, run := range wordingRuns(composed.runs[key]) {
				if run.Kind == "literal" {
					carriedRuns[logicalWordingKey(run.Text)]++
				}
			}
			stated := map[string]int{}
			for _, piece := range entry.pieces {
				stated[logicalWordingKey(piece)]++
			}
			for _, piece := range entry.pieces {
				reduced := logicalWordingKey(piece)
				if carriedRuns[reduced] >= stated[reduced] {
					continue
				}
				carriedRuns[reduced]++
				added = append(added, TextRun{Kind: "literal", Text: piece})
			}
		}
		if len(added) == 0 {
			continue
		}
		if composed.runs == nil {
			composed.runs = map[ownerKey][]TextRun{}
		}
		composed.runs[key] = append(added, composed.runs[key]...)
		carried[key] = true
	}
	return carried
}

// literalText is the characters a composition's literal runs draw, in order. A
// variable reference draws a value the record cannot state.
func literalText(runs []TextRun) string {
	var out strings.Builder
	for _, run := range runs {
		if run.Kind == "literal" {
			out.WriteString(run.Text)
		}
	}
	return out.String()
}

// logicalWordingKey reduces wording to the characters it proves, dropping the
// whitespace: the record stores characters without the word boundaries a
// repository keeps, so the two spellings of one wording must compare as one.
func logicalWordingKey(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// Recognize the older schema-1 reason a stored report may carry. It is
// read-only compatibility metadata, never emitted.
const legacyLogicalContentWordingReason = "this owner's wording is read from the packaged " +
	"logical-content record, which stores the composition's text without text-box " +
	"structure, so the wording is reported while formatted text boxes stay unread"

// logicalContentWordingReason is the declaration an owner carries when its
// wording comes from the logical-content record.
const logicalContentWordingReason = "this owner's wording is read from the packaged " +
	"logical-content record, whose drawing lists and logical trees describe " +
	"composition; this build recovers its characters but has not mapped them to formatted " +
	"text boxes, so the wording is reported while formatting stays unread"
