package payload

// TableRecord and the three classes it contains: TableRow, TableColumn and
// TableCell. COMPTYPE 5 reads to its exact last byte through these classes.
//
// All four have class base -100. Every version gate in all four compares
// against the drawing-object version rather than the class's own, so the base
// version is carried down through the whole family.
//
// The classes put their later revisions in declared-size blocks. Their
// declarations list the known blocks; an unknown nested record fails closed
// rather than being skipped.
//
// The stream order is cells, then columns, then rows, and the three counts are
// not adjacent: the column count is the class's first field, the row count the
// next word, and the cell count seven words later. The three column widths of
// a header table sit after all of its cells.
//
// A cell is not just a cell record. The cell stores the object it contains
// first and only then its own fields, and that object is a text body.
//
// Two of the row class's groups are gated on the row's own values rather than
// on a version: the repeat and section fields behind a non-zero row type, and
// the grouping detail behind that plus a section start. The rule identifier is
// stored twice, as two consecutive words.
//
// Field names follow the stored field layouts.

// The class bases and the value each one's leading word must be under to be a
// version rather than the class's first field. The two do not track each
// other.
const (
	TableRecordBase     int32 = -100
	TableRowBase        int32 = -100
	TableColumnBase     int32 = -100
	TableCellBase       int32 = -100
	tableRecordVerBelow int32 = -99
	tableRowVerBelow    int32 = -99
	tableColumnVerBelow int32 = -99
	tableCellVerBelow   int32 = -100
)

// A TableRecord is the derived part of a table component.
type TableRecord struct {
	Version Version
	// ColumnCount is the class's first field, RowCount the next word and
	// CellCount seven words later.
	ColumnCount, RowCount, CellCount int32
	// Cells, Columns and Rows are read in stored order, which is also the
	// order they appear in the stream.
	Cells   []TableCell
	Columns []TableColumn
	Rows    []TableRow
	// Stopped names the record the reader could not cross.
	Stopped string
	// TitlePos is the title-position enumeration and TitleHeight the title
	// height word.
	TitlePos, TitleHeight int32
	// AlternateFill is the alternate-fill flag and RemoveEmptyRows the
	// remove-empty-rows flag. Alternate fill is stored first.
	AlternateFill, RemoveEmptyRows int32
	// SortVar is the sort-variable OI and SortVarIndex its index.
	SortVar, SortVarIndex int32
	// FrameStyle is the frame-style enumeration and FrameStyleExtent its extent
	// word.
	FrameStyle, FrameStyleExtent int32
	// The legend box settings, in order: EnableLegendBoxes, LegendBoxPos,
	// LegendBoxPosY, LegendBoxSize and LegendFrameStyle, followed by the legend
	// colour.
	EnableLegendBoxes, LegendBoxPos, LegendBoxPosY, LegendBoxSize int32
	LegendFrameStyle                                              int32
	LegendColor                                                   Color
	// KeepGroupsTogether is the keep-groups-together flag and TableType the table
	// type enumeration.
	KeepGroupsTogether, TableType int32
	// EnableDataSections is the enable-data-sections flag.
	EnableDataSections int32
	// HorizontalFlowBreak is the horizontal break-flow enumeration, AutoFitWidth the
	// auto-fit flag, AutoWidth the auto-width word and TableBreakDelta the table
	// break delta.
	HorizontalFlowBreak, AutoFitWidth, AutoWidth, TableBreakDelta int32
	// SystemTableColumn is the use-system-table-column flag.
	SystemTableColumn int32
	// PageTotals is the counted page-total list stored before the blocks. Each
	// entry is three or four words depending on the base version.
	PageTotals []TablePageTotal
	// IgnoreOrphansWithSerpentineRows and RTFTable are the one-word blocks at
	// revisions -104 and -105.
	IgnoreOrphansWithSerpentineRows, RTFTable int32
	// Block103 is the two-word reserved block whose members are not named.
	Block103 [2]int32
	// End is the offset after the object's terminator.
	End int
}

// A TablePageTotal is one page-total entry. The JSON output names the four
// stored members in this order.
type TablePageTotal struct {
	Type, VariableOI, BasisVariableOI, CalculationMethod int32
}

// Version thresholds for the fields that follow, all against the drawing-object
// version.
const (
	tableRecordAlternateFillBefore   int32 = -16
	tableRecordRemoveEmptyRowsBefore int32 = -113
	tableRecordSortVarBefore         int32 = -41
	tableRecordFrameBefore           int32 = -44
	tableRecordLegendBefore          int32 = -45
	tableRecordSectionsBefore        int32 = -76
	tableRecordSection4Before        int32 = -97
	tableRecordTypeBefore            int32 = -84
	tableRecordDataSecBefore         int32 = -85
	tableRecordBreakBefore           int32 = -103
	tableRecordDeltaBefore           int32 = -105
	tableRecordSysColBefore          int32 = -115
	tableRecordExtentBefore          int32 = -127
)

// A TableColumn is one column of a table.
type TableColumn struct {
	Version Version
	// Width is the class's first field.
	Width int32
	// LineLeft and LineRight are the left and right line positions, and the two
	// colours after them the lines' own.
	LineLeft, LineRight     int32
	LeftColor, RightColor   Color
	WeightLeft, WeightRight int32
	// Rule is the inline usage rule, present only when the column carries one.
	// The column stores it in the text-body rule form rather than the ordinary
	// form, which has its own layout.
	HasRule bool
	Rule    *ComponentRule
	// RuleOI is the saved rule OI.
	RuleOI int32
	// AutoWidth is the auto-width enumeration, MaxAutoWidth and MinAutoWidth the
	// auto-width bounds, and AutoColumnType the auto-column-type enumeration.
	AutoWidth, MaxAutoWidth, MinAutoWidth, AutoColumnType int32
	// RepeatMethod is the repeat-method enumeration, RepeatCount the repeat count
	// and RepeatVar the repeat-variable OI.
	RepeatMethod, RepeatCount, RepeatVar int32
	// PageBegin is the page-begin flag, OrphanColumns the orphan-column count,
	// BreakVar the break-variable OI, Grouped the grouped flag and
	// GroupedColumnMode the grouped-column mode.
	PageBegin, OrphanColumns, BreakVar, Grouped, GroupedColumnMode int32
	// Words holds stored words in stored order. The values overlap named
	// fields: the column entry is the saved-rule OI.
	Words []int32
}

// Version thresholds for the fields that follow, against the drawing-object
// version.
const (
	tableColumnRuleBefore int32 = -36
	tableColumnAutoBefore int32 = -103
)

// A TableRow is one row of a table.
//
// The row's cells and columns are stored by TableRecord, not in this record. The
// two nullable references in block -102 are read and not reported. Blocks -108
// and -109 hold an integer list and optional editable properties.
type TableRow struct {
	Version Version
	// Height is the class's first field.
	Height int32
	// LineAbove and LineBelow are the above and below line positions, with the
	// two colours after them and the two weights after those.
	LineAbove, LineBelow     int32
	AboveColor, BelowColor   Color
	WeightAbove, WeightBelow int32
	Joined                   int32
	RowSplit, SizedCells     int32
	// SizedCellsOffset is the cells-sized flag's byte position in the payload.
	SizedCellsOffset        int
	RowType, RepeatCount    int32
	Process, SectionBegin   int32
	SectionOrphan           int32
	SectionMaxRows, RefVar  int32
	AutoSized               int32
	RepeatVarCount          int32
	SerpentineCells         int32
	SectionUse              int32
	SectionName             string
	SectionRefVar           int32
	PageBegin               int32
	SpecialRowProps         int32
	Grouped, GroupedRowMode int32
	Level, IncludeLevel     int32
	RepeatHeaders           int32
	IncludeHigher           int32
	ColumnFlow              int32
	FixedSize               int32
	Filter                  string
	LegendBox               int32
	LegendStyleColor        Color
	Overlap                 int32
	// DividedRepeatRows is the divided-repeat-row count in block -106, and
	// DividedRepeatRowsOffset its byte position in the payload.
	DividedRepeatRows       int32
	DividedRepeatRowsOffset int
	// HasRule reports that the row carries an inline usage rule.
	HasRule bool
	Rule    *ComponentRule
	// RuleOI is the rule identifier, stored twice.
	RuleOI int32
	// Words holds stored words in stored order. The first two entries are the
	// two copies of the saved-rule word, and the entry stored at older versions
	// is the legend style word.
	Words []int32
}

// Version thresholds for the fields that follow, against the drawing-object
// version.
const (
	tableRowRowSplitBefore   int32 = -86
	tableRowSizedCellsBefore int32 = -62
	tableRowSectionMaxBefore int32 = -95
	tableRowAutoSizeBefore   int32 = -43
	tableRowRepeatVarBefore  int32 = -5
	tableRowSerpentineBefore int32 = -99
	tableRowSectionNmBefore  int32 = -10
	tableRowPageBeginBefore  int32 = -13
	tableRowSpecialBefore    int32 = -57
	tableRowSpecialOldBefore int32 = -78
	tableRowRuleBefore       int32 = -21
	tableRowRuleFlagBefore   int32 = -29
	tableRowGroupedBefore    int32 = -24
	tableRowLevelBefore      int32 = -28
	tableRowColumnFlowBefore int32 = -33
	tableRowFixedSizeGate    int32 = -34
	tableRowFixedSizeBefore  int32 = -37
	tableRowFilterBefore     int32 = -39
	tableRowLegendBoxBefore  int32 = -46
	tableRowLegStyleBefore   int32 = -53
	tableRowOverlapBefore    int32 = -74
)

// A TableCell is one cell of a table row.
// TableRecord stores its TableCell records before its columns and rows.
type TableCell struct {
	// Content is the object the cell contains, which is stored before any field
	// of the cell's own. It is a text body: the payload's leading word is 113, the
	// text-body version at base 84.
	Content *TextRecord
	Version Version
	// Start, ColumnOffset, RowOffset, LineWeightOffset, ColumnSpanOffset and
	// CellWidthOffset are the byte positions of those fields in the payload.
	Start, ColumnOffset, RowOffset, LineWeightOffset, ColumnSpanOffset, CellWidthOffset int
	// Column is the class's first field, and Row the row index.
	Column, Row int32
	// CellRule is the cell's rule string.
	CellRule string
	// FrameSelector is the stored frame word. For the older -71..-32
	// parent-version range, selector values 1..7 map to FrameStyle values 4, 8,
	// 12, 15, 1, 2 and 3. For newer records the stored word is already the
	// frame style.
	FrameSelector int32
	// FrameStyle is the effective frame style. When it is non-zero the cell
	// carries a line type, colour and weight.
	FrameStyle int32
	LineType   int32
	FrameColor Color
	LineWeight int32
	// ColumnSpan is the column count. The position and span are explicit stream
	// fields; no geometry matching is needed to attach the body to its cell.
	ColumnSpan int32
	// Overlap, CellWidth, ComposeTime, CellTotalVarUse, CellSplit,
	// CellOverlapHeaderPosition and AutoJoinEqualOI are the remaining plain
	// fields, in stored order.
	Overlap, CellWidth, ComposeTime, CellTotalVarUse int32
	CellWidthPresent                                 bool
	CellSplit, CellOverlapHeaderPosition             int32
	AutoJoinEqualOI                                  int32
	// FrameShape is the cell-owned frame-shape record in block -102. Its line
	// children carry the side-specific mixed frame styles.
	FrameShape       *FrameShape
	FrameShapeOffset int
	// FrameSideWeights is in left, right, top, bottom order. Presence is kept
	// separately so a stored zero line weight is not mistaken for absence.
	FrameSideWeights [4]int32
	FrameSidePresent [4]bool
	// MetadataRecord is the cell-owned accessibility record in block -104.
	// MetadataRecordOffset is its version word's byte position in the payload.
	MetadataRecord       *MetadataRecord
	MetadataRecordOffset int
	// CurrentVariableIndex is the cell-owned current-variable index scalar in block
	// -103. Its presence is independent from its value, including zero.
	CurrentVariableIndex        int32
	CurrentVariableIndexOffset  int
	CurrentVariableIndexPresent bool
	// ColumnStart is the bounded scalar in block -105, the cell's horizontal
	// start coordinate in the same units as the cell width.
	ColumnStart        int32
	ColumnStartOffset  int
	ColumnStartPresent bool
	// End is the offset after this cell's own terminator.
	End int
}

// Version thresholds for the fields that follow, against the drawing-object
// version.
const (
	tableCellRuleBefore                  int32 = -24
	tableCellFrameBefore                 int32 = -32
	tableCellFrameNewFrom                int32 = -71
	tableCellColumnSpanBefore            int32 = -51
	tableCellOverlapBefore               int32 = -55
	tableCellWidthBefore                 int32 = -62
	tableCellComposeTimeBefore           int32 = -70
	tableCellTotalVarUseBefore           int32 = -76
	tableCellSplitBefore                 int32 = -87
	tableCellOverlapHeaderPositionBefore int32 = -93
	tableCellAutoJoinEqualOIBefore       int32 = -103
)

// tableCellFrameStyle maps the older cell frame selector to a frame style. It
// returns zero for selectors outside the seven stored values.
func tableCellFrameStyle(selector int32) int32 {
	switch selector {
	case 1:
		return 4
	case 2:
		return 8
	case 3:
		return 12
	case 4:
		return 15
	case 5:
		return 1
	case 6:
		return 2
	case 7:
		return 3
	default:
		return 0
	}
}
