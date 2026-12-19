package payload

func readDeclaredTableRecordWithCellReader(c *Cursor, baseVersion int32, readCell func(*Cursor) TableCell) TableRecord {
	cells := make([]TableCell, 0)
	reader := codecListItemReader(func(in codecListRequest) (codecValue, bool) {
		if in.scope != "" || in.field.name != "Cells" {
			return in.item, false
		}
		cells = append(cells, readCell(in.c))
		return in.item, true
	})
	table, _ := readDeclaredTableRecord(c, baseVersion, reader)
	table.Cells = cells
	return table
}

func projectTableRecord(value codecValue, baseVersion int32) TableRecord {
	table := TableRecord{
		Version:     value.version,
		ColumnCount: value.u32("ColumnCount"), RowCount: value.u32("RowCount"), CellCount: value.u32("CellCount"),
		TitlePos: value.u32("TitlePos"), TitleHeight: value.u32("TitleHeight"),
		AlternateFill: value.u32("AlternateFill"), RemoveEmptyRows: value.u32("RemoveEmptyRows"),
		SortVar: value.u32("SortVar"), SortVarIndex: value.u32("SortVarIndex"),
		FrameStyle:        value.u32("FrameStyle"),
		EnableLegendBoxes: value.u32("EnableLegendBoxes"), LegendBoxPos: value.u32("LegendBoxPos"),
		LegendBoxPosY: value.u32("LegendBoxPosY"), LegendBoxSize: value.u32("LegendBoxSize"),
		LegendFrameStyle: value.u32("LegendFrameStyle"), LegendColor: colorMember(&value, "LegendColor"),
		KeepGroupsTogether: value.u32("KeepGroupsTogether"), TableType: value.u32("TableType"),
		EnableDataSections:  value.u32("EnableDataSections"),
		HorizontalFlowBreak: value.u32("HorizontalFlowBreak"), AutoFitWidth: value.u32("AutoFitWidth"),
		AutoWidth: value.u32("AutoWidth"), TableBreakDelta: value.u32("TableBreakDelta"),
		SystemTableColumn: value.u32("SystemTableColumn"), FrameStyleExtent: value.u32("FrameStyleExtent"),
		End: value.end,
	}
	cells := value.list("Cells")
	table.Cells = make([]TableCell, 0, len(cells))
	for _, item := range cells {
		if cell := item.field("value"); cell != nil {
			table.Cells = append(table.Cells, projectTableCell(*cell, baseVersion))
		}
	}
	columns := value.list("Columns")
	table.Columns = make([]TableColumn, 0, len(columns))
	for _, item := range columns {
		if column := item.field("value"); column != nil {
			table.Columns = append(table.Columns, projectTableColumn(*column))
		}
	}
	rows := value.list("Rows")
	table.Rows = make([]TableRow, 0, len(rows))
	for _, item := range rows {
		if row := item.field("value"); row != nil {
			table.Rows = append(table.Rows, projectTableRow(*row))
		}
	}
	pageTotals := value.list("PageTotals")
	if value.field("PageTotalCount") != nil {
		table.PageTotals = make([]TablePageTotal, 0, len(pageTotals))
	}
	for _, item := range pageTotals {
		total := TablePageTotal{}
		if field := item.field("Type"); field != nil {
			total.Type = int32(field.word)
		}
		if field := item.field("VariableOI"); field != nil {
			total.VariableOI = int32(field.word)
		}
		if field := item.field("BasisVariableOI"); field != nil {
			total.BasisVariableOI = int32(field.word)
		}
		if field := item.field("CalculationMethod"); field != nil {
			total.CalculationMethod = int32(field.word)
		}
		table.PageTotals = append(table.PageTotals, total)
	}
	if block := value.field("ReservedBlock103"); block != nil {
		table.Block103[0] = block.u32("ReservedBlock103First")
		table.Block103[1] = block.u32("ReservedBlock103Second")
	}
	if block := value.field("IgnoreOrphansWithSerpentineRowsBlock"); block != nil {
		table.IgnoreOrphansWithSerpentineRows = block.u32("IgnoreOrphansWithSerpentineRows")
	}
	if block := value.field("RTFTableBlock"); block != nil {
		table.RTFTable = block.u32("RTFTable")
	}
	return table
}
