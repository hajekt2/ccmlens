package payload

// imageRecordCodec declares the derived image record.
// No own version or terminator: every gate uses the enclosing drawing-object
// version. Embedded == 0 selects an embedded bitmap, not absence. Both stored
// Fitting fields are read.
var imageRecordCodec = codecClass{base: 0, versions: DrawingObjectVersions, plainDerived: true, fields: []codecField{
	pvScalar("Embedded"), tdChild("EmbeddedBitmap", &embeddedBitmapCodec, pvGate("Embedded", 0, 0)),
	tdWhen(tdGroup("Settings", pvScalar("ClickOn"), pvText("ClickLabel"),
		pvText("ImageName", tdUntil(imageRecordPathBefore-1)),
		pvScalar("PickerVariableOI", tdUntil(imageRecordBindingBefore-1)),
		pvScalar("ThumbnailHeight", tdUntil(imageRecordBindingBefore-1)),
		pvScalar("ThumbnailWidth", tdUntil(imageRecordBindingBefore-1)),
		pvScalar("ImageEntryCount", tdUntil(imageRecordBindingBefore-1)),
		pvScalar("ImageUploaded"), pvText("UploadValue"), pvText("UploadFilename"), pvText("UploadArchive"),
		pvScalar("ThumbnailResolution", tdUntil(imageRecordThumbnailBefore-1)),
		pvScalar("PlaceholderVariableOI", tdUntil(imageRecordPlaceholderBefore-1)),
		pvScalar("EmbeddedBitmapSelected", tdUntil(imageRecordPlaceholderBefore-1)),
		pvScalar("Empty", tdUntil(imageRecordEmptyBefore-1)),
		pvScalar("Fitting", tdUntil(imageRecordFittingBefore-1)),
		codecField{name: "Rotation", kind: codecU16, conditions: []codecCondition{tdUntil(imageRecordPromptAfter - 1)}},
		tdWhen(tdGroup("Path", pvText("ImagePath"), pvScalar("ImagePathVariableOI"), pvScalar("ImagePathLocation"),
			pvScalar("PickerCaptionVariableOI", tdUntil(imageRecordPickerCaptionBefore-1)),
			pvScalar("PickerSelectionsVariableOI", tdUntil(imageRecordPickerSelectionsBefore-1)),
			pvScalar("ImageRecordFlag", tdUntil(imageRecordFlagBefore-1)),
			pvScalar("LaterFitting", pvGate("$version", int64(imageRecordLaterFittingFrom)+1, int64(imageRecordFittingVariableBefore)-1)),
			pvScalar("FittingVariableOI", tdUntil(imageRecordFittingVariableBefore-1)),
			pvScalar("AlignFrom", tdUntil(imageRecordFittingVariableBefore-1)),
			pvScalar("AlignFromVariableOI", tdUntil(imageRecordFittingVariableBefore-1)),
			pvScalar("SnapBoundingBoxToImage", tdUntil(imageRecordSnapBoxBefore-1)),
			pvScalar("UseAspectRatio", tdUntil(imageRecordSnapBoxBefore-1)),
			pvScalar("InitialWidth", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("InitialHeight", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("RectLeft", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("RectTop", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("RectRight", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("RectBottom", tdUntil(imageRecordInitialSizeBefore-1)),
			pvScalar("ImportType", tdUntil(imageRecordImportTypeBefore-1)),
			pvScalar("ImageSizeAdjusted", tdUntil(imageRecordSizeAdjustedBefore-1)),
			pvScalar("DeferredPlaceholderCode", tdUntil(imageRecordDeferredPlaceholderBefore-1)),
			pvScalar("UpdatePreference", tdUntil(imageRecordUpdatePreferenceBefore-1)),
		), tdUntil(imageRecordPromptAfter-1)),
	), tdUntil(imageRecordEarlyAfter)),
}}

func init() { compileCodecWordPlan(&imageRecordCodec) }
