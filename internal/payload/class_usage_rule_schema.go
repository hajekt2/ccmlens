package payload

// componentRuleCodec reads the normal rule record. This is not the text-body
// rule form. Selector words are raw nonzero tests, not Boolean enums. The eight
// bytes after the named fields have no established semantics.
var componentRuleCodec = codecClass{base: ComponentRuleBase, versions: ComponentRuleVersions, preserveBaseSign: true, closedEnd: true, fields: []codecField{
	pvScalar("Word1"), pvScalar("OI"), pvScalar("OwnerTableNumber"), pvScalar("DefaultInclude"),
	pvScalar("SimpleCondition", tdFrom(componentRuleCompareFrom)),
	pvScalar("ConditionVarOI", tdFrom(componentRuleCompareFrom), pvExcept("SimpleCondition", 0)),
	pvText("CompareValue", tdFrom(componentRuleCompareFrom), pvExcept("SimpleCondition", 0)),
	pvScalar("WatchLevel"), pvScalar("TraceLevel"),
	pvText("Name", tdFrom(componentRuleNameAfter+1)),
	pvScalar("RawNameTrailer0", tdFrom(componentRuleNameAfter+1)), pvScalar("RawNameTrailer1", tdFrom(componentRuleNameAfter+1)),
	pvScalar("Field1", tdFrom(componentRuleNameAfter+1)), pvScalar("InLibrary", tdFrom(componentRuleNameAfter+1)),
	pvScalar("SubstitutionTime", tdFrom(componentRuleSubstitutionTimeAfter+1)),
	pvScalar("SourcePresent", tdFrom(componentRuleProbeAfter+1)),
	pvScalar("CompiledPresent", tdFrom(componentRuleProbeAfter+1), pvGate("SourcePresent", 0, 0)),
	{name: "CodeBlob", kind: codecChild, class: &compiledCodeCodec, conditions: []codecCondition{tdFrom(componentRuleProbeAfter + 1), pvGate("SourcePresent", 0, 0), pvExcept("CompiledPresent", 0)}},
	pvBlock("Block106", 106, 0), pvBlock("Block107", 107, 0),
	// Without block headers, Script is a plain tail. Once block 106 is
	// present, it is the actual overflow of the last present zero-sized block.
	// The block gates use version magnitude, including older signed versions.
	{name: "Script", kind: codecString, tail: true, conditions: []codecCondition{pvGate("$version", -105, 105)}},
	{name: "Script", kind: codecString, conditions: []codecCondition{{field: "$version", min: -105, max: 105, exclude: true}}},
}}

// ComponentRule's package projection needs only the declared prologue through Name.
// It is unframed because the package reader validates its class-specific tail.
var componentRuleNamePrefixCodec = codecClass{
	base: ComponentRuleBase, versions: ComponentRuleVersions, preserveBaseSign: true,
	unframed: true, fields: componentRuleCodec.fields[:10],
}
