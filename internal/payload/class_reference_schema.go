package payload

// referenceRecordCodec declares the derived reference record. The class's gates
// use the enclosing drawing-object version, while its own optional version word
// selects the derived framing and terminator. The final scalar and three
// integer vectors remain raw: their widths, order, counts and gates are
// established, but their elements have no established meaning.
var referenceRecordCodec = codecClass{
	base:                    ReferenceRecordBase,
	versions:                ReferenceRecordVersions,
	optionalVersion:         true,
	optionalVersionBelow:    -100,
	usesExternalTextVersion: true,
	fields: []codecField{
		pvScalar("RuleOverridden"),
		pvScalar("ImageOI", pvGate("$textVersion", -1<<31, -61)),
		pvScalar("SortVariableOI", pvGate("$textVersion", -1<<31, -62)),
		pvScalar("SortVariableIndex", pvGate("$textVersion", -1<<31, -62)),
		pvScalar("TabIndex", pvGate("$textVersion", -1<<31, -126)),
		pvScalar("PageNumber", pvGate("$textVersion", -1<<31, -129)),
		pvScalar("Field1", pvGate("$textVersion", -1<<31, -130)),
		pvScalar("List1Count", pvGate("$textVersion", -1<<31, -183)),
		{name: "List1", kind: codecList, count: "List1Count", minBytes: 4,
			conditions: []codecCondition{pvGate("$textVersion", -1<<31, -183)},
			fields:     []codecField{pvScalar("RawWord")}},
		pvScalar("List2Count", pvGate("$textVersion", -1<<31, -183)),
		{name: "List2", kind: codecList, count: "List2Count", minBytes: 4,
			conditions: []codecCondition{pvGate("$textVersion", -1<<31, -183)},
			fields:     []codecField{pvScalar("RawWord")}},
		{name: "List3", kind: codecList, count: "List1Count", minBytes: 4,
			conditions: []codecCondition{pvGate("$textVersion", -1<<31, -184), pvGate("List1Count", 1, 1<<31-1)},
			fields:     []codecField{pvScalar("RawWord")}},
	},
}
