package exstream

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/payload"
)

// COMPTYPE 5 is one family for both COMPONENT and LIBRARYCOMPONENT owners.
func init() {
	registerSequentialAdapter(5, adaptTable)
}

const tableSequentialStopReason = "the implemented table classes did not consume the payload exactly"

// The shared decoder calls these entry points before applying the sequential
// read. They deliberately name only the format and failure reason.
func decodeComponentTablePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48-table"
	result.Reason = tableSequentialStopReason
	return result
}

func decodeLibraryComponentTablePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-library-component-0xffffff48-table"
	result.Reason = tableSequentialStopReason
	return result
}

// adaptTable maps the table's sequential stream onto the stable table result.
//
// The stream is the ownership relation. The table record writes its cells first,
// and every cell writes the contained text object before its own position and
// span. A body therefore stays attached to the cell record that contains it.
// Geometry is used only to validate the explicit position and to derive the
// vertical span, never to choose which cell owns which body.
func adaptTable(got payload.Component, a *sequentialDecode) {
	if got.Table == nil {
		return
	}

	table, colors, variableUses, basicLinks, variableLinks, internalLinks, reason := sequentialTable(got.Table)
	a.ownTablePresentation(got)
	a.ownTableContract(tableContract{
		table: table, colors: colors, variableUses: variableUses,
		basicLinks: basicLinks, variableLinks: variableLinks,
		internalLinks: internalLinks, live: controlLive(got.Header.LiveControlProperties),
		stop: reason,
	})
}

const tableVariableUsePartialReason = contentLiveConfigurationPartialReason

type tableContract struct {
	table         *DecodedContentTable
	colors        []DecodedContentConditionalColors
	variableUses  []DecodedContentVariableUse
	basicLinks    []DecodedContentBasicLink
	variableLinks []DecodedContentVariableLink
	internalLinks []DecodedContentInternalLink
	live          *DecodedContentLive
	stop          string
}

func (a *sequentialDecode) ownTablePresentation(got payload.Component) {
	a.clearTableFormatShell()
	a.ownString(&a.result.Encoding, "utf-16le", true)
	a.result.Appearance = a.ownComponentAppearance(got.Header)
	adaptComponentRect(got.Header, a)
}

func (a *sequentialDecode) clearTableFormatShell() {
	if a.result.Status == "unknown" && a.result.Reason == tableSequentialStopReason {
		a.result.Status, a.result.Reason = "", ""
		if a.result.RejectionReason == ContentDecodeRejectionUnattributed {
			a.result.RejectionReason = ""
		}
	}
}

func (a *sequentialDecode) ownTableContract(contract tableContract) {
	rejected := ContentDecodeRejectionReason("")
	if contract.stop != "" {
		rejected = ContentDecodeRejectionTableEnvelopeUnrecognized
		if contract.table != nil && contract.table.BodyStatus == "unknown" {
			rejected = ContentDecodeRejectionTableBodyStreamUnvalidated
		}
	}
	a.ownTableVerdict(contract.stop, rejected)
	tableStatus, tableReason := decodedStatus(contract.stop)
	a.result.Table = reportedPointerState(contract.table, tableStatus, tableReason)

	if contract.stop != "" {
		a.ownTableDependentValuesUnknown(contract.stop)
		return
	}
	ownOptionalReportedSlice(a,
		&a.result.ConditionalColors, contract.colors, "", len(contract.colors) != 0)

	a.ownTableVariableUses(contract.variableUses)
	ownOptionalReportedSlice(a,
		&a.result.BasicLinks, contract.basicLinks, "", len(contract.basicLinks) != 0)

	ownReportedSlice(a,
		&a.result.VariableLinks, contract.variableLinks, "")

	ownOptionalReportedSlice(a,
		&a.result.InternalLinks, contract.internalLinks, "", len(contract.internalLinks) != 0)

	a.ownTableLive(contract.live)
}

func (a *sequentialDecode) ownTableVerdict(stop string, rejected ContentDecodeRejectionReason) {
	a.ownDecoded(&a.result.Status, &a.result.Reason, stop)
	a.result.RejectionReason = rejected
}

func ownReportedPointerStatus[T any](a *sequentialDecode,
	target *Reported[T], value *T, valueStatus, valueReason string,
) {
	*target = reportedPointerState(value, valueStatus, valueReason)
}

func ownReportedTableSliceStatus[T any](a *sequentialDecode,
	target *Reported[[]T], value []T, valueStatus, valueReason string,
) {
	*target = reportedPointerState(&value, valueStatus, valueReason)
}

func (a *sequentialDecode) ownTableDependentValuesUnknown(stop string) {
	ownReportedSlice(a,
		&a.result.ConditionalColors, nil, stop)

	ownReportedSlice(a,
		&a.result.VariableUses, nil, stop)

	ownReportedSlice(a,
		&a.result.BasicLinks, nil, stop)

	ownReportedSlice(a,
		&a.result.VariableLinks, nil, stop)

	ownReportedSlice(a,
		&a.result.InternalLinks, nil, stop)

	liveStatus, liveReason := decodedStatus(stop)
	ownReportedPointerStatus(a, &a.result.Live, nil, liveStatus, liveReason)

}

func (a *sequentialDecode) ownTableVariableUses(value []DecodedContentVariableUse) {
	if len(value) == 0 {
		a.result.VariableUses = Reported[[]DecodedContentVariableUse]{}

		return
	}
	status, reason := "decoded", ""
	for _, use := range value {
		if use.Live.Value != nil {
			status, reason = "partial", tableVariableUsePartialReason
			break
		}
	}
	ownReportedTableSliceStatus(a, &a.result.VariableUses, value, status, reason)

}

func (a *sequentialDecode) ownTableLive(value *DecodedContentLive) {
	status, reason := "", ""
	if value != nil {
		status, reason = value.ConfigurationStatus, value.ConfigurationReason
	}
	ownReportedPointerStatus(a, &a.result.Live, value, status, reason)

}

func sequentialTable(read *payload.TableRecord) (
	*DecodedContentTable,
	[]DecodedContentConditionalColors,
	[]DecodedContentVariableUse,
	[]DecodedContentBasicLink,
	[]DecodedContentVariableLink,
	[]DecodedContentInternalLink,
	string,
) {
	if read.ColumnCount != int32(len(read.Columns)) ||
		read.RowCount != int32(len(read.Rows)) ||
		read.CellCount != int32(len(read.Cells)) {
		return nil, nil, nil, nil, nil, nil, "table list counts do not match the stored records"
	}

	table := &DecodedContentTable{
		ColumnCount: int64(read.ColumnCount), RowCount: int64(read.RowCount),
		CellCount: int64(read.CellCount), BodyStatus: "decoded",
	}
	settings, reason := sequentialTableSettings(read)
	if reason != "" {
		return nil, nil, nil, nil, nil, nil, reason
	}
	table.Settings = ReportedDecoded(*settings)
	table.Columns = make([]DecodedContentTableColumn, 0, len(read.Columns))
	for index, column := range read.Columns {
		left, reason := sequentialTableBorder(column.LineLeft, column.LeftColor, column.WeightLeft)
		if reason != "" {
			return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table column %d left border: %s", index+1, reason)
		}
		right, reason := sequentialTableBorder(column.LineRight, column.RightColor, column.WeightRight)
		if reason != "" {
			return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table column %d right border: %s", index+1, reason)
		}
		table.Columns = append(table.Columns, DecodedContentTableColumn{
			Number: int64(index + 1), Width: int64(column.Width), Unit: textLayoutUnit,
			LeftBorder: &left, RightBorder: &right,
			HasComponentRule:  column.HasRule,
			ComponentRuleOI:   int64(column.RuleOI),
			ComponentRuleName: tableComponentRuleName(column.Rule),
			AutoWidth:         int64(column.AutoWidth),
			MaxAutoWidth:      int64(column.MaxAutoWidth),
			MinAutoWidth:      int64(column.MinAutoWidth),
			AutoColumnType:    int64(column.AutoColumnType),
			RepeatMethod:      int64(column.RepeatMethod),
			RepeatCount:       int64(column.RepeatCount),
			RepeatVariableOI:  int64(column.RepeatVar),
			PageBegin:         int64(column.PageBegin),
			OrphanColumns:     int64(column.OrphanColumns),
			BreakVariableOI:   int64(column.BreakVar),
			Grouped:           int64(column.Grouped),
			GroupedColumnMode: int64(column.GroupedColumnMode),
		})
	}
	table.Rows = ReportedDecoded(make([]DecodedContentTableRow, 0, len(read.Rows)))
	for index, row := range read.Rows {
		top, reason := sequentialTableBorder(row.LineAbove, row.AboveColor, row.WeightAbove)
		if reason != "" {
			return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table row %d top border: %s", index+1, reason)
		}
		bottom, reason := sequentialTableBorder(row.LineBelow, row.BelowColor, row.WeightBelow)
		if reason != "" {
			return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table row %d bottom border: %s", index+1, reason)
		}
		*table.Rows.Value = append(*table.Rows.Value, DecodedContentTableRow{
			Number: int64(index + 1), Height: int64(row.Height), Unit: textLayoutUnit,
			TopBorder: &top, BottomBorder: &bottom,
			Joined:            int64(row.Joined),
			RowSplit:          int64(row.RowSplit),
			SizedCells:        int64(row.SizedCells),
			RowType:           int64(row.RowType),
			RepeatCount:       int64(row.RepeatCount),
			Process:           int64(row.Process),
			SectionBegin:      int64(row.SectionBegin),
			SectionOrphan:     int64(row.SectionOrphan),
			SectionMaxRows:    int64(row.SectionMaxRows),
			ReferenceVarOI:    int64(row.RefVar),
			AutoSized:         int64(row.AutoSized),
			RepeatVarCount:    int64(row.RepeatVarCount),
			SerpentineCells:   int64(row.SerpentineCells),
			SectionUse:        int64(row.SectionUse),
			SectionName:       row.SectionName,
			SectionRefVarOI:   int64(row.SectionRefVar),
			PageBegin:         int64(row.PageBegin),
			SpecialRowProps:   int64(row.SpecialRowProps),
			HasComponentRule:  row.HasRule,
			ComponentRuleOI:   int64(row.RuleOI),
			ComponentRuleName: tableComponentRuleName(row.Rule),
			Grouped:           int64(row.Grouped),
			GroupedRowMode:    int64(row.GroupedRowMode),
			Level:             int64(row.Level),
			IncludeLevel:      int64(row.IncludeLevel),
			RepeatHeaders:     int64(row.RepeatHeaders),
			IncludeHigher:     int64(row.IncludeHigher),
			ColumnFlow:        int64(row.ColumnFlow),
			FixedSize:         int64(row.FixedSize),
			Filter:            row.Filter,
			LegendBox:         int64(row.LegendBox),
			DividedRepeatRows: int64(row.DividedRepeatRows),
			Overlap:           int64(row.Overlap),
		})
	}

	table.Cells = ReportedDecoded(make([]DecodedContentTableCell, 0, len(read.Cells)))
	var colors []DecodedContentConditionalColors
	var variableUses []DecodedContentVariableUse
	var basicLinks []DecodedContentBasicLink
	var variableLinks []DecodedContentVariableLink
	var internalLinks []DecodedContentInternalLink
	colorOrdinal := int64(0)
	seenVariable := map[int64]bool{}
	bodyReason := ""
	tableReason := ""

	for streamIndex := range read.Cells {
		source := &read.Cells[streamIndex]
		cell, uses, links, dynamicLinks, anchors, cellBodyReason, reason := sequentialTableCell(source, read.Columns, read.Rows)
		if reason != "" {
			return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table cell %d: %s", streamIndex+1, reason)
		}
		if cellBodyReason != "" && bodyReason == "" {
			bodyReason = fmt.Sprintf("table cell %d: %s", streamIndex+1, cellBodyReason)
			table.BodyStatus = "unknown"
			table.BodyReason = bodyReason
		}
		if cell.GeometryReason != "" && tableReason == "" {
			tableReason = fmt.Sprintf("table cell %d: %s", streamIndex+1, cell.GeometryReason)
		}
		cell.StreamOrdinal = int64(streamIndex + 1)
		if scheme := source.Content.Accessibility.Scheme; scheme != nil {
			colorOrdinal++
			decoded, reason := sequentialConditionalColors(scheme, colorOrdinal)
			if reason != "" {
				return nil, nil, nil, nil, nil, nil, fmt.Sprintf("table cell %d conditional colors: %s", streamIndex+1, reason)
			}
			colors = append(colors, decoded)
			cell.ConditionalColorsOrdinal = colorOrdinal
		}
		for _, use := range uses {
			if !seenVariable[use.VariableOI] {
				seenVariable[use.VariableOI] = true
				variableUses = append(variableUses, use)
			}
		}
		basicLinks = append(basicLinks, links...)
		variableLinks = append(variableLinks, dynamicLinks...)
		internalLinks = append(internalLinks, anchors...)
		*table.Cells.Value = append(*table.Cells.Value, cell)
	}
	if tableReason != "" {
		cells := reportedSlice(table.Cells)
		table.Cells = reportedPointerState(&cells, "unknown", tableReason)
	}
	if tableReason == "" {
		tableReason = bodyReason
	}
	return table, colors, variableUses, basicLinks, variableLinks, internalLinks, tableReason
}

func tableComponentRuleName(rule *payload.ComponentRule) string {
	if rule == nil {
		return ""
	}
	return rule.Name
}

func sequentialTableSettings(read *payload.TableRecord) (*DecodedContentTableSettings, string) {
	legendColor, ok := decodedTableBackground(read.LegendColor)
	if !ok {
		return nil, "the table legend colour is not recognized"
	}
	unicodeScript, unicodeDigits := likelyTableUnicode(read.Cells)
	settings := &DecodedContentTableSettings{
		TitlePosition: int64(read.TitlePos), TitleHeight: int64(read.TitleHeight),
		AlternateFill: int64(read.AlternateFill), RemoveEmptyRows: int64(read.RemoveEmptyRows),
		SortVariableOI: int64(read.SortVar), SortVariableIndex: int64(read.SortVarIndex),
		FrameStyle: int64(read.FrameStyle), FrameStyleExtent: int64(read.FrameStyleExtent),
		UnicodeScript: unicodeScript, UnicodeDigits: unicodeDigits,
		EnableLegendBoxes: int64(read.EnableLegendBoxes),
		LegendBoxPosition: int64(read.LegendBoxPos), LegendBoxPositionY: int64(read.LegendBoxPosY),
		LegendBoxSize: int64(read.LegendBoxSize), LegendFrameStyle: int64(read.LegendFrameStyle),
		LegendColor:        legendColor,
		KeepGroupsTogether: int64(read.KeepGroupsTogether), TableType: int64(read.TableType),
		EnableDataSections:  int64(read.EnableDataSections),
		BreakFlowHorizontal: int64(read.HorizontalFlowBreak), AutoFitWidth: int64(read.AutoFitWidth),
		AutoWidth: int64(read.AutoWidth), TableBreakDelta: int64(read.TableBreakDelta),
		UsesSystemTableColumn:           int64(read.SystemTableColumn),
		IgnoreOrphansWithSerpentineRows: int64(read.IgnoreOrphansWithSerpentineRows),
		RTFTable:                        int64(read.RTFTable),
	}
	for _, total := range read.PageTotals {
		settings.PageTotals = append(settings.PageTotals, DecodedContentTablePageTotal{
			Type: int64(total.Type), VariableOI: int64(total.VariableOI),
			BasisVariableOI:   int64(total.BasisVariableOI),
			CalculationMethod: int64(total.CalculationMethod),
		})
	}
	return settings, ""
}

// likelyTableUnicode scans the stored cells in order and takes the first
// non-default script and digit selector independently, leaving each at zero
// when no cell overrides it.
func likelyTableUnicode(cells []payload.TableCell) (int64, int64) {
	var script, digits int64
	for index := range cells {
		content := cells[index].Content
		if content == nil {
			continue
		}
		if script == 0 && content.UnicodeScript != 0 {
			script = int64(content.UnicodeScript)
		}
		if digits == 0 && content.UnicodeDigits != 0 {
			digits = int64(content.UnicodeDigits)
		}
		if script != 0 && digits != 0 {
			break
		}
	}
	return script, digits
}

func sequentialTableBorder(style int32, color payload.Color, width int32) (DecodedContentTableBorder, string) {
	decoded, ok := decodedTableBackground(color)
	if !ok {
		return DecodedContentTableBorder{}, "the border colour is not recognized"
	}
	return DecodedContentTableBorder{
		Style: int64(style), Color: decoded, Width: int64(width), Unit: textLayoutUnit,
	}, ""
}

func sequentialTableCell(
	read *payload.TableCell,
	columns []payload.TableColumn,
	rows []payload.TableRow,
) (
	DecodedContentTableCell,
	[]DecodedContentVariableUse,
	[]DecodedContentBasicLink,
	[]DecodedContentVariableLink,
	[]DecodedContentInternalLink,
	string,
	string,
) {
	if read.Content == nil {
		return DecodedContentTableCell{}, nil, nil, nil, nil, "", "the cell has no text body"
	}
	column := int(read.Column)
	row := int(read.Row)

	columnSpan := int(read.ColumnSpan)
	if columnSpan <= 0 {
		columnSpan = 1
	}
	// The first stored horizontal margin is the DXF left margin and the second
	// is the right margin, at every design resolution. The payload reader's
	// fields carry them in the opposite order, so they are swapped here.
	marginRight, marginLeft := read.Content.MarginLeft, read.Content.MarginRight
	text := newSequentialText(read.Content)
	requiredReason := text.requiredBodyReason()
	geometryReason := ""
	rowSpan := 0
	switch {
	case column < 0 || column >= len(columns) || row < 0 || row >= len(rows):
		geometryReason = "the stored position is outside the table grid"
	case column+columnSpan > len(columns):
		geometryReason = "the stored column span is outside the table grid"
	default:
		// The row span is 1 + (the cell overlap flag != 0). The serialized cell flag,
		// not the text-box height, owns the public row span.
		rowSpan = 1
		if read.Overlap != 0 {
			rowSpan = 2
		}
	}
	border := &DecodedContentTableCellBorder{
		FrameStyle: int64(read.FrameStyle),
		LineType:   int64(read.LineType),
		Width:      int64(read.LineWeight),
		Unit:       textLayoutUnit,
	}
	if read.FrameSidePresent != [4]bool{} {
		border.SideWidths = &DecodedContentTableCellBorderSideWidths{
			Left: int64(read.FrameSideWeights[0]), Right: int64(read.FrameSideWeights[1]),
			Top: int64(read.FrameSideWeights[2]), Bottom: int64(read.FrameSideWeights[3]),
		}
	}
	if read.FrameStyle != 0 {
		color, ok := decodedTableBackground(read.FrameColor)
		if !ok {
			return DecodedContentTableCell{}, nil, nil, nil, nil, "", "the cell border colour is not recognized"
		}
		border.Color = &color
	}
	cell := DecodedContentTableCell{
		Column:                int64(column + 1),
		Row:                   int64(row + 1),
		ColumnSpan:            int64(columnSpan),
		RowSpan:               int64(rowSpan),
		Width:                 int64(read.Content.Width),
		Height:                int64(read.Content.Height),
		MarginTop:             int64(read.Content.MarginTop),
		MarginRight:           int64(marginRight),
		MarginBottom:          int64(read.Content.MarginBottom),
		MarginLeft:            int64(marginLeft),
		Unit:                  textLayoutUnit,
		BodyStatus:            "decoded",
		Border:                ReportedDecoded(*border),
		Accessibility:         decodedAccessibility(read.MetadataRecord),
		VerticalJustification: int64(read.Content.Accessibility.Word2),
	}
	if read.CellWidthPresent {
		cell.CellWidth = ReportedDecoded(int64(read.CellWidth))
	} else {
		cell.CellWidth = ReportedUnknown[int64]("the serialized table cell's cell-width member is not present for this base version")
	}
	if read.ColumnStartPresent {
		cell.ColumnStart = ReportedDecoded(int64(read.ColumnStart))
	} else {
		cell.ColumnStart = ReportedUnknown[int64]("the serialized table cell's column-start member is not present for this class version")
	}
	if read.CurrentVariableIndexPresent {
		cell.CurrentVariableIndex = ReportedDecoded(int64(read.CurrentVariableIndex))
	} else {
		cell.CurrentVariableIndex = ReportedUnknown[int64]("the serialized table cell's current-variable-index member is not present for this class version")
	}
	if read.Content.Accessibility.HasWord2 {
		cell.VerticalJustificationStatus = "decoded"
	} else {
		cell.VerticalJustificationStatus = "unknown"
	}
	cell.BodyStatus, cell.BodyReason = decodedStatus(requiredReason)
	if requiredReason == "" {
		cell.BodyRuns = text.runs
		if text.blocksReason == "" {
			cell.Blocks = ReportedDecoded(text.blocks)
		} else {
			cell.Blocks = ReportedUnknown[[]DecodedContentTextBlock](text.blocksReason)
		}
	} else {
		cell.Blocks = ReportedUnknown[[]DecodedContentTextBlock](requiredReason)
	}
	cell.GeometryStatus, cell.GeometryReason = decodedStatus(geometryReason)
	if color, ok := decodedTableBackground(read.Content.FillColor); ok {
		cell.BackgroundColor = ReportedDecoded(color)
	} else {
		cell.BackgroundColor = ReportedUnknown[DecodedContentColor]("the cell background colour selector is not recognized")
	}
	if requiredReason == "" {
		cell.BasicLinks = ReportedDecoded(append([]DecodedContentBasicLink(nil), text.links...))
		cell.VariableLinks = ReportedDecoded(append([]DecodedContentVariableLink(nil), text.variableLinks...))
		cell.ColumnBreaks = ReportedDecoded(append([]DecodedContentColumnBreak(nil), text.breaks...))
	} else {
		cell.BasicLinks = ReportedUnknown[[]DecodedContentBasicLink](requiredReason)
		cell.VariableLinks = ReportedUnknown[[]DecodedContentVariableLink](requiredReason)
		cell.ColumnBreaks = ReportedUnknown[[]DecodedContentColumnBreak](requiredReason)
	}
	if requiredReason != "" || len(text.internalLinks) != 0 {
		if requiredReason == "" {
			cell.InternalLinks = ReportedDecoded(append([]DecodedContentInternalLink(nil), text.internalLinks...))
		} else {
			cell.InternalLinks = ReportedUnknown[[]DecodedContentInternalLink](requiredReason)
		}
	}
	if requiredReason == "" {
		cell.BodyRuns = append([]DecodedContentTextRun(nil), text.runs...)
	}
	cell.EmbeddedObjects, cell.EmbeddedObjectStatus, cell.EmbeddedObjectReason =
		embeddedObjectsFromSlots(read.Content.Accessibility.Slots)

	var uses []DecodedContentVariableUse
	if requiredReason == "" {
		uses = append([]DecodedContentVariableUse(nil), text.uses...)
		attachTableVariableUseLive(uses, read.Content.Accessibility)
	}
	return cell, uses, text.links, text.variableLinks, text.internalLinks, requiredReason, ""
}

func decodedTableBackground(c payload.Color) (DecodedContentColor, bool) {
	if color, ok := decodedColor(c); ok {
		return color, true
	}
	// Color model 1 is CMYK. A cell publishes the same packed fallback as
	// rgb-icc(7,0,0,cmyk,...), so the stable color contract can preserve the complete
	// 24-bit fallback while Kind retains the ICC/CMYK model. Values outside that
	// packed width fail closed.
	if c.Selector != 1 || c.Value > 0x00ffffff {
		return DecodedContentColor{}, false
	}
	return DecodedContentColor{Kind: "rgb-icc-cmyk", RGB: &DecodedContentRGB{
		Red: int64(c.Red()), Green: int64(c.Green()), Blue: int64(c.Blue()),
	}}, true
}

func sequentialConditionalColors(
	read *payload.ColorScheme,
	ordinal int64,
) (DecodedContentConditionalColors, string) {
	if read.Flag <= 0 {
		return DecodedContentConditionalColors{}, "the condition variable identifier is absent"
	}
	background, ok := decodedColor(read.Fore)
	if !ok {
		return DecodedContentConditionalColors{}, "the default background colour is not recognized"
	}
	foreground, ok := decodedColor(read.Back)
	if !ok {
		return DecodedContentConditionalColors{}, "the default foreground colour is not recognized"
	}
	out := DecodedContentConditionalColors{
		Ordinal:             ordinal,
		ConditionVariableOI: int64(read.Flag),
		DefaultBackground:   background,
		DefaultForeground:   foreground,
		Conditions:          make([]DecodedContentConditionalColor, 0, len(read.Entries)),
	}
	for _, entry := range read.Entries {
		conditionType, ok := map[int32]string{1: "equal", 2: "not-equal"}[entry.Word]
		if !ok {
			return DecodedContentConditionalColors{}, fmt.Sprintf("condition comparator %d is not recognized", entry.Word)
		}
		background, ok := decodedColor(entry.Fore)
		if !ok {
			return DecodedContentConditionalColors{}, "a condition background colour is not recognized"
		}
		foreground, ok := decodedColor(entry.Back)
		if !ok {
			return DecodedContentConditionalColors{}, "a condition foreground colour is not recognized"
		}
		out.Conditions = append(out.Conditions, DecodedContentConditionalColor{
			ConditionType:  conditionType,
			ConditionValue: entry.Name,
			Background:     background,
			Foreground:     foreground,
		})
	}
	return out, ""
}

func attachTableVariableUseLive(uses []DecodedContentVariableUse, accessibility payload.TextAccessibility) {
	if len(uses) == 0 {
		return
	}
	props := make([]*payload.LiveControlProperties, 0, len(accessibility.LiveControlProperties)+len(accessibility.Notes))
	for index := range accessibility.LiveControlProperties {
		props = append(props, &accessibility.LiveControlProperties[index])
	}
	for index := range accessibility.Notes {
		if accessibility.Notes[index].Props != nil {
			props = append(props, accessibility.Notes[index].Props)
		}
	}
	byOI := make(map[int64]*DecodedContentLive, len(props))
	for _, props := range props {
		live := controlLive(props)
		if live == nil || live.ContentVariableOI == nil || *live.ContentVariableOI == 0 {
			continue
		}
		byOI[*live.ContentVariableOI] = live
	}
	for index := range uses {
		if live := byOI[uses[index].VariableOI]; live != nil {
			uses[index].Live = reportedPointerState(live, live.ConfigurationStatus, live.ConfigurationReason)
		}
	}
}
