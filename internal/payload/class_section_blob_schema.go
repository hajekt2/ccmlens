package payload

// sectionPropertyReferenceCodec reads the property reference of the section
// repository form, which is separate from the section package form. Block 102
// is declared empty; block 103 carries the live editable-property identifier.
var sectionPropertyReferenceCodec = codecClass{
	base: StoredLiveControlPropertiesBase, versions: StoredLiveControlPropertiesVersions, closedEnd: true,
	fields: []codecField{pvScalar("EditablePropertyOI")},
}

var sectionBlobCodec = codecClass{
	base: SectionBlobBase, versions: SectionBlobVersions, closedEnd: true,
	fields: []codecField{
		pvBlock("Compatibility", 102, 0),
		pvBlock("PropertyReference", 103, 12, codecField{name: "value", kind: codecChild, class: &sectionPropertyReferenceCodec}),
	},
}
