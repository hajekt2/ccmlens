package rowstore

// ReadStore is the required production read contract. Adapters and wrappers
// implement every port, even when a particular read must refuse a schema or
// value. Store holds the separate transaction contract. Embed ReadStore in
// wrappers so every port forwards.
type ReadStore interface {
	Store
	TableInspector
	VersionSelectionReader
	PhysicalReader
	GroupedCounter
	ComponentReader
	VariableUsageReader
	TreeResourceReader
	SourceMetadataReader
	DiagnosticReader
	ApplicationOwnerReader
	IntBlobReader
	MessageReader
	FunctionReader
	SectionReader
	DocumentReader
	LibraryRuleReader
	OutputQueueReader
	FontRunReader
	PaperLanguageReader
	RegionalSettingsReader
	UserEncodingReader
	FontFaceReader
	StyleReader
	DescriptionReader
	BarcodeReader
	LibraryComponentReader
	DataFileReader
	CatalogRowReader
}
