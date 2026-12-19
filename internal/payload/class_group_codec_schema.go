package payload

// groupRecordCodec reads the group record, COMPTYPE 12. Members are raw component
// identifiers; COMPTYPE 37 is a separate grouped-component wrapper.
var groupRecordCodec = codecClass{
	base: GroupRecordBase, versions: GroupRecordVersions,
	optionalVersion: true, optionalVersionBelow: groupRecordVersionBelow,
	fields: []codecField{
		{name: "MemberCount", kind: codecU32, countBoundMinBytes: 4},
		{name: "Members", kind: codecList, count: "MemberCount", minBytes: 4,
			fields: []codecField{pvScalar("Identifier")}},
	},
}

func init() { compileCodecWordPlan(&groupRecordCodec) }
