package payload

// polygonRecordCodec declares the stored polygon fields. Both point lists use the
// same u16 count. The half word after the count is read and not reported; it
// is not a capacity and has no checked domain. All geometry and endpoint
// fields are reported as stored, never recomputed.
var polygonRecordCodec = codecClass{
	base: PolygonRecordBase, versions: PolygonRecordVersions,
	tailVersion: true, optionalVersionBelow: polygonRecordVersionBelow,
	usesExternalTextVersion: true,
	fields: []codecField{
		pvScalar("Closed"),
		{name: "PointCount", kind: codecU16, countBoundMinBytes: 16},
		{name: "RawCountHalfword", kind: codecU16},
		{name: "Points", kind: codecList, count: "PointCount", minBytes: 8,
			fields: []codecField{pvScalar("x"), pvScalar("y")}},
		{name: "DesignPoints", kind: codecList, count: "PointCount", minBytes: 8,
			fields: []codecField{pvScalar("x"), pvScalar("y")}},
		pvScalar("BoxLeft"), pvScalar("BoxTop"), pvScalar("BoxRight"), pvScalar("BoxBottom"),
		pvScalar("ShapeType", pvGate("$textVersion", -1<<31, int64(polygonRecordShapeTypeBefore)-1)),
		pvScalar("AllStraight", pvGate("$textVersion", -1<<31, int64(polygonRecordAllStraightBefore)-1)),
		pvScalar("BeginPointType", pvGate("$textVersion", -1<<31, int64(polygonRecordTailBefore)-1)),
		pvScalar("EndPointType", pvGate("$textVersion", -1<<31, int64(polygonRecordTailBefore)-1)),
		pvScalar("BeginPointSize", pvGate("$textVersion", -1<<31, int64(polygonRecordTailBefore)-1)),
		{name: "EndPointSize", kind: codecTailVersion},
	},
}

func init() { compileCodecWordPlan(&polygonRecordCodec) }
