package pub

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/payload"
)

// Paragraph content lives in a Contents record, which is a catalog object like
// any other: type codes 67, 68 and 183 carry a pointer, and that pointer lands
// directly on the version word the Contents record stores at its start. The
// record has no identity record and the catalog pointer is the record start.
//
//	u32 version = 0x6f
//	u32 owner_type       // 24 Page, 21 Message, 175 Page Template
//	u32 owner_local_id
//	u32 _ x6             // nine u32 advances in all, so 36 bytes
//	owner-specific payload
//	Block(0x6a) len 0, Block(0x6b), Block(0x6c) len 0, Block(0x6d) len 0x10
//	u8 _                 // when version > 0x6e
//	u32 0x42F00757
//
// The record names the object that draws the text, which is what the text is
// attributed to. A Message record's payload begins with the direct text object
// that the shared reader decodes. Page and Page Template records carry a graphic
// wrapper containing later drawing children, including direct text objects and
// current table cell text; it is not itself a direct text object.
//
// The wording scan below remains independent of that class boundary. Within
// each nested text object the two arrays are:
//
//	u32 charCount
//	byte chars[charCount]     // one byte per character unless the archive is DBCS
//	u32 codeCount             // equals charCount
//	u32 codes[codeCount]
//
// The two arrays are parallel. A code at or above 0xfffffe00 is a control value;
// below it the code is an x-position and the character is literal wording.
// 0xfffffe80 opens a variable reference and the code straight after it is the
// variable's local id, which the catalog resolves; 0xffffff91 closes it. The
// characters inside such a segment are the designer's sample value rather than
// the variable's name, so the name is taken from the catalog and the sample
// discarded, which is also what keeps this from widening the contract.
const (
	contentsVersion    uint32 = 0x6F
	contentsFirstBlock uint32 = 0x6A
	// contentsPrefixSize is the version and eight scalars the Contents record
	// stores before the owner-specific payload.
	contentsPrefixSize = 36
	// maxContentsSpan caps how far past a record's start its tail is looked for.
	// Only the header position is bounded.
	maxContentsSpan = 1 << 22
)

// contentsTypeCodes are the catalog types whose rows are Contents records. Each
// always names an owner of one particular type, which readContentsRecord checks.
var contentsTypeCodes = map[uint32]uint32{
	67:  messageTypeCode,
	68:  pageTypeCode,
	183: pageTemplateTypeCode,
}

// contentsStream is one text box's pair of parallel counted arrays.
type contentsStream struct {
	charsAt, codesAt, count int
	wide                    bool
}

// contentsRecord is one Contents object: who owns it, and its character streams.
// A record with no streams is an empty text box or a layout container, which is
// what a record carrying only "Primary Container" is.
type contentsRecord struct {
	ownerType uint32
	ownerID   uint32
	streams   []contentsStream
	// texts are the decoded text objects this record attributes to its own
	// owner, in stored order. A Message record carries exactly one, its direct
	// text payload. A Page or Page Template record carries one per text box its
	// graphic wrapper places, and none at all once the wrapper has crossed a
	// logical-content root, because from that point the record no longer says
	// which of its text belongs to the owner.
	// They are kept rather than projected here because the per-run projection
	// needs the catalog's font and variable names, which this function does not
	// have.
	texts []*payload.TextRecord
	// composed are every text object the record reaches, in stored order,
	// whoever authored them. The design is flattened into this stream, so a
	// page's own wording and the wording of every library component placed on the
	// page arrive here in one sequence with nothing between them.
	composed []*payload.TextRecord
	// ownershipUnresolved is true when the graphic wrapper crossed a logical
	// content root. The package's Contents owner is the enclosing page, but such
	// a wrapper may also carry library-component text. The package has no parent edge for
	// that descendant, so the record cannot say which owner any of its text
	// belongs to and attributes none of it.
	ownershipUnresolved bool
	// graphic records what the bounded wrapper actually reached, before any
	// projection. No projected runs does not imply no drawing children.
	graphic graphicTextEvidence
	// stopped names the structure the owner payload's reader could not cross,
	// and is empty when it was read whole. It is what the design state's
	// per-object declaration reports, so an owner reporting no
	// formatting says why rather than leaving a consumer to guess.
	stopped string
}

// contentsTail reads the block run the Contents record ends with:
//
//	Block(0x6a) length 0, Block(0x6b) length n, Block(0x6c) length 0,
//	Block(0x6d) length 0x10, a byte, then the object terminator.
func contentsTail(data []byte, at int) bool {
	if at+8 > len(data) || u32(data, at) != contentsFirstBlock || u32(data, at+4) != 0 {
		return false
	}
	position := at + 8
	if position+8 > len(data) || u32(data, position) != 0x6B {
		return false
	}
	length := int(u32(data, position+4))
	if length < 0 || position+8+length > len(data) {
		return false
	}
	position += 8 + length
	if position+8 > len(data) || u32(data, position) != 0x6C || u32(data, position+4) != 0 {
		return false
	}
	position += 8
	if position+8 > len(data) || u32(data, position) != 0x6D || u32(data, position+4) != 0x10 {
		return false
	}
	position += 8 + 0x10
	return position+5 <= len(data) && u32(data, position+1) == objectTerminator
}

// findContentsTail returns the offset of the Block(0x6a) header that ends the
// record starting at offset, which is the exact right bound of its character
// data. The search is bounded, and the four block levels, their declared lengths
// and the terminator all have to agree, so a position is accepted because the
// record's own framing says so rather than because it looks right.
func findContentsTail(data []byte, offset, bound int) (int, bool) {
	limit := offset + maxContentsSpan
	if limit > len(data) {
		limit = len(data)
	}
	// The record ends where the next object begins, which the catalog declares.
	if bound > offset && bound < limit {
		limit = bound
	}
	var header [8]byte
	binary.LittleEndian.PutUint32(header[0:], contentsFirstBlock)
	for at := offset + contentsPrefixSize; at < limit; {
		relative := bytes.Index(data[at:limit], header[:])
		if relative < 0 {
			return 0, false
		}
		at += relative
		if contentsTail(data, at) {
			return at, true
		}
		at++
	}
	return 0, false
}

// findTextRecordFirstBlock returns the first bounded 0x56 block candidate, which
// bounds the wording scan. A direct Message payload reaches the block through
// the direct text object. A Page or Page Template reaches later text children
// through the graphic wrapper, so this candidate is not used as a class
// discriminator or child locator.
func findTextRecordFirstBlock(data []byte, low, high int) int {
	for at := low; at+8 <= high; at++ {
		if u32(data, at) != 0x56 {
			continue
		}
		length := int(u32(data, at+4))
		if length >= 0 && at+8+length <= high {
			return at
		}
	}
	return high
}

// characterStreams walks every stream in [low, high).
//
// A Contents record holds one text object per text box, so a page carries many
// streams. Each is found by resuming the scan after the previous stream's code
// array, so this is a forward walk rather than a search of the whole region. A
// stream follows an object terminator and declares its length twice, once for
// the characters and once for the codes, and the two counts have to agree, which
// is what accepts a position.
func characterStreams(data []byte, low, high int, wide bool) []contentsStream {
	var streams []contentsStream
	for at := low; at < high; {
		relative := bytes.Index(data[at:high], marker)
		if relative < 0 {
			break
		}
		at += relative
		count := 0
		if at+8 <= high {
			count = int(u32(data, at+4))
		}
		chars := at + 8
		charBytes := count
		if wide {
			charBytes *= 2
		}
		codes := chars + charBytes
		if count > 0 && codes+4 <= len(data) && int(u32(data, codes)) == count && codes+4+4*count <= len(data) {
			streams = append(streams, contentsStream{chars, codes + 4, count, wide})
			at = codes + 4 + 4*count
			continue
		}
		at++
	}
	return streams
}

// readContentsRecord reads one Contents object from its catalog row. A record
// with no character stream still resolves; it simply carries no wording.
func readContentsRecord(data []byte, row catalogRow, bound int, wide bool) (contentsRecord, bool) {
	offset := int(row.pointer)
	if !row.hasPointer() || offset < 0 || offset+contentsPrefixSize > len(data) {
		return contentsRecord{}, false
	}
	if u32(data, offset) != contentsVersion {
		return contentsRecord{}, false
	}
	record := contentsRecord{ownerType: u32(data, offset+4), ownerID: u32(data, offset+8)}
	if want, ok := contentsTypeCodes[row.typeCode]; !ok || record.ownerType != want {
		return contentsRecord{}, false
	}
	tail, ok := findContentsTail(data, offset, bound)
	if !ok {
		return contentsRecord{}, false
	}
	textEnd := findTextRecordFirstBlock(data, offset+contentsPrefixSize, tail)
	record.streams = characterStreams(data, offset+contentsPrefixSize, textEnd, wide)
	// The owner type selects the payload shape. Only a Message begins with a
	// direct text object; a Page or Page Template carries a graphic wrapper and
	// its text boxes are inside that wrapper's drawing children. Sending the
	// wrapper through ReadTextRecord can make incidental low words look like old
	// class versions, so it is walked as the wrapper it is rather than searched
	// for a plausible child.
	if record.ownerType == messageTypeCode {
		texts, ok := contentsMessageText(data, offset+contentsPrefixSize, tail, wide)
		if !ok {
			record.stopped = "the Message text object did not read whole"
			return record, true
		}
		// A Message is written as one drawing object and composes as itself, so a
		// composed stream for it would be a second copy of its own text. Only the
		// graphic owners below carry one.
		record.texts = texts
		return record, true
	}
	// A Page or Page Template carries the graphic wrapper, and its text boxes
	// are inside the drawing children. The walk reads each child's nested
	// record and fails the whole wrapper closed at the first one it cannot
	// bound, so the text objects reported here are the ones it reached before
	// that - never a partial record and never one recovered by a search.
	//
	// Every child is walked. What separates the two collections below is
	// attribution, not decoding. The children after a logical-content child may
	// carry a library component's wording rather than the page's, and the package
	// holds no edge that tells them apart. The whole stream is therefore published
	// as the composition it is, and the owner's own wording - the question the
	// package cannot answer past that child - is withheld rather than guessed.
	children, stopped := readGraphicWrapper(data[offset+contentsPrefixSize:tail], wide)
	record.stopped = stopped
	record.graphic.children = len(children)
	for _, child := range children {
		record.graphic.textObjects += len(child.Texts)
		if child.LogicalContent {
			record.ownershipUnresolved = true
		}
		record.composed = append(record.composed, child.Texts...)
	}
	if !record.ownershipUnresolved {
		record.texts = record.composed
	}
	return record, true
}

// contentsMessageText reads a Message record's direct text payload through the
// shared packaged text-object reader, bounded by the record tail.
//
// A Message's direct text object carries the same embedded-object wrapper the
// packaged text layout stores on every other packaged path. A text object that
// embeds a table is exactly that case: its one text box embeds a table, and the
// wording - the variable in the first cell and the literal in the second - lives
// in those cells' own text objects. The reader flattens them
// in stored order after the text object itself, which is the same shape the
// graphic-wrapper walk produces for a page child, so both owners project their
// runs through one path. It reports false rather than a partial answer whenever
// the reader stops short, so an unreadable payload leaves the wording, which is
// read independently, untouched.
func contentsMessageText(data []byte, start, tail int, wide bool) ([]*payload.TextRecord, bool) {
	if start >= tail || tail > len(data) {
		return nil, false
	}
	width := payload.NarrowChars
	if wide {
		width = payload.WideChars
	}
	cursor := payload.NewWithWidth(data[start:tail], width)
	object := payload.ReadPackagedTextObject(cursor)
	if object.Stopped != "" || cursor.Err() != nil {
		return nil, false
	}
	return append([]*payload.TextRecord{&object.Text}, object.Embedded...), true
}

// decodeContents turns the parallel arrays into wording and inline variable
// references, in stream order.
func decodeContents(data []byte, stream contentsStream, variables map[uint32]string) []TextSegment {
	var segments []TextSegment
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			segments = append(segments, TextSegment{textSegmentLiteral, literal.String()})
			literal.Reset()
		}
	}
	for index := 0; index < stream.count; index++ {
		code := u32(data, stream.codesAt+4*index)
		if code < payload.TextPositionLimit {
			if stream.wide {
				position := stream.charsAt + 2*index
				if character := u16(data, position); character != 0 {
					literal.WriteString(decodeWideText(data[position : position+2]))
				}
			} else if character := data[stream.charsAt+index]; character != 0 {
				literal.WriteString(decodeText([]byte{character}))
			}
			continue
		}
		if code == payload.TextControlBlock {
			flush()
			if len(segments) > 0 && segments[len(segments)-1].Kind != textSegmentBreak {
				segments = append(segments, TextSegment{textSegmentBreak, ""})
			}
			continue
		}
		if code != payload.TextControlVariable || index+1 >= stream.count {
			continue
		}
		// The code after the marker is the variable's local id. A reference the
		// catalog cannot resolve is skipped rather than reported by its sample
		// text, which is a different value entirely.
		name, known := variables[u32(data, stream.codesAt+4*(index+1))]
		for index < stream.count && u32(data, stream.codesAt+4*index) != payload.TextControlAnchor {
			index++
		}
		if known {
			flush()
			segments = append(segments, TextSegment{textSegmentVariable, name})
		}
	}
	flush()
	return segments
}

// renderSegments folds a decoded stream into the single string the report
// carries: wording as itself, a reference as its name in braces, and a run
// boundary as a line break.
func renderSegments(segments []TextSegment) string {
	var out strings.Builder
	for _, segment := range segments {
		switch segment.Kind {
		case textSegmentVariable:
			out.WriteString("{" + segment.Value + "}")
		case textSegmentBreak:
			out.WriteString("\n")
		default:
			out.WriteString(segment.Value)
		}
	}
	return strings.TrimSpace(out.String())
}

// ownerKey is the identity a Contents record's text attaches to: the owner
// type and local id the record declares. It is file scope because the
// logical-content fallback in logicalcontent.go resolves the same keys.
type ownerKey struct{ typeCode, localID uint32 }

// attachTextContentEach projects each owner's text while the records that name it
// are read, and hands the object to visit as soon as the object carries it.
//
// Packages store one owner's text across several Contents records, and a page's
// wrapper reaches as many text boxes as it places. Keeping every owner's
// projected runs until the whole file had been read is what makes the text of a
// package its largest detail, so the scan is grouped by owner: an owner's
// records are read and projected together, and the projection is released once
// visit has taken what it needs from it. A caller that answers from one object
// at a time - a search reads every field and keeps only the hits - then holds one
// owner's text rather than the package's.
func attachTextContentEach(objects []PackageObject, data []byte, catalog *packageCatalog, visit func(*PackageObject)) {
	variables := map[uint32]string{}
	fonts := map[uint32]string{}
	for index := range objects {
		object := &objects[index]
		if object.TypeCode == nil || object.LocalID == nil {
			continue
		}
		switch *object.TypeCode {
		case variableTypeCode:
			variables[*object.LocalID] = object.Name
		case fontTypeCode:
			fonts[*object.LocalID] = object.Name
		}
	}
	// The named-colour palette is package-level: one record, and every run's
	// selector-50 value is a one-based ordinal into it.
	colors := map[uint32]string{}
	for index := range objects {
		for _, entry := range objects[index].NamedColors {
			colors[uint32(entry.Ordinal)] = entry.Name
		}
	}
	copies := ruleCopies(objects)
	logicalWording := resolveLogicalContentWording(objects, data, catalog)
	rowsByOwner, everyContentsRecordRead := indexContentsRows(data, catalog)
	// A Contents record is a catalog object of its own, so an owner one can name
	// may hold no record at all. That is only provable from a catalog this build
	// read whole: one record it could not walk might name the very owner whose
	// absence would be declared, and a package whose records carry an older
	// version word names all of its owners without any of them reading. So one
	// unread record leaves every owner's absence unproven and nothing is declared.
	recorded := make(map[ownerKey]bool, len(rowsByOwner))
	for index := range objects {
		object := &objects[index]
		if object.TypeCode == nil || object.LocalID == nil {
			visitObject(visit, object)
			continue
		}
		key := ownerKey{*object.TypeCode, *object.LocalID}
		rows := rowsByOwner[key]
		delete(rowsByOwner, key)
		projectOwnerText(object, rows, data, catalog, variables, fonts, colors, copies,
			logicalWording[key], recorded, &everyContentsRecordRead)
		visitObject(visit, object)
	}
	// A record whose owner this catalog does not hold still has to be read. It is
	// the one record an absence declaration cannot rule out, because the owner it
	// names is exactly the one it could declare, so the global proof rests on
	// every Contents record having been walked - not only the ones an object in
	// the inventory claims. Nothing is projected from it, so it costs no memory.
	for _, rows := range rowsByOwner {
		for _, row := range rows {
			if _, ok := readContentsRecord(data, row, catalog.recordBounds(row), catalog.wideStrings); !ok {
				everyContentsRecordRead = false
			}
		}
	}
	declareAbsentText(objects, recorded, everyContentsRecordRead)
}

// declareAbsentText marks every text-bearing owner that no record names, which
// the whole catalog has to prove first: one unread record might name any owner.
func declareAbsentText(objects []PackageObject, recorded map[ownerKey]bool, everyContentsRecordRead bool) {
	if !everyContentsRecordRead {
		return
	}
	for index := range objects {
		object := &objects[index]
		if object.TypeCode == nil || object.LocalID == nil {
			continue
		}
		key := ownerKey{*object.TypeCode, *object.LocalID}
		if !contentsTextOwners[*object.TypeCode] || recorded[key] {
			continue
		}
		// The catalog this build read whole holds this owner and no record names
		// it: not a paragraph with no formatting, because the record holds no
		// text box for it, so the wording and the blocks the design would draw
		// here are not in the package. Absence is declared rather than an empty box
		// reported, because nothing in the container says the object has none.
		object.Availability = append(object.Availability, PackageFieldAvailability{
			Path: designstate.PathText, State: string(designstate.NotStated),
			Reason: contentsAbsentTextReason,
		})
	}
}

// indexContentsRows groups the Contents rows by the owner each names, without
// decoding a record.
//
// Who a record belongs to is the version word and the two identity words after
// it, which readContentsRecord checks first anyway, so the index costs one
// bounds check per row and lets each owner's records be read together. A row
// whose owner cannot be read this way fails the whole-record read as well, so it
// is counted as unread here rather than attributed to an owner it does not name.
func indexContentsRows(data []byte, catalog *packageCatalog) (map[ownerKey][]catalogRow, bool) {
	rows := make(map[ownerKey][]catalogRow, 1024)
	everyRecordRead := true
	for _, row := range catalog.rows {
		want, ok := contentsTypeCodes[row.typeCode]
		if !ok {
			continue
		}
		offset := int(row.pointer)
		if !row.hasPointer() || offset < 0 || offset+contentsPrefixSize > len(data) ||
			u32(data, offset) != contentsVersion || u32(data, offset+4) != want {
			everyRecordRead = false
			continue
		}
		key := ownerKey{want, u32(data, offset+8)}
		rows[key] = append(rows[key], row)
	}
	return rows, everyRecordRead
}

// visitObject hands one object to the caller's visitor and releases the text it
// carries, so the next owner's projection does not find the heap still holding
// this one's.
func visitObject(visit func(*PackageObject), object *PackageObject) {
	if visit == nil {
		return
	}
	visit(object)
	object.TextContent, object.TextBlocks, object.TextRuns = nil, nil, nil
	object.ComposedTextBlocks, object.ComposedTextRuns = nil, nil
}

// projectOwnerText fills one object's wording from the records that name it, and
// declares what those records leave unknown.
func projectOwnerText(object *PackageObject, rows []catalogRow, data []byte, catalog *packageCatalog,
	variables, fonts, colors map[uint32]string, copies map[int64]int64, logical logicalContentWording,
	recorded map[ownerKey]bool, everyContentsRecordRead *bool) {
	key := ownerKey{*object.TypeCode, *object.LocalID}
	byOwner := map[ownerKey][]string{}
	own := textBoxCollapse[ownerKey]{ruleCopies: copies}
	composed := textBoxCollapse[ownerKey]{ruleCopies: copies}
	seen := map[string]bool{}
	limitByOwner := map[ownerKey]string{}
	graphicOwner := false
	unresolved := false
	var evidence graphicTextEvidence
	for _, row := range rows {
		record, ok := readContentsRecord(data, row, catalog.recordBounds(row), catalog.wideStrings)
		if !ok {
			*everyContentsRecordRead = false
			continue
		}
		recorded[key] = true
		if record.ownershipUnresolved {
			unresolved = true
		}
		for _, stream := range record.streams {
			segments := decodeContents(data, stream, variables)
			text := renderSegments(segments)
			if text == "" {
				continue
			}
			if seen[text] {
				continue
			}
			seen[text] = true
			byOwner[key] = append(byOwner[key], text)
		}
		own.add(key, record.texts, fonts, variables, colors)
		composed.add(key, record.composed, fonts, variables, colors)
		// The first structure that turned a walk back is what the owner's
		// availability declaration reports.
		if record.stopped != "" && limitByOwner[key] == "" {
			limitByOwner[key] = contentsTextLimitReason(record.stopped)
		}
		if record.ownerType != messageTypeCode {
			graphicOwner = true
			evidence.children += record.graphic.children
			evidence.textObjects += record.graphic.textObjects
		}
	}
	// A graphic owner with no projected text stays declared unread. Distinguish
	// an empty wrapper from non-text children and from unprojected text objects.
	// None proves the absence of text in another carrier or in the design.
	if graphicOwner && !unresolved && len(composed.runs[key]) == 0 && len(composed.blocks[key]) == 0 &&
		limitByOwner[key] == "" {
		limitByOwner[key] = evidence.unavailableReason()
	}
	resolved := map[ownerKey]logicalContentWording{}
	if len(logical.pieces) > 0 {
		resolved[key] = logical
	}
	fired := attachLogicalContentWording(resolved, byOwner, limitByOwner, &own)
	composedFromLogical := attachLogicalComposedWording(resolved, &composed, limitByOwner)
	object.TextContent = byOwner[key]
	object.TextBlocks = own.blocks[key]
	object.TextRuns = own.runs[key]
	if graphicOwner {
		object.ComposedTextBlocks = composed.blocks[key]
		object.ComposedTextRuns = composed.runs[key]
	}
	if limit := limitByOwner[key]; limit != "" {
		// A wrapper that stopped short bounds both answers, so the limit is
		// declared on each of them rather than on the wording alone. A
		// recovered wording answers only the text path: the composed text is
		// still as unread as the wrapper left it, and dropping its
		// declaration too would report it as genuinely empty.
		if _, ok := fired[key]; !ok {
			object.Availability = append(object.Availability, PackageFieldAvailability{
				Path: "text", State: string(designstate.NotDecoded), Reason: limit,
			})
		}
		if graphicOwner {
			object.Availability = append(object.Availability, PackageFieldAvailability{
				Path: designstate.PathComposedText, State: string(designstate.NotDecoded), Reason: limit,
			})
		}
	}
	if unresolved && limitByOwner[key] == "" {
		object.Availability = append(object.Availability, PackageFieldAvailability{
			Path: "text", State: string(designstate.NotInSource), Reason: contentsUnresolvedTextOwnerReason,
		})
	}
	if reason, ok := fired[key]; ok {
		// The recovered characters are reported, but their formatted-box
		// mapping is unproved. The glyph form also omits space characters.
		// Without this declaration the generic projection would describe the
		// wording as a box that failed to project.
		object.Availability = append(object.Availability, PackageFieldAvailability{
			Path: "text", State: string(designstate.NotDecoded), Reason: reason,
		})
	}
	if composedFromLogical[key] {
		// The composition carries characters the logical-content record stores
		// beside the wrapper's formatted runs. That record keeps no text box for
		// them: no paragraph block, font or colour travels with the characters,
		// so the stream is present at reduced fidelity and the diff meets the
		// other source on the wording.
		if !declaresPath(object.Availability, designstate.PathComposedText) {
			object.Availability = append(object.Availability, PackageFieldAvailability{
				Path: designstate.PathComposedText, State: string(designstate.Partial),
				Reason: logicalComposedWordingReason,
			})
		}
		object.Availability = append(object.Availability,
			PackageFieldAvailability{
				Path: designstate.PathComposedTextBlocks, State: string(designstate.NotDecoded),
				Reason: logicalComposedBlocksReason,
			},
			PackageFieldAvailability{
				Path: designstate.PathComposedRunFont, State: string(designstate.NotDecoded),
				Reason: logicalComposedFontReason,
			},
			PackageFieldAvailability{
				Path: logicalComposedRunColorPath, State: string(designstate.NotDecoded),
				Reason: logicalComposedColorReason,
			},
		)
	}
}

// contentsTextOwners are the owner classes a Contents record can name, taken
// from the same table the reader above uses so that a class the format starts
// naming cannot be forgotten here.
var contentsTextOwners = func() map[uint32]bool {
	owners := make(map[uint32]bool, len(contentsTypeCodes))
	for _, ownerType := range contentsTypeCodes {
		owners[ownerType] = true
	}
	return owners
}()

// contentsAbsentTextReason states what an owner with no Contents record leaves
// unknown, in the container's own terms.
const contentsAbsentTextReason = "the package holds no Contents record naming this owner, so no " +
	"text box is stored for it: its wording and paragraph formatting are neither reported nor " +
	"proven absent"

// logicalComposedRunColorPath is the colour leaf of a composed run. There is no
// contract constant for it because the package is the only source that can
// state a colour without its font, and this declaration names that.
const logicalComposedRunColorPath = "composed_text[].runs[].color"

// The declarations an owner carries when its composition includes characters
// recovered from the type-71 logical-content record. Each names the reduction
// that record imposes, so nothing recovered from it is claimed as formatted.
const (
	logicalComposedWordingReason = "characters the composition draws are read from the packaged " +
		"logical-content record, which stores them without their text box; the " +
		"stream is reported at that fidelity, so its wording compares while its presentation does not"
	logicalComposedBlocksReason = "the characters recovered from the logical-content record carry " +
		"no paragraph block, so the composition's blocks are only those its graphic wrapper reached"
	logicalComposedFontReason = "the characters recovered from the logical-content record carry " +
		"no font, so the composition's runs are a mix of formatted wrapper runs and unformatted recovered ones"
	logicalComposedColorReason = "the characters recovered from the logical-content record carry " +
		"no colour, so the composition's runs are a mix of coloured wrapper runs and uncoloured recovered ones"
)

// textBoxCollapse accumulates one owner's text boxes, collapsing the repeats a
// package stores.
//
// Packages store the same text box more than once, so a box whose paragraph
// formatting or styled runs are byte-for-byte a repeat of one already attached
// to this owner is dropped. A page reaches many text boxes through one record,
// so the collapse runs per box rather than per record, and it runs across
// records because one owner's boxes are stored across several of them.
//
// There is one of these per question rather than one shared: an owner's own
// wording and the stream composed for it are different sequences and each has to
// collapse against itself. Sharing the seen sets would let a box that appeared
// in the composition suppress the same box in the owner's own text.
type textBoxCollapse[K comparable] struct {
	blocks     map[K][]ParagraphBlock
	runs       map[K][]TextRun
	seenBlocks map[K]map[string]bool
	seenRuns   map[K]map[string]bool
	// seenRenderings holds the same runs together with their details.
	seenRenderings map[K]map[string]bool
	// ruleCopies names the rules that count as one, see the function ruleCopies.
	ruleCopies map[int64]int64
}

func (c *textBoxCollapse[K]) add(key K, texts []*payload.TextRecord, fonts, variables, colors map[uint32]string) {
	for _, text := range texts {
		blocks, blocksOK := paragraphBlocks(*text)
		runs, runsOK := textRuns(*text, fonts, variables, colors)
		c.addProjected(key, blocks, blocksOK, runs, runsOK)
	}
}

func (c *textBoxCollapse[K]) addProjected(key K, blocks []ParagraphBlock, blocksOK bool,
	runs []TextRun, runsOK bool) {
	if runsOK {
		// Packages repeat a Message owner once per placement. The authored runs are
		// identical, but placement-specific serialization can add a second block
		// layout. Keep the first complete rendering of repeated runs rather than
		// combining blocks from two placements into one invented text box.
		//
		// Two boxes can also hold the same wording with another format, link or
		// rule. The second is reported as well, marked as a repeat of the wording.
		wording := textRunsSignature(runs)
		rendering := wording + "|" + runDetailsSignature(runs, c.ruleCopies)
		repeats := !c.take(&c.seenRuns, key, wording)
		if !c.take(&c.seenRenderings, key, rendering) {
			return
		}
		if repeats {
			runs = slices.Clone(runs)
			for index := range runs {
				runs[index].RepeatsWording = true
			}
			put(&c.runs, key, runs)
			return
		}
		put(&c.runs, key, runs)
		if blocksOK && len(blocks) > 0 && c.take(&c.seenBlocks, key, paragraphBlocksSignature(blocks)) {
			put(&c.blocks, key, blocks)
		}
		return
	}
	if blocksOK && len(blocks) > 0 && c.take(&c.seenBlocks, key, paragraphBlocksSignature(blocks)) {
		put(&c.blocks, key, blocks)
	}
}

// take reports whether this signature is new for the owner, recording it.
func (c *textBoxCollapse[K]) take(seen *map[K]map[string]bool, key K, signature string) bool {
	if *seen == nil {
		*seen = map[K]map[string]bool{}
	}
	if (*seen)[key] == nil {
		(*seen)[key] = map[string]bool{}
	}
	if (*seen)[key][signature] {
		return false
	}
	(*seen)[key][signature] = true
	return true
}

func put[K comparable, V any](target *map[K][]V, key K, values []V) {
	if *target == nil {
		*target = map[K][]V{}
	}
	(*target)[key] = append((*target)[key], values...)
}

// graphicTextEvidence is a typed read-only observation of the wrapper, not an
// authored-owner edge and not a claim about other catalog records.
type graphicTextEvidence struct {
	children, textObjects int
}

func (e graphicTextEvidence) unavailableReason() string {
	switch {
	case e.children == 0:
		return contentsEmptyWrapperReason
	case e.textObjects == 0:
		return contentsNoTextChildReason
	default:
		return contentsUnprojectedTextReason
	}
}

// These three diagnoses preserve the same refusal: no complete formatted text
// projected. Only the first proves an empty drawing-child list in this carrier.
const (
	contentsEmptyWrapperReason    = "the packaged graphic wrapper of this owner's Contents record read whole and declares no drawing child; this proves absence only in that wrapper, not in an alternate composition carrier or the authored design, so formatted text stays unread rather than being reported as empty"
	contentsNoTextChildReason     = "the packaged graphic wrapper of this owner's Contents record read whole and carries drawing children, but none reaches a text object; this does not prove absence in an alternate composition carrier or the authored design, so formatted text stays unread rather than being reported as empty"
	contentsUnprojectedTextReason = "the packaged graphic wrapper of this owner's Contents record read whole and reaches text objects, but none projects complete runs or paragraph blocks, so formatted text stays unread rather than being reported as empty"
)

// contentsAllowsLogicalFallback recognizes the no-projection cases, never a
// stopped wrapper. Splitting their diagnostics must not change fallback scope.
func contentsAllowsLogicalFallback(reason string) bool {
	return reason == contentsEmptyWrapperReason || reason == contentsNoTextChildReason ||
		reason == contentsUnprojectedTextReason
}

// contentsUnresolvedTextOwnerReason says why a graphic owner that reaches text
// still reports none of its own.
//
// This is not-in-source rather than not-decoded, and the difference is the whole
// point of the two states. Not-decoded would say the package carries this
// owner's own wording and this build does not read it. It does not carry it:
// the design is flattened into the composed stream, so a library component has
// no class in the container at all and its wording arrives inside the placing
// page's drawing tree with no edge naming the component. One stream can mix wording the page authored with wording a
// library component authored, and nothing in the container separates them. What
// the package can state is the composition, and composed_text states it.
const contentsUnresolvedTextOwnerReason = "the packaged graphic wrapper crosses a logical-content root, past which the record mixes this owner's own wording with the wording of the library components placed on it and carries no edge naming either author; a package holds the flattened composition rather than the authored design, so this owner's own text is not a fact the container carries and composed_text reports the stream instead"

// contentsTextLimitReason names the structure that stopped a wrapper. Children
// are sequential, so an unbounded child also makes later children unreadable.
func contentsTextLimitReason(stopped string) string {
	return "a Contents record of this owner did not read whole, so the text boxes after the " +
		"structure that stopped it are not addressable and no formatting is reported for them: " +
		stopped
}
