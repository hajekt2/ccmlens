package payload

func tableParentBefore(version int32) codecCondition {
	return pvGate("$textVersion", -1<<31, int64(version)-1)
}

var tableCellFrameDirect = []codecCondition{
	pvGate("$textVersion", -1<<31, int64(tableCellFrameNewFrom)-1),
	pvExcept("FrameSelector", 0),
}
var tableCellFrameCurrent = []codecCondition{
	pvGate("$textVersion", int64(tableCellFrameNewFrom), int64(tableCellFrameBefore)-1),
	pvGate("FrameSelector", 1, 7),
}

func tableCellFrameField(name string, kind codecKind, class *codecClass, conditions []codecCondition) codecField {
	field := codecField{name: name, kind: kind, conditions: conditions}
	if class != nil {
		field.class = class
	}
	return field
}

var tableCellDerivedCodec = codecClass{base: TableCellBase, versions: TableCellVersions, optionalVersion: true, optionalVersionBelow: tableCellVerBelow, fields: []codecField{
	pvScalar("Column"), pvScalar("Row"),
	pvText("CellRule", tableParentBefore(tableCellRuleBefore)),
	pvScalar("FrameSelector", tableParentBefore(tableCellFrameBefore)),
	tableCellFrameField("LineType", codecU32, nil, tableCellFrameCurrent),
	tableCellFrameField("FrameColor", codecChild, &paraColorCodec, tableCellFrameCurrent),
	tableCellFrameField("LineWeight", codecU32, nil, tableCellFrameCurrent),
	tableCellFrameField("LineType", codecU32, nil, tableCellFrameDirect),
	tableCellFrameField("FrameColor", codecChild, &paraColorCodec, tableCellFrameDirect),
	tableCellFrameField("LineWeight", codecU32, nil, tableCellFrameDirect),
	pvScalar("ColumnSpan", tableParentBefore(tableCellColumnSpanBefore)),
	pvScalar("Overlap", tableParentBefore(tableCellOverlapBefore)),
	pvScalar("CellWidth", tableParentBefore(tableCellWidthBefore)),
	pvScalar("ComposeTime", tableParentBefore(tableCellComposeTimeBefore)),
	pvScalar("CellTotalVarUse", tableParentBefore(tableCellTotalVarUseBefore)),
	pvScalar("CellSplit", tableParentBefore(tableCellSplitBefore)),
	pvScalar("CellOverlapHeaderPosition", tableParentBefore(tableCellOverlapHeaderPositionBefore)),
	pvScalar("AutoJoinEqualOI", tableParentBefore(tableCellAutoJoinEqualOIBefore)),
	pvBlock("FrameShape", 102, SizeVariable, codecField{name: "value", kind: codecChild, class: &frameShapeCodec}),
	pvBlock("CurrentVarIndexBlock", 103, 4, pvScalar("CurrentVariableIndex")),
	pvBlock("TagMetadataBlock", 104, SizeVariable, codecField{name: "value", kind: codecChild, class: &paraMetadataRecordCodec}),
	pvBlock("ColumnStartBlock", 105, 4, pvScalar("ColumnStart")),
}}

var tableCellCodec = codecClass{base: DrawingObjectBase, versions: DrawingObjectVersions, plainDerived: true, fields: []codecField{
	{name: "Content", kind: codecChild, class: &textRecordCodec},
	{name: "Derived", kind: codecChild, class: &tableCellDerivedCodec},
}}

var tableColumnCodec = codecClass{base: TableColumnBase, versions: TableColumnVersions, optionalVersion: true, optionalVersionBelow: tableColumnVerBelow, fields: []codecField{
	pvScalar("Width"), pvScalar("LineLeft"), pvScalar("LineRight"),
	{name: "LeftColor", kind: codecChild, class: &paraColorCodec},
	{name: "RightColor", kind: codecChild, class: &paraColorCodec},
	pvScalar("WeightLeft"), pvScalar("WeightRight"),
	pvScalar("RulePresent", tableParentBefore(tableColumnRuleBefore)),
	{name: "Rule", kind: codecChild, class: &textRuleCodec, conditions: []codecCondition{tableParentBefore(tableColumnRuleBefore), pvExcept("RulePresent", 0)}},
	{name: "RuleOI", kind: codecU32, inWords: true, conditions: []codecCondition{tableParentBefore(tableColumnRuleBefore)}},
	pvScalar("AutoWidth", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("MaxAutoWidth", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("MinAutoWidth", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("AutoColumnType", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("RepeatMethod", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("RepeatCount", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("RepeatVar", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("PageBegin", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("OrphanColumns", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("BreakVar", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("Grouped", tableParentBefore(tableColumnAutoBefore)),
	pvScalar("GroupedColumnMode", tableParentBefore(tableColumnAutoBefore)),
	// The class's version -103 carries a four-byte block -102 before its
	// editable-properties block; its meaning is not established.
	pvBlock("ReservedBlock102", 102, 4, pvScalar("ReservedBlock102Word")),
	pvBlock("EditableBlock", 103, SizeVariable,
		pvScalar("EditablePresent"),
		codecField{name: "Editable", kind: codecChild, class: &textEditableCodec, conditions: []codecCondition{pvExcept("EditablePresent", 0)}},
	),
}}

var tableRowCodec = codecClass{base: TableRowBase, versions: TableRowVersions, optionalVersion: true, optionalVersionBelow: tableRowVerBelow, fields: []codecField{
	pvScalar("Height"), pvScalar("LineAbove"), pvScalar("LineBelow"),
	{name: "AboveColor", kind: codecChild, class: &paraColorCodec},
	{name: "BelowColor", kind: codecChild, class: &paraColorCodec},
	pvScalar("WeightAbove"), pvScalar("WeightBelow"), pvScalar("Joined"),
	pvScalar("RowSplit", tableParentBefore(tableRowRowSplitBefore)),
	pvScalar("SizedCells", tableParentBefore(tableRowSizedCellsBefore)),
	pvScalar("RowType"),
	pvScalar("RepeatCount", pvExcept("RowType", 0)),
	pvScalar("Process", pvExcept("RowType", 0)),
	pvScalar("SectionBegin", pvExcept("RowType", 0)),
	pvScalar("SectionOrphan", pvExcept("RowType", 0)),
	pvScalar("SectionMaxRows", pvExcept("RowType", 0), tableParentBefore(tableRowSectionMaxBefore)),
	pvScalar("RefVar", pvExcept("RowType", 0)),
	pvScalar("AutoSized"),
	pvScalar("RepeatVarCount", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSerpentineBefore)),
	pvScalar("SerpentineCells", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSerpentineBefore)),
	pvScalar("SectionUse", tableParentBefore(tableRowRepeatVarBefore)),
	pvText("SectionName", tableParentBefore(tableRowRepeatVarBefore)),
	pvScalar("SectionRefVar", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore)),
	pvScalar("PageBegin", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore)),
	pvScalar("SpecialRowProps", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore)),
	pvScalar("RulePresent", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowRuleFlagBefore)),
	{name: "Rule", kind: codecChild, class: &textRuleCodec, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowRuleFlagBefore), pvExcept("RulePresent", 0)}},
	{name: "RuleOIFirst", kind: codecU32, inWords: true, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore)}},
	{name: "RuleOI", kind: codecU32, inWords: true, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore)}},
	pvScalar("Grouped", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowGroupedBefore)),
	pvScalar("Level", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowGroupedBefore), tableParentBefore(tableRowLevelBefore), pvExcept("RowType", 0), pvExcept("SectionBegin", 0)),
	pvScalar("RepeatHeaders", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowGroupedBefore), tableParentBefore(tableRowLevelBefore), pvExcept("RowType", 0), pvExcept("SectionBegin", 0)),
	pvScalar("IncludeHigher", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowGroupedBefore), tableParentBefore(tableRowLevelBefore), pvExcept("RowType", 0), pvExcept("SectionBegin", 0)),
	{name: "IncludeLevel", kind: codecU32, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowGroupedBefore), tableParentBefore(tableRowLevelBefore), pvExcept("RowType", 0), pvExcept("SectionBegin", 0)}},
	pvScalar("ColumnFlow", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore)),
	pvScalar("FixedSize", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeGate)),
	pvScalar("GroupedRowMode", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore)),
	pvText("Filter", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore), tableParentBefore(tableRowFilterBefore)),
	pvScalar("LegendBox", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore), tableParentBefore(tableRowFilterBefore), tableParentBefore(tableRowLegendBoxBefore)),
	{name: "LegendStyleColor", kind: codecChild, class: &paraColorCodec, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore), tableParentBefore(tableRowFilterBefore), tableParentBefore(tableRowLegendBoxBefore)}},
	{name: "LegacyLegendStyleWord", kind: codecU32, inWords: true, conditions: []codecCondition{tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore), tableParentBefore(tableRowFilterBefore), tableParentBefore(tableRowLegendBoxBefore), tableParentBefore(tableRowLegStyleBefore)}},
	pvScalar("Overlap", tableParentBefore(tableRowRepeatVarBefore), tableParentBefore(tableRowSectionNmBefore), tableParentBefore(tableRowPageBeginBefore), tableParentBefore(tableRowSpecialBefore), tableParentBefore(tableRowRuleBefore), tableParentBefore(tableRowColumnFlowBefore), tableParentBefore(tableRowFixedSizeBefore), tableParentBefore(tableRowFilterBefore), tableParentBefore(tableRowLegendBoxBefore), tableParentBefore(tableRowOverlapBefore)),
	pvBlock("InclusionObjects", 102, SizeVariable,
		pvScalar("InclusionCount"),
		codecField{name: "Inclusions", kind: codecList, count: "InclusionCount", minBytes: 4, fields: []codecField{
			pvScalar("present"),
			{name: "object", kind: codecChild, class: &drawingObjectBaseCodec, conditions: []codecCondition{pvExcept("present", 0)}},
		}},
	),
	pvBlock("SectionCollapsedBlock", 103, 4, pvScalar("SectionCollapsed")),
	pvBlock("RepeatVarIndexBlock", 104, 4, pvScalar("RepeatVarIndex")),
	pvBlock("ReservedBlock105", 105, 12, pvScalar("reserved1"), pvScalar("reserved2"), pvScalar("reserved3")),
	pvBlock("DividedRepeatRowsBlock", 106, 4, pvScalar("DividedRepeatRows")),
	pvBlock("ReservedBlock107", 107, 4, pvScalar("reserved")),
	pvBlock("InclusionIndexesBlock", 108, SizeVariable,
		pvScalar("IndexCount"),
		codecField{name: "Indexes", kind: codecList, count: "IndexCount", minBytes: 4, fields: []codecField{pvScalar("value")}},
	),
	pvBlock("EditableBlock", 109, SizeVariable,
		pvScalar("EditablePresent"),
		codecField{name: "Editable", kind: codecChild, class: &textEditableCodec, conditions: []codecCondition{pvExcept("EditablePresent", 0)}},
	),
}}
