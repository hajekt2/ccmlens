package payload

// Boundary codes.
//
// A stop names the structure that stopped the walk, so a reader who cannot act
// on the finding can still report it precisely. A stop says what the structure
// is in this format's terms and carries a code. The code is the stable half:
// prose gets reworded and a report quoting a sentence ages badly, while a code
// does not.
//
// Adding a boundary means adding a code here and using it. Reusing an existing
// code for a different structure is the one thing that breaks the scheme,
// because it silently changes what an already-reported code meant.
// CLS-nnn codes are the class version ceilings and live in version.go beside
// the bounds themselves. PAY-nnn codes are structural stops in this package.
// The pub package carries its own boundary codes for the package container's
// stops.
const (
	// Packaged table records.
	boundaryPackagedTableVersion     = "a packaged table record at a version other than -108 [PAY-001]"
	boundaryPackagedTableCellText    = "a packaged table cell's text body [PAY-002]"
	boundaryPackagedTableCellDerived = "a packaged table cell's derived tail [PAY-003]"
	boundaryPackagedTableCellPast    = "is past the packaged table cell version this build reads [PAY-004]"

	// The logical-content tree a packaged page carries.
	boundaryLogicalDiscriminatorRange = "a logical-content discriminator outside the range this build reads [PAY-005]"
	boundaryLogicalDiscriminator      = "a logical-content discriminator this build does not read [PAY-006]"
	boundaryLogicalStoreVersion       = "a logical-content store record at a version other than -131 [PAY-007]"
	boundaryLogicalChildCount         = "a logical-content record whose two child-count words disagree [PAY-008]"
	boundaryLogicalNestedVersion      = "a nested logical-content record at a version other than 110 [PAY-009]"
	boundaryLogicalMember             = "a logical-content member this build does not read [PAY-010]"

	// The drawing list and its parts.
	boundaryComposedRecordPartKind  = "a drawing-list part whose kind this build does not read [PAY-011]"
	boundaryComposedRecordHyperlink = "a drawing-list part that carries a hyperlink record this build does not read [PAY-012]"
	boundaryComposedRecordResource  = "a drawing-list part's resource structure this build does not read [PAY-013]"
	boundaryComposedHyperlink       = "a composed table that carries a hyperlink record this build does not read [PAY-014]"

	// The packaged text object and the objects embedded in it.
	boundaryPackagedTextEmbedded = "an embedded slot of a packaged text object whose second record this build does not read [PAY-015]"
	boundaryPackagedTextNested   = "a nested drawing object this build does not read [PAY-016]"
	boundaryTextTrailingRecord   = "a text body's trailing record this build does not read [PAY-017]"

	// Packaged derived classes.
	boundaryPackagedImageEntries = "a packaged image that carries image elements, whose record this build does not read [PAY-018]"
	boundaryPackagedBitmapStored = "a packaged bitmap that stores its converted image, whose body this build does not read [PAY-019]"
	boundaryPackagedBitmapOrigin = "a packaged bitmap that stores its original image, whose record this build does not read [PAY-020]"

	// Drawing objects, read one record at a time.
	boundaryDrawingObjectBase   = "an incomplete drawing-object base record [PAY-021]"
	boundaryImageRecord         = "an incomplete or undeclared image record [PAY-022]"
	boundaryImageEntryArray     = "an undeclared image-element array [PAY-023]"
	boundaryEmbeddedBitmapLead  = "an embedded bitmap whose leading version word is not the supported one [PAY-024]"
	boundaryBitmapRecord        = "an incomplete embedded bitmap record [PAY-025]"
	boundaryTableRecordRecord   = "an incomplete drawing-table record [PAY-026]"
	boundaryTableRecordBlock102 = "a drawing-table block at version -102 whose embedded object grammar this build does not read [PAY-027]"
	boundaryButtonVersion       = "a drawing-button record at a version this build does not read [PAY-028]"
	boundaryButtonUpBitmap      = "a drawing-button up-state bitmap this build does not read [PAY-029]"
	boundaryButtonDownBitmap    = "a drawing-button down-state bitmap this build does not read [PAY-030]"
	boundaryButtonHoverBitmap   = "a drawing-button hover-state bitmap this build does not read [PAY-031]"
	boundaryButtonRecord        = "an incomplete drawing-button record [PAY-032]"
	boundaryBarcodeRecord       = "an incomplete barcode record [PAY-033]"
	boundaryContainerRecord     = "an incomplete container record [PAY-034]"
	boundaryGroupRecord         = "an incomplete group record [PAY-035]"
	boundaryTextFrameRecord     = "an incomplete text-frame record [PAY-036]"
	boundaryTextBoxRecord       = "an incomplete text-box record [PAY-037]"
	boundaryPolygonRecord       = "an incomplete polygon record [PAY-038]"
	boundaryReferenceRecord     = "an incomplete reference record [PAY-039]"
	boundaryFrameShapeRecord    = "an incomplete segmented frame shape [PAY-040]"
	boundaryCompiledRuleRecord  = "an incomplete compiled rule record [PAY-041]"
	boundaryComponentRuleRecord = "an incomplete usage rule [PAY-042]"
	boundaryTableCellRecord     = "an incomplete table cell [PAY-043]"
	boundaryTableColumnRecord   = "an incomplete table column [PAY-044]"
	boundaryTableRowRecord      = "an incomplete table row [PAY-045]"

	// Text bodies and the paragraph values that refer to them.
	boundaryTextBodyRecord            = "an incomplete or structurally changed text body [PAY-046]"
	boundaryTextBodyReference         = "an incomplete reference context of a text body [PAY-047]"
	boundaryParagraphFormatReference  = "a paragraph-value record whose reference context is incomplete or unresolved [PAY-048]"
	boundaryParagraphFormatRecord     = "an incomplete or structurally changed paragraph-value record [PAY-049]"
	boundaryParagraphFormatNoText     = "a paragraph-value record without an enclosing text-body version [PAY-050]"
	boundaryParagraphFormatHistorical = "a paragraph-value record at a signed version or inside a text body below version 81 [PAY-051]"
	boundaryTextBodyForm              = "a text body stored in a form other than the repository form [PAY-052]"
	boundaryTextBodyLegacyU16         = "a text body's legacy stateful u16 code stream or signed layout [PAY-053]"
	boundaryTextBodyLegacyRevisions   = "a text body's legacy inline revisions at versions 81 to 93 [PAY-054]"
	boundaryTextBodyBlock88           = "a text body's block 88 that holds rules [PAY-055]"

	// Packaged properties, and the message and unframed records that carry them.
	boundaryMetadataRecordPresence        = "a logical-content metadata-properties presence flag that is not boolean [PAY-059]"
	boundaryContainedPropsPresence        = "a logical-content contained-object-properties presence flag that is not boolean [PAY-060]"
	boundaryMessageMetadataRecordRevision = "a message archive's metadata-properties record at a revision this build does not read [PAY-061]"
	// boundaryUnframedDerivedRange is a format: the class label, then the range and the component length.
	boundaryUnframedDerivedRange = "an unframed %s derived range [%d,%d) in %d-byte component does not fit [PAY-062]"
)
