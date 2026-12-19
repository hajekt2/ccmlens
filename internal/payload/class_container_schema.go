package payload

func dcBefore(version int32) codecCondition {
	return pvGate("$textVersion", -1<<31, int64(version)-1)
}

var containedObjPropsCodec = codecClass{base: ContainedObjPropsBase, versions: ContainedObjPropsVersions, fields: []codecField{
	pvScalar("x"), pvScalar("y"),
	pvBlock("size", 102, SizeVariable, pvScalar("fixedWidth"), pvScalar("fixedHeight"), pvScalar("percentWidth"), pvScalar("percentHeight")),
	pvBlock("zIndex", 103, SizeVariable, pvScalar("zIndex"), pvScalar("hasZIndex")),
	pvBlock("widthBounds", 104, SizeVariable, pvScalar("hasMinWidth"), pvScalar("hasMaxWidth"), pvScalar("minWidth"), pvScalar("maxWidth")),
	pvBlock("variableReferences", 105, SizeVariable,
		pvText("variableNames"), pvScalar("variableCount"),
		codecField{name: "variableOIs", kind: codecList, count: "variableCount", minBytes: 4, fields: []codecField{pvScalar("oi")}}),
	pvBlock("variableState", 106, SizeVariable, pvScalar("variableStateWord")),
	pvBlock("styles", 107, SizeVariable, pvText("stylesText")),
}}

var drawingObjectRefCodec = codecClass{base: 100, versions: DrawingObjectRefVersions, fields: []codecField{
	pvScalar("objectOI"), pvScalar("pageOI"),
}}

var containedItemCodec = codecClass{base: ContainedItemBase, versions: ContainedItemVersions, fields: []codecField{
	{name: "properties", kind: codecChild, class: &containedObjPropsCodec},
	// This 32-bit word is stored unconditionally. Its semantics are not
	// established.
	pvScalar("Field1"),
	pvScalar("attachedObject"),
	{name: "objectReference", kind: codecChild, class: &drawingObjectRefCodec, conditions: []codecCondition{pvExcept("attachedObject", 0)}},
}}

var logicalCellCodec = codecClass{base: LogicalCellBase, versions: LogicalCellVersions, versionFromParent: true, versionWordParentAfter: 101, noWordStorage: true, fields: []codecField{
	pvScalar("childIndex"), pvScalar("verticalSpan"), pvScalar("horizontalSpan"), pvScalar("startRow"), pvScalar("startColumn"),
	pvScalar("Field1"), pvScalar("Field2"),
	pvScalar("paddingLeft"), pvScalar("paddingRight"), pvScalar("paddingTop"), pvScalar("paddingBottom"), pvScalar("alignment"),
	pvScalar("discarded1", pvGate("$effective", 102, 103)), pvScalar("discarded2", pvGate("$effective", 102, 103)),
	pvScalar("width", pvGate("$effective", 103, 1<<31-1)), pvScalar("height", pvGate("$effective", 103, 1<<31-1)),
	pvScalar("brush", pvGate("$effective", 105, 1<<31-1)),
	{name: "brushColor", kind: codecChild, class: &paraColorCodec, conditions: []codecCondition{pvGate("$effective", 105, 1<<31-1)}},
	pvScalar("hideOnSmallScreensOld", pvGate("$effective", 106, 108)),
	// This flag gates embedded drawing-object metadata, which the reader does
	// not read: a nonzero flag is rejected.
	{name: "hasObjectMetadata", kind: codecU32, conditions: []codecCondition{pvGate("$effective", 107, 1<<31-1)}, allowed: []int32{0}},
	pvScalar("Field3", pvGate("$effective", 108, 1<<31-1)), pvScalar("Field4", pvGate("$effective", 108, 1<<31-1)),
	pvScalar("hideOnSmallScreens", pvGate("$effective", 109, 1<<31-1)),
	pvScalar("Field5", pvGate("$effective", 110, 1<<31-1)), pvScalar("Field6", pvGate("$effective", 111, 1<<31-1)),
	pvText("name", pvGate("$effective", 112, 1<<31-1)),
}}

var gridStructureCodec = codecClass{base: GridStructureBase, versions: GridStructureVersions, fields: []codecField{
	{name: "rows", kind: codecU32, wordRange: &[2]int32{0, 1<<31 - 1}},
	{name: "columns", kind: codecU32, wordRange: &[2]int32{0, 1<<31 - 1}},
	pvScalar("nextCellID"),
	{name: "backbone", kind: codecList, countProduct: [2]string{"rows", "columns"}, minBytes: 4, fields: []codecField{pvScalar("id")}},
	pvScalar("cellCount"),
	{name: "cells", kind: codecList, count: "cellCount", minBytes: gridCellMinBytes,
		fields: []codecField{pvScalar("id"), {name: "cell", kind: codecChild, class: &logicalCellCodec}}},
}}

var gridContainerCodec = codecClass{base: GridContainerBase, versions: GridContainerVersions, fields: []codecField{
	{name: "structure", kind: codecChild, class: &gridStructureCodec},
}}

var containerRecordCodec = codecClass{base: 0, versions: DrawingObjectVersions, plainDerived: true, fields: []codecField{
	pvScalar("containerType"), pvScalar("numTiles"), pvScalar("paddingElement"), pvScalar("topContainer"),
	pvScalar("paddingLeft"), pvScalar("paddingRight"), pvScalar("paddingTop"), pvScalar("paddingBottom"),
	pvScalar("tupleCount"),
	{name: "tuples", kind: codecList, count: "tupleCount", minBytes: containTupleMinBytes,
		fields: []codecField{{name: "tupleType", kind: codecU32, allowed: []int32{0}, failureStop: "a container tuple whose type is not a contained reference"}, {name: "reference", kind: codecChild, class: &containedItemCodec}}},
	pvScalar("containerClip", dcBefore(containerRecordGroupBefore)),
	pvScalar("minWidthEnabled", dcBefore(containerRecordGroupBefore)), pvScalar("minWidth", dcBefore(containerRecordGroupBefore)),
	pvScalar("maxWidthEnabled", dcBefore(containerRecordGroupBefore)), pvScalar("maxWidth", dcBefore(containerRecordGroupBefore)),
	pvScalar("paddingTile", dcBefore(containerRecordGroupBefore)), pvScalar("paddingLeftLegacy", dcBefore(containerRecordGroupBefore)), pvScalar("paddingRightLegacy", dcBefore(containerRecordGroupBefore)),
	pvScalar("paddingTopLegacy", dcBefore(containerRecordGroupBefore)), pvScalar("paddingBottomLegacy", dcBefore(containerRecordGroupBefore)),
	pvScalar("labelOI", dcBefore(containerRecordLabelOIBefore)),
	pvScalar("width", dcBefore(containerRecordSizeBefore)), pvScalar("height", dcBefore(containerRecordSizeBefore)), pvScalar("stretchToChildren", dcBefore(containerRecordSizeBefore)),
	pvScalar("gridPresent", dcBefore(containerRecordNestedBefore)),
	{name: "grid", kind: codecChild, class: &gridContainerCodec, conditions: []codecCondition{dcBefore(containerRecordNestedBefore), pvExcept("gridPresent", 0)}, failureStop: "container grid"},
	pvScalar("percentWidthEnabled", dcBefore(containerRecordPercentWidthBefore)), pvScalar("percentWidth", dcBefore(containerRecordPercentWidthBefore)),
	pvScalar("responsiveWindow", pvGate("$textVersion", int64(containerRecordResponsiveWindowFrom), int64(containerRecordResponsiveWindowFrom)+4)),
	pvScalar("autoResizeColumns", dcBefore(containerRecordAutoResizeBefore)), pvScalar("autoResizeRows", dcBefore(containerRecordAutoResizeBefore)),
	pvScalar("responsiveLegacy", dcBefore(containerRecordResponsiveLegacyBefore)),
	pvText("name", dcBefore(containerRecordNameBefore)),
}}

func init() {
	compileCodecWordPlan(&containerRecordCodec)
}
