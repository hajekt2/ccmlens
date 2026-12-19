package payload

// TextBoxRecord is the public read view of a COMPTYPE 14 derived record. Its
// fields are serialized after the text body, with no independent framing.
type TextBoxRecord struct {
	Points, DesignPoints                                []Point
	Capacity, DesignCapacity                            int32
	WrapAroundCode, PolyTextFlag, DocxPartCode          int32
	HasWrapAroundCode, HasPolyTextFlag, HasDocxPartCode bool
	WrapAroundOffset, PolyTextOffset, DocxPartOffset    int
	End                                                 int
}

// readTextBoxRecord reads the derived class using the drawing-object version,
// and returns the decoded field tree with it.
func readTextBoxRecord(c *Cursor, baseVersion int32) (TextBoxRecord, codecValue) {
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	value := decodeCodecContext(c, &textBoxRecordCodec, 0, true, nil, "", context)
	field := func(name string) *codecValue { return value.field(name) }
	word := func(name string) int32 {
		if f := field(name); f != nil {
			return int32(f.word)
		}
		return 0
	}
	points := func(name string) []Point {
		f := field(name)
		if f == nil || len(f.children) == 0 {
			return nil
		}
		out := make([]Point, len(f.children))
		for i, item := range f.children {
			out[i] = Point{X: int32(item.field("x").word), Y: int32(item.field("y").word)}
		}
		return out
	}
	present := func(name string) bool {
		f := field(name)
		return f != nil && f.end > f.start
	}
	b := TextBoxRecord{
		Points: points("Points"), DesignPoints: points("DesignPoints"),
		Capacity: word("Capacity"), DesignCapacity: word("DesignCapacity"),
		WrapAroundCode: word("WrapAroundCode"), PolyTextFlag: word("PolyTextFlag"), DocxPartCode: word("DocxPartCode"),
		HasWrapAroundCode: present("WrapAroundCode"), HasPolyTextFlag: present("PolyTextFlag"), HasDocxPartCode: present("DocxPartCode"),
	}
	if !present("DesignCapacity") {
		b.DesignCapacity = b.Capacity
	}
	if f := field("WrapAroundCode"); f != nil {
		b.WrapAroundOffset = f.start
	}
	if f := field("PolyTextFlag"); f != nil {
		b.PolyTextOffset = f.start
	}
	if f := field("DocxPartCode"); f != nil {
		b.DocxPartOffset = f.start
	}
	if c.Err() == nil {
		b.End = c.At()
	}
	return b, value
}

// ReadTextBoxRecord is the semantic facade used by the component reader.
func ReadTextBoxRecord(c *Cursor, baseVersion int32) TextBoxRecord {
	result, _ := readTextBoxRecord(c, baseVersion)
	return result
}
