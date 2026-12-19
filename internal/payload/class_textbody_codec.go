package payload

// readTextRecordBody reads one text body. The two lists that dominate its nodes
// are projected while they are read rather than kept as a tree.
func readTextRecordBody(c *Cursor, context ReadContext) TextRecord {
	lists := textRecordLists{}
	value := decodeCodecContextWithListItemReader(c, &textRecordCodec, textRecordParagraphFormatListFlag, true, nil, "", context, nil, "", lists.read)
	t := projectTextRecord(&value)
	lists.apply(&t)
	if !c.Ok() {
		t.End = 0
		t.Stopped = c.Stop()
	}
	return t
}

// textRecordLists holds the list records a reading decode projects, in stored
// order, so the field tree can leave those items as empty shells.
type textRecordLists struct {
	paragraphFormats []ParagraphFormat
	runs             []TextRun
	slots            []codecReadWord
}

// textRunPlan is the run item's declaration compiled once. A reader decodes one
// run per list item against the same compiled fields.
var textRunPlan = compileCodecReadPlan(textRunFields, false)

func (l *textRecordLists) apply(t *TextRecord) {
	if len(l.paragraphFormats) != 0 {
		t.ParagraphFormats = l.paragraphFormats
	}
	if len(l.runs) != 0 {
		t.Runs = l.runs
	}
}

func (l *textRecordLists) read(in codecListRequest) (codecValue, bool) {
	if in.scope != "" {
		return in.item, false
	}
	switch in.field.name {
	case "ParagraphFormats":
		l.paragraphFormats = append(l.paragraphFormats, l.readParagraphFormat(in))
		return in.item, true
	case "Runs":
		l.runs = append(l.runs, l.readRun(in))
		return in.item, true
	}
	return in.item, false
}

// readParagraphFormat projects one paragraph record as a kept field tree is projected:
// version and end come from the record itself, and no stop category is assigned,
// because attribution is the text body's job.
func (l *textRecordLists) readParagraphFormat(in codecListRequest) ParagraphFormat {
	projection := newParagraphFormatProjection()
	context := in.readContext
	context.ParentVersion = in.version
	value := decodeCodecContext(in.c, &paragraphFormatCodec, in.listFlag, false, projection.observe, "", context)
	projected := projection.value
	projected.Version, projected.End = value.version, value.end
	return projected
}

// readRun reads one run item the way the declaration reads a list item, but into
// the projected record. Bytes is the only nested group, and its children arrive
// in declared order.
func (l *textRecordLists) readRun(in codecListRequest) TextRun {
	var run TextRun
	bytes := 0
	visit := func(scope string, field *codecField, value codecProjectionValue, listItem bool) {
		if listItem {
			return
		}
		if scope == "Bytes" {
			if bytes < len(run.Bytes) {
				run.Bytes[bytes] = byte(value.word)
			}
			bytes++
			return
		}
		if scope != in.scope {
			return
		}
		word := int32(value.word)
		switch field.name {
		case "Start":
			run.Start = word
		case "Word1":
			run.Word1 = word
		case "Word2":
			run.Word2 = uint16(word)
		case "Length":
			run.Length = word
		case "Word3":
			run.Word3 = word
		case "Word4":
			run.Word4 = word
		case "Half1":
			run.Half1 = uint16(word)
		case "Half2":
			run.Half2 = uint16(word)
		case "Word5":
			run.Word5 = word
		case "Flags":
			run.Flags = uint8(word)
		case "Word6":
			run.Word6 = word
		case "Word7":
			run.Word7 = word
		}
	}
	// One slot array serves every run, cleared so no gate can read a word an
	// earlier item stored.
	if len(l.slots) < len(textRunPlan.names) {
		l.slots = make([]codecReadWord, len(textRunPlan.names))
	}
	clear(l.slots)
	x := codecContext{version: in.version, effective: in.effective, listFlag: in.listFlag, width: in.width, readWords: l.slots, readContext: in.readContext}
	decodeCodecFields(in.c, in.obj, in.class, textRunPlan.fields, &x, in.limit, false, false, visit, in.scope, nil)
	return run
}
