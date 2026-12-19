package payload

import (
	"math"
	"unicode/utf16"
)

// find locates a projected member through inline groups and blocks only. A
// child or list starts a different member namespace and is never searched.
func (v *codecValue) find(name string) *codecValue {
	if f := v.field(name); f != nil {
		return f
	}
	for i := range v.children {
		f := &v.children[i]
		if f.kind == codecGroup || f.kind == codecBlock {
			if found := f.find(name); found != nil {
				return found
			}
		}
	}
	return nil
}
func (v *codecValue) wordAt(name string) int32 {
	if f := v.find(name); f != nil {
		return int32(f.word)
	}
	return 0
}
func (v *codecValue) offset(name string) int {
	if f := v.find(name); f != nil {
		return f.start
	}
	return 0
}
func (v *codecValue) textAt(name string) string {
	if f := v.find(name); f != nil {
		return f.text.string()
	}
	return ""
}
func (v *codecValue) bitsAt(name string) float64 {
	if f := v.find(name); f != nil {
		return math.Float64frombits(f.word)
	}
	return 0
}
func projectList[T any](v *codecValue, name string, project func(*codecValue) T) []T {
	f := v.find(name)
	if f == nil || len(f.children) == 0 {
		return nil
	}
	out := make([]T, len(f.children))
	for i := range f.children {
		out[i] = project(&f.children[i])
	}
	return out
}
func projectWordList(v *codecValue, name string) []int32 {
	f := v.find(name)
	if f == nil || len(f.words) == 0 && len(f.children) == 0 {
		return nil
	}
	if f.words == nil {
		return projectList(v, name, projectWord)
	}
	out := make([]int32, len(f.words))
	for i, word := range f.words {
		out[i] = int32(word)
	}
	return out
}
func projectByteList(v *codecValue, name string) []byte {
	f := v.find(name)
	if f == nil || len(f.words) == 0 && len(f.children) == 0 {
		return nil
	}
	if f.words == nil {
		return projectList(v, name, projectByte)
	}
	out := make([]byte, len(f.words))
	for i, word := range f.words {
		out[i] = byte(word)
	}
	return out
}
func projectWord(v *codecValue) int32  { return v.wordAt("value") }
func projectByte(v *codecValue) byte   { return byte(v.wordAt("value")) }
func projectText(v *codecValue) string { return v.textAt("value") }
func projectColor(v *codecValue) Color {
	if v.kind == codecU32 {
		return Color{Value: uint32(v.word)}
	}
	return Color{Selector: uint32(v.u32("selector")), Value: uint32(v.u32("value"))}
}
func colorMember(v *codecValue, name string) Color {
	if f := v.find(name); f != nil {
		return projectColor(f)
	}
	return Color{}
}
func projectArray(v *codecValue, name string, out []int32) {
	f := v.find(name)
	if f == nil {
		return
	}
	for i := range f.children {
		if i < len(out) {
			out[i] = int32(f.children[i].word)
		}
	}
}

// observeStoredValues feeds the established ParagraphFormat semantic projection from
// already decoded values. It does not read or reconstruct an archive.
func observeStoredValues(v codecValue, fields []codecField, scope string, visit codecVisitor) {
	for _, child := range v.children {
		var field *codecField
		for i := range fields {
			candidate := &fields[i]
			if candidate.name == child.name && candidate.kind == child.kind {
				field = candidate
				break
			}
		}
		if field == nil {
			field = &codecField{}
		}
		switch child.kind {
		case codecList, codecSequence:
			for _, item := range child.children {
				visit(scope, field, projectionValue(item), true)
				observeStoredValues(item, field.fields, field.name, visit)
			}
		case codecGroup, codecBlock:
			observeStoredValues(child, field.fields, field.name, visit)
		case codecChild:
			observeStoredValues(child, field.class.fields, field.name, visit)
		}
		visit(scope, field, projectionValue(child), false)
	}
}
func projectParagraphFormat(v *codecValue) ParagraphFormat {
	if v == nil {
		return ParagraphFormat{}
	}
	p := newParagraphFormatProjection()
	observeStoredValues(*v, paragraphFormatCodec.fields, "", p.observe)
	p.value.Version, p.value.End = v.version, v.end
	return p.value
}
func projectWords(v *codecValue, fields []codecField) []int32 {
	var out []int32
	for _, child := range v.children {
		for _, field := range fields {
			if child.name != field.name || child.kind != field.kind {
				continue
			}
			if field.inWords {
				out = append(out, int32(child.word))
			}
			if field.kind == codecGroup {
				out = append(out, projectWords(&child, field.fields)...)
			}
			break
		}
	}
	return out
}
func projectTextRecord(v *codecValue) TextRecord {
	t := TextRecord{Version: v.version, Words: projectWords(v, textRecordCodec.fields), End: v.end}
	t.FillColor, t.LineColor = colorMember(v, "FillColor"), colorMember(v, "LineColor")
	t.BlockCount, t.Columns = v.wordAt("BlockCount"), v.wordAt("Columns")
	t.ColumnWidth, t.ColumnPenWidth, t.ColumnPenStyle = v.wordAt("ColumnWidth"), v.wordAt("ColumnPenWidth"), v.wordAt("ColumnPenStyle")
	t.GutterSize, t.BalanceColumns, t.WidowOrphan = v.wordAt("GutterSize"), v.wordAt("BalanceColumns"), v.wordAt("WidowOrphan")
	t.HideEmpty, t.LayoutScale, t.DesignResolution, t.DeviceResolution = v.wordAt("HideEmpty"), v.wordAt("LayoutScale"), v.wordAt("DesignResolution"), v.wordAt("DeviceResolution")
	t.Width, t.Height = v.wordAt("Width"), v.wordAt("Height")
	t.OverrideMargins, t.XYFontScaling, t.FixedHeight = v.wordAt("OverrideMargins"), v.wordAt("XYFontScaling"), v.wordAt("FixedHeight")
	t.MarginTop, t.MarginRight, t.MarginBottom, t.MarginLeft = v.wordAt("MarginTop"), v.wordAt("MarginRight"), v.wordAt("MarginBottom"), v.wordAt("MarginLeft")
	t.Kerning, t.KerningPointWord = v.wordAt("Kerning"), v.wordAt("KerningPointWord")
	t.UnicodeScript, t.UnicodeDigits = v.wordAt("UnicodeScript"), v.wordAt("UnicodeDigits")
	t.CPIEnabledRaw, t.CharacterSpacing = v.wordAt("CPIEnabledRaw"), v.wordAt("CharacterSpacing")
	t.WidthOffset, t.KernPointOffset = v.offset("Width"), v.offset("KerningPointWord")
	t.RotationSin, t.RotationCos = v.bitsAt("RotationSin"), v.bitsAt("RotationCos")
	t.ParagraphFormats = projectList(v, "ParagraphFormats", func(item *codecValue) ParagraphFormat { return projectParagraphFormat(item.field("value")) })
	t.Colors = projectList(v, "Colors", func(item *codecValue) Color { return colorMember(item, "value") })
	t.Body = v.textAt("Body")
	t.BodyChars = v.wordAt("bodyCharCountRaw")
	if body := v.field("Body"); body != nil {
		t.BodyStreamChars = int32(len(body.text.units))
		if body.text.wide {
			t.bodyUnits = body.text.units
		} else {
			t.bodyUnits = utf16.Encode([]rune(t.Body))
		}
	}
	t.Index = projectWordList(v, "Index")
	if len(t.Index) != 0 {
		t.IndexStart = v.offset("Index")
	}
	t.Runs = projectList(v, "Runs", projectTextRun)
	t.Positions = projectList(v, "Positions", projectTextPosition)
	t.Styles = projectList(v, "Styles", projectTextStyle)
	if a := v.field("Accessibility"); a != nil {
		t.Accessibility = projectTextAccessibility(a)
	}
	t.Rules = projectList(v, "Rules", func(item *codecValue) ComponentRule { return projectTextRule(item.field("value")) })
	t.VariableDataIndices = projectWordList(v, "VariableDataIndices")
	// These two block vectors deliberately retain empty non-nil slices.
	if t.VariableDataIndices == nil && v.field("variables") != nil {
		t.VariableDataIndices = []int32{}
	}
	t.RuleIncludes = projectWordList(v, "RuleIncludes")
	if t.RuleIncludes == nil && v.field("includes") != nil {
		t.RuleIncludes = []int32{}
	}
	// The reader reports the position of an attempted block even when the
	// stored version omits it. Keep those offsets without inventing values.
	position := 0
	if accessibility := v.field("Accessibility"); accessibility != nil {
		position = accessibility.end
	}
	for _, field := range textRecordCodec.fields {
		if field.kind != codecBlock {
			continue
		}
		switch field.name {
		case "unicode":
			t.UnicodeBlockOffset = position
		case "rules":
			t.RulesOffset = position
		case "cpi":
			t.Block92WordsOffset = position
		case "includes":
			t.RuleIncludesOffset = position
		case "revision":
			t.RevisionBlockOffset = position
		}
		if block := v.field(field.name); block != nil && block.end >= block.start {
			position = block.end
		}
	}
	t.VariableDataIndicesOffset = v.offset("VariableDataIndices")
	t.CPIEnabledOffset, t.CharacterSpacingOffset = v.offset("CPIEnabledRaw"), v.offset("CharacterSpacing")
	if cpi := v.field("cpi"); cpi != nil {
		t.HasCPI = cpi.end >= cpi.start
	}
	t.Block92Words = [2]int32{t.CPIEnabledRaw, t.CharacterSpacing}
	if revision := v.field("revision"); revision != nil && revision.end >= revision.start && len(revision.children) != 0 {
		projectTextRevision(revision, &t)
	}
	t.RevisionMarks = projectList(v, "RevisionMarks", projectRevisionMark)
	t.Flows = projectList(v, "Flows", projectTextFlow)
	if offsets := v.find("markOffsets"); offsets != nil {
		for i := range offsets.children {
			o := &offsets.children[i]
			m := &t.RevisionMarks[i]
			m.Left -= o.u32("left")
			m.Down += o.u32("down")
			m.Top += o.u32("top")
			m.Right -= o.u32("right")
		}
	}
	return t
}
func projectTextRun(v *codecValue) TextRun {
	var r TextRun
	r.Start, r.Length, r.Word1 = v.wordAt("Start"), v.wordAt("Length"), v.wordAt("Word1")
	r.Word3, r.Word4, r.Word5 = v.wordAt("Word3"), v.wordAt("Word4"), v.wordAt("Word5")
	r.Word6, r.Word7 = v.wordAt("Word6"), v.wordAt("Word7")
	r.Word2, r.Half1, r.Half2, r.Flags = uint16(v.wordAt("Word2")), uint16(v.wordAt("Half1")), uint16(v.wordAt("Half2")), uint8(v.wordAt("Flags"))
	if b := v.field("Bytes"); b != nil {
		for i := range r.Bytes {
			if i < len(b.children) {
				r.Bytes[i] = byte(b.children[i].word)
			}
		}
	}
	return r
}
func projectTextPosition(v *codecValue) TextPosition {
	return TextPosition{v.u32("A"), v.u32("B"), v.u32("C"), v.u32("D")}
}
func projectTextStyle(v *codecValue) TextStyle {
	s := TextStyle{A: v.u32("A"), B: v.u32("B"), C: v.u32("C"), Color: colorMember(v, "Color")}
	if f := v.field("Halves"); f != nil {
		for i := range s.Halves {
			if i < len(f.children) {
				s.Halves[i] = uint16(f.children[i].word)
			}
		}
	}
	if f := v.field("Extra"); f != nil {
		for i := range s.Extra {
			if i < len(f.children) {
				s.Extra[i] = uint16(f.children[i].word)
			}
		}
	}
	return s
}
func projectTextAccessibility(v *codecValue) TextAccessibility {
	a := TextAccessibility{Start: v.start, Text: v.textAt("Text"), Word2Offset: v.offset("Word2"), HasWord2: v.field("Word2") != nil, Word4Offset: v.offset("Word4"), MiddleOffset: v.offset("Middle")}
	a.Word1, a.Word2, a.Word3 = v.u32("Word1"), v.u32("Word2"), v.u32("Word3")
	a.Word4, a.Word5, a.Word6 = v.u32("Word4"), v.u32("Word5"), v.u32("Word6")
	a.Word7, a.Word8 = v.u32("Word7"), v.u32("Word8")
	a.Word9, a.Field10, a.Field11, a.Field12 = v.u32("Word9"), v.u32("Field10"), v.u32("Field11"), v.u32("Field12")
	a.PerCharacter, a.PerCharacterOffset = projectByteList(v, "PerCharacter"), v.offset("PerCharacter")
	a.Links = projectList(v, "Links", projectTextLink)
	a.Referenced = projectWordList(v, "Referenced")
	a.Notes = projectList(v, "Notes", projectTextNote)
	if scheme := v.field("Scheme"); scheme != nil {
		x := projectColorScheme(scheme)
		a.Scheme = &x
	}
	if v.field("Middle") != nil {
		a.Middle = make([]int32, textAccMiddleWords)
		projectArray(v, "Middle", a.Middle)
	}
	a.Marked = projectWordList(v, "Marked")
	a.Slots = projectList(v, "Slots", projectTextSlot)
	a.LiveControlProperties = projectList(v, "Editable", func(item *codecValue) LiveControlProperties { return projectEditable(item.field("value")) })
	return a
}
func projectTextSlot(v *codecValue) TextSlot {
	s := TextSlot{Start: v.start}
	projectArray(v, "Words", s.Words[:])
	projectArray(v, "Trailing", s.Trailing[:])
	if f := v.field("Fields"); f != nil {
		s.Version = f.version
		projectArray(v, "Fields", s.Fields[:])
	}
	return s
}
func projectTextLink(v *codecValue) TextLink {
	l := TextLink{Kind: v.u32("Kind"), Target: v.textAt("Target"), VariableOI: v.u32("VariableOI"), NewWindowWord: v.u32("NewWindowWord")}
	if meta := v.field("Meta"); meta != nil {
		m := projectMetadataRecord(meta)
		l.Meta = &m
	}
	return l
}
func projectTextNote(v *codecValue) TextNote {
	n := TextNote{Author: v.textAt("Author"), Comment: v.textAt("Comment"), Color: colorMember(v, "Color")}
	n.Half1, n.Half2, n.Half3 = v.u32("Half1"), int32(int16(v.u32("Half2"))), v.u32("Half3")
	n.Word1, n.Word2 = v.u32("Word1"), v.u32("Word2")
	n.Half4, n.Half5, n.Half6, n.Half7, n.Half8 = v.u32("Half4"), v.u32("Half5"), v.u32("Half6"), v.u32("Half7"), v.u32("Half8")
	n.Half9, n.Word3 = v.u32("Half9"), v.u32("Word3")
	n.Word4, n.Word5, n.Word6 = v.u32("Word4"), v.u32("Word5"), v.u32("Word6")
	n.HalfField10, n.Word7, n.HalfField11, n.Word8 = v.u32("HalfField10"), v.u32("Word7"), v.u32("HalfField11"), v.u32("Word8")
	n.Word9, n.Field10, n.Field11, n.Field12, n.Field13, n.Field14 = v.u32("Word9"), v.u32("Field10"), v.u32("Field11"), v.u32("Field12"), v.u32("Field13"), v.u32("Field14")
	n.Pair1, n.Pair2 = v.u32("Pair1"), v.u32("Pair2")
	if f := v.field("Pair1"); f != nil && f.kind == codecU16 {
		n.Pair1 = int32(int16(n.Pair1))
		n.Pair2 = int32(int16(n.Pair2))
	}
	if f := v.field("Props"); f != nil {
		p := projectEditable(f)
		n.Props = &p
	}
	return n
}
func projectRevisionList(v *codecValue) *RevisionList {
	m := &RevisionList{Version: int32(v.version), Values: []int32{}, Entries: []RevisionReferenceEntry{}}
	for i := range v.list("Entries") {
		item := &v.field("Entries").children[i]
		e := projectRevisionEntry(item.field("entry"))
		e.VariableOI, e.VariableOIOffset = item.u32("VariableOI"), item.offset("VariableOI")
		// Entry offsets are relative to the revision list, not the containing
		// text body.
		e.Start -= v.start
		e.End -= v.start
		e.VariableOIOffset -= v.start
		e.Word1Offset -= v.start
		e.AuthorOffset -= v.start
		e.TimestampOffset -= v.start
		if e.Block102Offset != 0 {
			e.Block102Offset -= v.start
		}
		if e.Block103Offset != 0 {
			e.Block103Offset -= v.start
		}
		if e.Block104Offset != 0 {
			e.Block104Offset -= v.start
		}
		if e.Block105Offset != 0 {
			e.Block105Offset -= v.start
		}
		m.Entries = append(m.Entries, e)
	}
	return m
}
func projectRevisionEntry(v *codecValue) RevisionReferenceEntry {
	if v == nil {
		return RevisionReferenceEntry{}
	}
	e := RevisionReferenceEntry{
		Version: int32(v.version), Start: v.start, End: v.end,
		Word1: v.wordAt("Word1"), Word1Offset: v.offset("Word1"),
		Author: v.textAt("Author"), AuthorOffset: v.offset("Author"),
		Timestamp: v.bitsAt("Timestamp"), TimestampOffset: v.offset("Timestamp"),
		Block102Word: v.wordAt("Block102Word"), Block105Word: v.wordAt("Block105Word"),
		Block102Offset: v.offset("block102"), Block103Offset: v.offset("block103"),
		Block104Offset: v.offset("block104"), Block105Offset: v.offset("block105"),
	}
	e.Block103Words = projectWordList(v, "Block103Words")
	if e.Block103Words == nil && v.field("block103") != nil {
		e.Block103Words = []int32{}
	}
	e.Block104Texts = projectList(v, "Block104Texts", projectText)
	if e.Block104Texts == nil && v.field("block104") != nil {
		e.Block104Texts = []string{}
	}
	return e
}
func projectRevisionMark(v *codecValue) TextRevisionMark {
	return TextRevisionMark{A: v.u32("A"), B: v.u32("B"), Left: v.u32("Left"), Top: v.u32("Top"), Right: v.u32("Right"), Down: v.u32("Down"), Index: v.u32("Index")}
}
func projectTextFlow(v *codecValue) TextFlow {
	f := TextFlow{A: v.u32("A"), B: v.u32("B")}
	f.Records = projectList(v, "Records", func(item *codecValue) [6]int32 {
		var words [6]int32
		for i := range words {
			if i < len(item.children) {
				words[i] = int32(item.children[i].word)
			}
		}
		return words
	})
	return f
}
func projectTextRule(v *codecValue) ComponentRule {
	if v == nil {
		return ComponentRule{}
	}
	r := ComponentRule{Version: v.version, Words: projectWords(v, textRuleCodec.fields), SimpleCondition: v.u32("SimpleCondition"), HasSimpleCondition: true, Name: v.textAt("Name"), HasName: true, OI: v.u32("OI"), WatchLevel: v.u32("WatchLevel"), HasWatchLevel: true, TraceLevel: v.u32("TraceLevel"), HasTraceLevel: true, SubstitutionTime: v.u32("SubstitutionTime"), HasSubstitutionTime: v.field("SubstitutionTime") != nil, ConditionVarOI: v.u32("ConditionVarOI"), HasConditionVarOI: v.field("ConditionVarOI") != nil, CompareValue: v.textAt("CompareValue"), HasCompareValue: v.field("CompareValue") != nil, Script: v.textAt("Script"), HasScript: v.field("Script") != nil}
	return r
}
