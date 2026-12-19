package payload

// textBoxRecordCodec reads the derived text-box record. Its fields follow the
// text body directly: there is no version word, object framing, block list, or
// terminator. All gates use the drawing-object version. Both point lists are
// stored in the database form.
var textBoxRecordCodec = codecClass{
	base:                   -184,
	versions:               DrawingObjectVersions,
	externalVersion:        true,
	minimumExternalVersion: -18,
	fields: []codecField{
		{name: "PointCount", kind: codecU16, conditions: []codecCondition{pvGate("$textVersion", -1<<31, -19)}},
		{name: "Capacity", kind: codecU16, conditions: []codecCondition{pvGate("$textVersion", -1<<31, -19)}},
		{name: "Points", kind: codecList, count: "PointCount", countCapacity: "Capacity", minBytes: 8,
			conditions: []codecCondition{pvGate("$textVersion", -1<<31, -19)},
			fields:     []codecField{pvScalar("x"), pvScalar("y")}},
		{name: "DesignPoints", kind: codecList, count: "PointCount", countCapacity: "Capacity", minBytes: 8,
			conditions: []codecCondition{pvGate("$textVersion", -20, -19), pvGate("$listFlag", 0, 0)},
			fields:     []codecField{pvScalar("x"), pvScalar("y")}},
		{name: "DesignPointCount", kind: codecU16, conditions: []codecCondition{pvGate("$textVersion", -1<<31, -21), pvGate("$listFlag", 0, 0)}},
		{name: "DesignCapacity", kind: codecU16, conditions: []codecCondition{pvGate("$textVersion", -1<<31, -21), pvGate("$listFlag", 0, 0)}},
		{name: "DesignPoints", kind: codecList, count: "DesignPointCount", countCapacity: "DesignCapacity", minBytes: 8,
			conditions: []codecCondition{pvGate("$textVersion", -1<<31, -21), pvGate("$listFlag", 0, 0)},
			fields:     []codecField{pvScalar("x"), pvScalar("y")}},
		pvScalar("WrapAroundCode", pvGate("$textVersion", -1<<31, -20)),
		pvScalar("PolyTextFlag", pvGate("$textVersion", -1<<31, -20)),
		pvScalar("DocxPartCode", pvGate("$textVersion", -1<<31, -158)),
	},
}
