package payload

import "fmt"

// The container's grid: the grid container, layout structure and logical cell.
//
// A container carries a flag near the end of its derived section, and when it
// is set a grid follows, stored as nested records.
//
// A three by three grid stores 102, 102, 3, 3, 10 and then the nine words 1 to
// 9, and 112, the logical-cell class base, appears where the first cell starts.
//
// The declarations in class_container_schema.go list the stored grid fields.
// The grid records store version 102 for both wrapper and structure; a logical
// cell stores version 112.

// The class bases. A logical cell's base is 112, which is why a version of 112
// stores no terminator: the terminator gate is |base| < |version|.
const (
	GridContainerBase int32 = 100
	GridStructureBase int32 = 100
	LogicalCellBase   int32 = 112
)

// The smallest grid entry is its four-byte ID plus the twelve-word logical-cell
// prefix.
const gridCellMinBytes = 13 * 4

// A LogicalCell is one cell of a container's grid.
type LogicalCell struct {
	Version Version
	// The first twelve fields follow the DXF export order, except for the two
	// uninterpreted words Field1 and Field2.
	ChildIndex                   int32
	VerticalSpan, HorizontalSpan int32
	StartRow, StartColumn        int32
	Field1, Field2               int32
	PaddingLeft, PaddingRight    int32
	PaddingTop, PaddingBottom    int32
	Alignment                    int32
	Width, Height                int32
	HasDimensions                bool
	Brush                        int32
	BrushFillColor               Color
	HasBrushProperties           bool
	Field3, Field4               int32
	HideOnSmallScreens           int32
	HasVisibility                bool
	Field5, Field6               int32
	// Name is the string the cell ends with. An empty name is stored untagged.
	Name string
	// RawWords preserves scalar logical-cell members whose semantics are not
	// established, with their stream offsets. No reader decision depends on the
	// offsets.
	RawWords []LogicalCellRawWord
	// Stopped names the record the reader could not cross.
	Stopped string
}

// LogicalCellRawWord is one unnamed scalar member.
type LogicalCellRawWord struct {
	Index        int
	StreamOffset int
	Value        int32
}

// A GridEntry is one cell slot: an index and the cell itself.
type GridEntry struct {
	ID   int32
	Cell LogicalCell
}

// A Grid is a container's grid.
type Grid struct {
	// Version is the grid container's version, and StructureVersion the layout
	// structure's inside it.
	Version, StructureVersion Version
	// Rows, Columns and NextCellID are the three counts the structure opens
	// with. The backbone that follows is Rows by Columns words.
	Rows, Columns, NextCellID int32
	// Backbone is the row-major grid of slot identifiers.
	Backbone []int32
	// Cells are the occupied slots.
	Cells []GridEntry
	// Stopped names the record the reader could not cross.
	Stopped string
}

// Validate checks the grid relationships that are intrinsic to the payload:
// dimensions, cell identifiers, spans, coverage and child-index assignment.
//
// Presentation conversion stays in internal/exstream, but invalid stored enum
// and Boolean values are rejected here so every adapter sees the same
// structurally valid grid.
func (g Grid) Validate(childCount int) (int, error) {
	if g.Rows <= 0 || g.Columns <= 0 {
		return 0, fmt.Errorf("grid row or column count is not positive")
	}
	slotCount := int64(g.Rows) * int64(g.Columns)
	if slotCount != int64(len(g.Backbone)) {
		return 0, fmt.Errorf("grid backbone length does not match its dimensions")
	}
	if len(g.Cells) == 0 || int64(len(g.Cells)) > slotCount {
		return 0, fmt.Errorf("grid logical-cell count is not bounded by its dimensions")
	}
	if g.NextCellID <= 1 {
		return 0, fmt.Errorf("grid next logical-cell ID is not recognized")
	}

	backboneIDs := make(map[int32]struct{}, len(g.Cells))
	for _, id := range g.Backbone {
		if id <= 0 || id >= g.NextCellID {
			return 0, fmt.Errorf("grid backbone contains an out-of-range logical-cell ID")
		}
		backboneIDs[id] = struct{}{}
	}
	if len(backboneIDs) != len(g.Cells) {
		return 0, fmt.Errorf("grid backbone and logical-cell counts disagree")
	}

	recordIDs := make(map[int32]struct{}, len(g.Cells))
	childIndexes := make(map[int32]struct{}, len(g.Cells))
	for _, entry := range g.Cells {
		if _, present := backboneIDs[entry.ID]; !present || entry.ID <= 0 || entry.ID >= g.NextCellID {
			return 0, fmt.Errorf("logical-cell ID is not present in the grid backbone")
		}
		if _, duplicate := recordIDs[entry.ID]; duplicate {
			return 0, fmt.Errorf("logical-cell ID is duplicated")
		}
		recordIDs[entry.ID] = struct{}{}

		cell := entry.Cell
		if cell.VerticalSpan <= 0 || cell.HorizontalSpan <= 0 || cell.Width < 0 || cell.Height < 0 {
			return 0, fmt.Errorf("logical-cell span is not positive or dimensions are negative")
		}
		if cell.PaddingLeft < 0 || cell.PaddingRight < 0 || cell.PaddingTop < 0 || cell.PaddingBottom < 0 ||
			int64(cell.PaddingLeft)+int64(cell.PaddingRight) > int64(cell.Width) ||
			int64(cell.PaddingTop)+int64(cell.PaddingBottom) > int64(cell.Height) {
			return 0, fmt.Errorf("logical-cell padding is outside its dimensions")
		}
		if cell.StartRow < 0 || cell.StartColumn < 0 ||
			int64(cell.StartRow)+int64(cell.VerticalSpan) > int64(g.Rows) ||
			int64(cell.StartColumn)+int64(cell.HorizontalSpan) > int64(g.Columns) {
			return 0, fmt.Errorf("logical-cell rectangle is outside the grid")
		}
		if cell.Alignment < 0 || cell.Alignment > 8 {
			return 0, fmt.Errorf("logical-cell alignment %d is not recognized", cell.Alignment)
		}
		if cell.HasBrushProperties && !isStoredBoolean(cell.Brush) {
			return 0, fmt.Errorf("logical-cell brush flag is not a boolean")
		}
		if cell.HasVisibility && cell.HideOnSmallScreens < 0 {
			return 0, fmt.Errorf("logical-cell visibility value is negative")
		}

		covered := int64(0)
		for slot, id := range g.Backbone {
			if id != entry.ID {
				continue
			}
			covered++
			row, column := int32(slot)/g.Columns, int32(slot)%g.Columns
			if row < cell.StartRow || row >= cell.StartRow+cell.VerticalSpan ||
				column < cell.StartColumn || column >= cell.StartColumn+cell.HorizontalSpan {
				return 0, fmt.Errorf("logical-cell backbone coverage is outside its rectangle")
			}
		}
		if covered != int64(cell.HorizontalSpan)*int64(cell.VerticalSpan) {
			return 0, fmt.Errorf("logical-cell span does not equal its backbone coverage")
		}

		switch {
		case cell.ChildIndex == -1:
		case cell.ChildIndex < 0 || int(cell.ChildIndex) >= childCount:
			return 0, fmt.Errorf("logical-cell child index is outside the contained-reference list")
		default:
			if _, duplicate := childIndexes[cell.ChildIndex]; duplicate {
				return 0, fmt.Errorf("logical-cell child index is duplicated")
			}
			childIndexes[cell.ChildIndex] = struct{}{}
		}
	}
	if len(recordIDs) != len(backboneIDs) {
		return 0, fmt.Errorf("grid backbone has no matching logical-cell record")
	}
	if len(childIndexes) != childCount {
		return 0, fmt.Errorf("logical-cell child indexes do not cover the contained-reference list")
	}
	return len(childIndexes), nil
}

func isStoredBoolean(value int32) bool {
	return value == 0 || value == 1
}
