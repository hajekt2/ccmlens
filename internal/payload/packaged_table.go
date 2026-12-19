package payload

import "strconv"

// The packaged form of the table derived record.
//
// A package stores the table derived record after the same base record the
// design repository uses, so the shared declarative codec reads the outer
// class for both.
//
// One nested record differs. A table cell's text object is the packaged text
// body, carrying the embedded-object wrapper the design-repository cell has no
// equivalent of. The cell wrapper stores that text object through the
// embedded-object slot and then the cell's own derived record. That composition
// is the whole of the difference.
//
// The field order and nested paths follow the declaration. In particular, this
// reader never searches for a terminator or a following block run.

// A PackagedTableRecord is the decoded derived table and the text objects its
// cells reach, in stored order. Public package output projects the text objects
// through the enclosing page or page-template owner.
type PackagedTableRecord struct {
	// TableRecord is the class itself, cells included. A packaged cell's Content is
	// nil: its text object is a packaged text body with a wrapper around it, and it
	// is reported through Texts rather than through the cell.
	TableRecord
	// Texts are the text objects the cells reach, in stored order: each cell's
	// own object first, then the objects embedded in it.
	Texts []*TextRecord
	// Stopped names the structure the reader could not cross. It shadows the
	// embedded TableRecord's own field and is the authoritative one: a cell that
	// fails inside the shared reader reports itself here, where the packaged
	// cell path can name what it was reading.
	Stopped string
}

const (
	packagedTableVersion       int32 = -108
	packagedTableCellBase      int32 = -100
	packagedTableCellVersionLo int32 = -100
	packagedTableCellVersion   int32 = -105
)

// ReadPackagedTableRecord reads the packaged path of the table derived record.
//
// baseVersion is the enclosing drawing-object version word, which the class's
// version gates compare against. The leading word is required to be exactly the
// version the packaged form stores, which is tighter than the shared reader's
// own bound.
func ReadPackagedTableRecord(c *Cursor, baseVersion int32) PackagedTableRecord {
	var out PackagedTableRecord
	if version := c.PeekI32(); version != packagedTableVersion {
		c.FailWith(ErrVersion, boundaryPackagedTableVersion+", "+strconv.FormatInt(int64(version), 10))
		out.Stopped = c.Stop()
		return out
	}
	out.TableRecord = readDeclaredTableRecordWithCellReader(c, baseVersion, out.readCell)
	if out.Stopped == "" {
		out.Stopped = out.TableRecord.Stopped
	}
	if c.Err() != nil && out.Stopped == "" {
		out.Stopped = "a packaged table record"
	}
	return out
}

// readCell reads one cell wrapper record: the cell's text object, then the
// cell's own derived class.
func (p *PackagedTableRecord) readCell(c *Cursor) TableCell {
	var cell TableCell
	what := "table cell[" + strconv.Itoa(len(p.TableRecord.Cells)) + "]"

	text := readPackagedTextObjectForTable(c)
	if c.Err() != nil || text.Stopped != "" {
		if p.Stopped == "" {
			p.Stopped = text.Stopped
		}
		if p.Stopped == "" {
			p.Stopped = packagedTableStop(c, what+" "+boundaryPackagedTableCellText)
		}
		return cell
	}
	p.Texts = append(p.Texts, &text.Text)
	p.Texts = append(p.Texts, text.Embedded...)

	readPackagedTableCellDerived(c, &cell, what)
	if c.Err() != nil && p.Stopped == "" {
		p.Stopped = packagedTableStop(c, what+" "+boundaryPackagedTableCellDerived)
	}
	return cell
}

// The version gates of the cell derived record.
//
// These compare against the cell's own version word. A packaged cell is stored
// at -105 and the base class at -184, so every gate is taken.
const (
	packagedCellRuleFrom     int32 = -24
	packagedCellFillFrom     int32 = -33
	packagedCellSpanFrom     int32 = -52
	packagedCellOverlapFrom  int32 = -56
	packagedCellWidthFrom    int32 = -63
	packagedCellComposeFrom  int32 = -71
	packagedCellTotalVarFrom int32 = -77
	packagedCellSplitFrom    int32 = -88
	packagedCellHeaderFrom   int32 = -94
	packagedCellAutoJoinFrom int32 = -104
	packagedCellShapeFrom    int32 = -102
)

// readPackagedTableCellDerived reads the packaged cell derived record. The
// version-or-first-field comparison is a signed less-than against -100, so
// exactly -100 reads as the first field.
func readPackagedTableCellDerived(c *Cursor, cell *TableCell, what string) {
	obj, column := ReadOptionalVersion(c, packagedTableCellBase, packagedTableCellVersionLo)
	cell.Version = obj.Version
	cell.Column = column
	version := int32(obj.Version)
	if version < packagedTableCellVersion {
		c.FailWith(ErrVersion, what+" version "+strconv.FormatInt(int64(version), 10)+
			" "+boundaryPackagedTableCellPast)
		return
	}
	cell.Row = c.I32()
	if version > packagedCellRuleFrom {
		packagedCellEnd(c, obj, cell)
		return
	}
	cell.CellRule = c.Text()
	if version > packagedCellFillFrom {
		packagedCellEnd(c, obj, cell)
		return
	}
	// The fill selector and the three fields it admits. The selector is carried
	// as stored: the table of seven values applies only to a base-class version
	// the packaged form does not use.
	cell.FrameSelector = c.I32()
	cell.FrameStyle = cell.FrameSelector
	if cell.FrameSelector != 0 {
		cell.LineType = c.I32()
		cell.FrameColor = readPackagedCurrentColor(c, what+" fill color")
		cell.LineWeight = c.I32()
	}
	if version > packagedCellSpanFrom {
		packagedCellEnd(c, obj, cell)
		return
	}
	cell.ColumnSpan = c.I32()
	if version > packagedCellOverlapFrom {
		packagedCellEnd(c, obj, cell)
		return
	}
	cell.Overlap = c.I32()
	if version <= packagedCellWidthFrom {
		cell.CellWidth = c.I32()
		cell.CellWidthPresent = true
	}
	if version <= packagedCellComposeFrom {
		cell.ComposeTime = c.I32()
	}
	if version <= packagedCellTotalVarFrom {
		cell.CellTotalVarUse = c.I32()
	}
	if version <= packagedCellSplitFrom {
		cell.CellSplit = c.I32()
	}
	if version <= packagedCellHeaderFrom {
		cell.CellOverlapHeaderPosition = c.I32()
	}
	if version <= packagedCellAutoJoinFrom {
		cell.AutoJoinEqualOI = c.I32()
	}
	if c.Err() != nil {
		return
	}
	if version > packagedCellShapeFrom {
		packagedCellEnd(c, obj, cell)
		return
	}

	// The four declared blocks: the cell's frame shape, current variable index,
	// metadata properties and the column start.
	if end, present := obj.BlockBody(SizeVariable); present {
		shape := ReadFrameShape(c)
		cell.FrameShape = &shape
		if weights, sides, consistent := shape.SideLineWeights(); consistent {
			cell.FrameSideWeights = weights
			cell.FrameSidePresent = sides
		}
		obj.EndBlock(end)
	}
	if _, present := obj.Block(4); present {
		cell.CurrentVariableIndex = c.I32()
		cell.CurrentVariableIndexPresent = true
	}
	if end, present := obj.BlockBody(SizeVariable); present {
		meta := ReadMetadataRecord(c)
		cell.MetadataRecord = &meta
		obj.EndBlock(end)
	}
	if _, present := obj.Block(4); present {
		cell.ColumnStart = c.I32()
		cell.ColumnStartPresent = true
	}
	packagedCellEnd(c, obj, cell)
}

// packagedCellEnd steps over any block this reader did not read, consumes the
// terminator and records where the cell finished.
func packagedCellEnd(c *Cursor, obj *Object, cell *TableCell) {
	obj.End()
	if c.Err() == nil {
		cell.End = c.At()
	}
}

// readPackagedCurrentColor reads a colour record and requires the current
// version exactly, which is tighter than ReadColor's own bound. A colour record
// is stored at version 0 elsewhere, so this check belongs to the packaged table
// form rather than to the class.
func readPackagedCurrentColor(c *Cursor, what string) Color {
	version := c.PeekI32()
	out := ReadColor(c)
	if c.Err() == nil && version != 101 {
		c.FailWith(ErrVersion, what+" is a colour record at version "+strconv.FormatInt(int64(version), 10)+
			", want current version 101")
	}
	return out
}

func packagedTableStop(c *Cursor, fallback string) string {
	if c.Stop() != "" {
		return c.Stop()
	}
	return fallback
}
