package payload

// objectMetadataCodec declares the object-metadata record. The plain
// identifier is a METADATA OI, not an application OI. Older versions keep the
// positive base's block ordinals. Raw identifiers and both value fields are
// kept without interpreting reference ownership.
var objectMetadataCodec = codecClass{
	base: metadataRecordBase, versions: ObjectMetadataVersions,
	preserveBaseSign: true, closedEnd: true,
	fields: []codecField{
		pvScalar("MetadataOI"),
		pvBlock("Language", 102, metadataRecordLanguageBytes, pvScalar("LanguageOI")),
		pvBlock("Value", 103, SizeVariable, pvText("ValueText"), pvScalar("ValueVarOI")),
	},
}
