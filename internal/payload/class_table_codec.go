package payload

func tableContext(baseVersion int32) ReadContext {
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	return context
}

func projectTableCell(value codecValue, baseVersion int32) TableCell {
	cell := TableCell{End: value.end}
	derived := value.field("Derived")
	if derived == nil {
		return cell
	}
	cell.Version = derived.version
	content := value.field("Content")
	if content != nil {
		text := projectTextRecord(content)
		cell.Content = &text
	}
	cell.Start = derived.start
	cell.ColumnOffset = cell.Start
	if derived.version != Version(TableCellBase) {
		cell.ColumnOffset += 4
	}
	cell.Column, cell.Row = derived.u32("Column"), derived.u32("Row")
	if row := derived.field("Row"); row != nil {
		cell.RowOffset = row.start
	}
	cell.CellRule = derived.textAt("CellRule")
	cell.FrameSelector = derived.u32("FrameSelector")
	cell.FrameStyle = cell.FrameSelector
	if baseVersion >= tableCellFrameNewFrom && baseVersion < tableCellFrameBefore {
		cell.FrameStyle = tableCellFrameStyle(cell.FrameSelector)
	}
	if cell.FrameStyle != 0 {
		cell.LineType = derived.u32("LineType")
		cell.FrameColor = colorMember(derived, "FrameColor")
		if weight := derived.field("LineWeight"); weight != nil {
			cell.LineWeightOffset = weight.start
			cell.LineWeight = int32(weight.word)
		}
	}
	for name, target := range map[string]*int32{
		"ColumnSpan": &cell.ColumnSpan, "Overlap": &cell.Overlap, "CellWidth": &cell.CellWidth,
		"ComposeTime": &cell.ComposeTime, "CellTotalVarUse": &cell.CellTotalVarUse, "CellSplit": &cell.CellSplit,
		"CellOverlapHeaderPosition": &cell.CellOverlapHeaderPosition, "AutoJoinEqualOI": &cell.AutoJoinEqualOI,
	} {
		*target = derived.u32(name)
	}
	if field := derived.field("ColumnSpan"); field != nil {
		cell.ColumnSpanOffset = field.start
	}
	if field := derived.field("CellWidth"); field != nil {
		cell.CellWidthOffset, cell.CellWidthPresent = field.start, true
	}
	if block := derived.field("FrameShape"); block != nil {
		if shapeValue := tableCellShapeValue(derived); shapeValue != nil {
			projection := frameShapeProjection{}
			observeStoredValues(*shapeValue, frameShapeCodec.fields, "", projection.observe)
			shape := projection.result(*shapeValue, nil)
			cell.FrameShape = &shape
			cell.FrameShapeOffset = shapeValue.start
			if weights, present, consistent := shape.SideLineWeights(); consistent {
				cell.FrameSideWeights, cell.FrameSidePresent = weights, present
			}
		}
	}
	if block := derived.field("CurrentVarIndexBlock"); block != nil {
		if field := block.field("CurrentVariableIndex"); field != nil {
			cell.CurrentVariableIndex, cell.CurrentVariableIndexOffset, cell.CurrentVariableIndexPresent = int32(field.word), field.start, true
		}
	}
	if block := derived.field("TagMetadataBlock"); block != nil {
		if meta := block.field("value"); meta != nil {
			projected := projectMetadataRecord(meta)
			cell.MetadataRecord, cell.MetadataRecordOffset = &projected, meta.start
		}
	}
	if block := derived.field("ColumnStartBlock"); block != nil {
		if field := block.field("ColumnStart"); field != nil {
			cell.ColumnStart, cell.ColumnStartOffset, cell.ColumnStartPresent = int32(field.word), field.start, true
		}
	}
	return cell
}

func tableCellShapeValue(derived *codecValue) *codecValue {
	if derived == nil {
		return nil
	}
	block := derived.field("FrameShape")
	if block == nil {
		return nil
	}
	return block.field("value")
}

func projectTableColumn(value codecValue) TableColumn {
	column := TableColumn{Version: value.version}
	for name, target := range map[string]*int32{
		"Width": &column.Width, "LineLeft": &column.LineLeft, "LineRight": &column.LineRight,
		"WeightLeft": &column.WeightLeft, "WeightRight": &column.WeightRight,
		"RuleOI": &column.RuleOI, "AutoWidth": &column.AutoWidth, "MaxAutoWidth": &column.MaxAutoWidth,
		"MinAutoWidth": &column.MinAutoWidth, "AutoColumnType": &column.AutoColumnType, "RepeatMethod": &column.RepeatMethod,
		"RepeatCount": &column.RepeatCount, "RepeatVar": &column.RepeatVar, "PageBegin": &column.PageBegin,
		"OrphanColumns": &column.OrphanColumns, "BreakVar": &column.BreakVar, "Grouped": &column.Grouped,
		"GroupedColumnMode": &column.GroupedColumnMode,
	} {
		*target = value.u32(name)
	}
	column.LeftColor, column.RightColor = colorMember(&value, "LeftColor"), colorMember(&value, "RightColor")
	if field := value.field("Rule"); field != nil {
		column.HasRule = true
		rule := projectTextRule(field)
		column.Rule = &rule
	}
	column.Words = projectWords(&value, tableColumnCodec.fields)
	return column
}

func projectTableRow(value codecValue) TableRow {
	row := TableRow{Version: value.version, RepeatCount: 1, SectionOrphan: 1, RepeatVarCount: 1, SerpentineCells: 1, IncludeLevel: 1, DividedRepeatRows: 4}
	for name, target := range map[string]*int32{
		"Height": &row.Height, "LineAbove": &row.LineAbove, "LineBelow": &row.LineBelow,
		"WeightAbove": &row.WeightAbove, "WeightBelow": &row.WeightBelow, "Joined": &row.Joined,
		"RowSplit": &row.RowSplit, "SizedCells": &row.SizedCells, "RowType": &row.RowType, "RepeatCount": &row.RepeatCount,
		"Process": &row.Process, "SectionBegin": &row.SectionBegin, "SectionOrphan": &row.SectionOrphan,
		"SectionMaxRows": &row.SectionMaxRows, "RefVar": &row.RefVar, "AutoSized": &row.AutoSized,
		"RepeatVarCount": &row.RepeatVarCount, "SerpentineCells": &row.SerpentineCells, "SectionUse": &row.SectionUse,
		"SectionRefVar": &row.SectionRefVar, "PageBegin": &row.PageBegin, "SpecialRowProps": &row.SpecialRowProps,
		"RuleOI": &row.RuleOI, "Grouped": &row.Grouped, "Level": &row.Level, "RepeatHeaders": &row.RepeatHeaders,
		"IncludeHigher": &row.IncludeHigher, "IncludeLevel": &row.IncludeLevel, "ColumnFlow": &row.ColumnFlow,
		"FixedSize": &row.FixedSize, "GroupedRowMode": &row.GroupedRowMode, "LegendBox": &row.LegendBox,
		"Overlap": &row.Overlap,
	} {
		if field := value.field(name); field != nil {
			*target = int32(field.word)
		}
	}
	row.AboveColor, row.BelowColor = colorMember(&value, "AboveColor"), colorMember(&value, "BelowColor")
	row.SectionName, row.Filter = value.textAt("SectionName"), value.textAt("Filter")
	row.LegendStyleColor = colorMember(&value, "LegendStyleColor")
	row.Words = projectWords(&value, tableRowCodec.fields)
	if rule := value.field("Rule"); rule != nil {
		row.HasRule = true
		projected := projectTextRule(rule)
		row.Rule = &projected
	}
	if cellsSized := value.field("SizedCells"); cellsSized != nil {
		row.SizedCellsOffset = cellsSized.start
	}
	if block := value.field("DividedRepeatRowsBlock"); block != nil {
		if field := block.field("DividedRepeatRows"); field != nil {
			row.DividedRepeatRows, row.DividedRepeatRowsOffset = int32(field.word), field.start
		}
	}
	return row
}
