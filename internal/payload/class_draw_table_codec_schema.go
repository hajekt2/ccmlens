package payload

var tableRecordCodec = codecClass{
	base: TableRecordBase, versions: TableRecordVersions,
	optionalVersion: true, optionalVersionBelow: tableRecordVerBelow,
	fields: []codecField{
		{name: "ColumnCount", kind: codecU32, countBoundMinBytes: 4, countFailureStop: "a table's column count"},
		{name: "RowCount", kind: codecU32, countBoundMinBytes: 4, countFailureStop: "a table's row count"},
		pvScalar("TitlePos"), pvScalar("TitleHeight"),
		pvScalar("AlternateFill", tableParentBefore(tableRecordAlternateFillBefore)),
		pvScalar("RemoveEmptyRows", tableParentBefore(tableRecordRemoveEmptyRowsBefore)),
		pvScalar("CellCount"),
		{name: "Cells", kind: codecList, count: "CellCount", minBytes: 8, countFailureStop: "a table's cell count", failureStop: "a table cell", fields: []codecField{
			{name: "value", kind: codecChild, class: &tableCellCodec},
		}},
		{name: "Columns", kind: codecList, count: "ColumnCount", minBytes: 4, countFailureStop: "a table's column count", failureStop: "a table column", fields: []codecField{
			{name: "value", kind: codecChild, class: &tableColumnCodec},
		}},
		{name: "Rows", kind: codecList, count: "RowCount", minBytes: 4, countFailureStop: "a table's row count", failureStop: "a table row", fields: []codecField{
			{name: "value", kind: codecChild, class: &tableRowCodec},
		}},
		pvScalar("SortVar", tableParentBefore(tableRecordSortVarBefore)),
		pvScalar("SortVarIndex", tableParentBefore(tableRecordSortVarBefore)),
		pvScalar("FrameStyle", tableParentBefore(tableRecordFrameBefore)),
		pvScalar("EnableLegendBoxes", tableParentBefore(tableRecordLegendBefore)),
		pvScalar("LegendBoxPos", tableParentBefore(tableRecordLegendBefore)),
		pvScalar("LegendBoxPosY", tableParentBefore(tableRecordLegendBefore)),
		pvScalar("LegendBoxSize", tableParentBefore(tableRecordLegendBefore)),
		pvScalar("LegendFrameStyle", tableParentBefore(tableRecordLegendBefore)),
		{name: "LegendColor", kind: codecChild, class: &paraColorCodec},
		pvScalar("PageTotalCount", tableParentBefore(tableRecordSectionsBefore)),
		{name: "PageTotals", kind: codecList, count: "PageTotalCount", minBytes: 12, countFailureStop: "a table's page totals", failureStop: "a table page total",
			conditions: []codecCondition{tableParentBefore(tableRecordSectionsBefore)},
			fields: []codecField{
				pvScalar("Type", tableParentBefore(tableRecordSection4Before)),
				pvScalar("VariableOI"), pvScalar("BasisVariableOI"), pvScalar("CalculationMethod"),
			}},
		pvScalar("KeepGroupsTogether", tableParentBefore(tableRecordTypeBefore)),
		pvScalar("TableType", tableParentBefore(tableRecordTypeBefore)),
		pvScalar("EnableDataSections", tableParentBefore(tableRecordDataSecBefore)),
		pvScalar("HorizontalFlowBreak", tableParentBefore(tableRecordBreakBefore)),
		pvScalar("AutoFitWidth", tableParentBefore(tableRecordBreakBefore)),
		pvScalar("AutoWidth", tableParentBefore(tableRecordBreakBefore)),
		pvScalar("TableBreakDelta", tableParentBefore(tableRecordDeltaBefore)),
		pvScalar("SystemTableColumn", tableParentBefore(tableRecordSysColBefore)),
		pvScalar("FrameStyleExtent", tableParentBefore(tableRecordExtentBefore)),
		// A nested object may be stored after this word. The reader accepts only
		// the empty four-byte form and stops on any other.
		pvFailure(pvBlock("EmbeddedObjectBlock", 102, SizeVariable,
			codecField{
				name: "RawBlock102Word", kind: codecU32,
				allowed:     []int32{0},
				failureStop: boundaryTableRecordBlock102,
			},
		), boundaryTableRecordBlock102),
		pvBlock("ReservedBlock103", 103, 8, pvScalar("ReservedBlock103First"), pvScalar("ReservedBlock103Second")),
		pvBlock("IgnoreOrphansWithSerpentineRowsBlock", 104, 4, pvScalar("IgnoreOrphansWithSerpentineRows")),
		pvBlock("RTFTableBlock", 105, 4, pvScalar("RTFTable")),
		pvBlock("EmptyBlock106", 106, 0),
		pvBlock("EmptyBlock107", 107, 0),
		pvBlock("EmptyBlock108", 108, 0),
	},
}
