package payload

// The frame-shape declarations list the stored frame-shape fields and those of
// its segment records. The second segment object's fields depend on the type
// stored by the first object.
var frameSegmentHeaderCodec = codecClass{
	base: FrameSegmentBase, versions: FrameSegmentVersions,
	fields: []codecField{
		{name: "Type", kind: codecU32, allowed: []int32{frameSegmentLine, frameSegmentCorner}},
		pvScalar("LineType"), pvScalar("Weight"),
		{name: "Color", kind: codecChild, class: &paraColorCodec},
		pvScalar("Active"),
	},
}

var (
	frameSegmentLineTailCodec = codecClass{
		base: FrameSegmentBase, versions: FrameSegmentVersions,
		fields: []codecField{pvScalar("Position")},
	}
	frameSegmentCornerTailCodec = codecClass{
		base: FrameSegmentBase, versions: FrameSegmentVersions,
		fields: []codecField{pvScalar("Position"), pvScalar("RawAux1"), pvScalar("RawAux2")},
	}
)

var frameShapeCodec = codecClass{
	base: FrameShapeBase, versions: FrameShapeVersions,
	fields: []codecField{
		pvScalar("ShapeType"),
		{name: "Bounds", kind: codecList, fixedCount: 5, minBytes: 4, fields: []codecField{pvScalar("value")}},
		pvScalar("SegmentCount"),
		{
			name: "Segments", kind: codecList, count: "SegmentCount", minBytes: 40,
			fields: []codecField{
				{name: "Header", kind: codecChild, class: &frameSegmentHeaderCodec},
				{name: "LineTail", kind: codecChild, class: &frameSegmentLineTailCodec,
					conditions: []codecCondition{pvGate("Header.Type", int64(frameSegmentLine), int64(frameSegmentLine))}},
				{name: "CornerTail", kind: codecChild, class: &frameSegmentCornerTailCodec,
					conditions: []codecCondition{pvGate("Header.Type", int64(frameSegmentCorner), int64(frameSegmentCorner))}},
			},
		},
	},
}
