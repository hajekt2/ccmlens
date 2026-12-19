package payload

// ImageRecord is the derived class of an image component, COMPTYPE 6.
//
// The class has no object framing of its own, so an image payload ends on its
// last field rather than on a terminator.
//
// The first word decides whether the payload is small or enormous. A zero there
// means the bitmap itself follows, stored as a nested bitmap record;
// anything else means the image is stored by reference and the record holds its
// image name, upload strings, path and layout. Reference records are small;
// embedded records can carry multi-megabyte resources. Neither size selects a
// decoder.
//
// The embedded bitmap is read through the bitmap record; see class_bitmap.go
// for the branches the reader takes.
type ImageRecord struct {
	// Embedded is the leading flag. When it is zero the bitmap follows.
	Embedded int32
	// ClickOn and ClickLabel are the click-on and click-text fields. ImageName is
	// the stored image name.
	ClickOn                     int32
	HasClickOn                  bool
	ClickLabel, ImageName       string
	HasClickLabel, HasImageName bool
	// PickerVariableOI, ThumbnailHeight, ThumbnailWidth and ImageEntryCount are
	// stored fields, the last being the stored image-array count. Each nonzero
	// count is followed by that many ImageEntry records.
	PickerVariableOI      int32
	ThumbnailHeight       int32
	ThumbnailWidth        int32
	ImageEntryCount       int32
	ImageEntryCountOffset int
	ImageEntries          []ImageEntry
	HasPickerVariable     bool
	HasThumbnail          bool
	HasImageEntries       bool
	// ImageUploaded and the three upload strings are the upload flag and the upload
	// value, filename and in-archive strings.
	ImageUploaded                     int32
	HasImageUploaded                  bool
	UploadValue, UploadFilename       string
	UploadArchive                     string
	HasUploadValue, HasUploadFilename bool
	HasUploadArchive                  bool
	ThumbnailResolution               int32
	HasThumbnailResolution            bool
	// EmbeddedBitmapSelected is the stored bitmap selection index.
	// PlaceholderVariableOI is the stored placeholder variable reference.
	EmbeddedBitmapSelected    int32
	HasEmbeddedBitmapSelected bool
	PlaceholderVariableOI     int32
	HasPlaceholderVariable    bool
	// EmbeddedBitmap is the embedded bitmap, present only when Embedded is zero.
	EmbeddedBitmap *EmbeddedBitmap

	// Empty is whether the placeholder is empty. Fitting is how the picture is
	// fitted to the object's rectangle:
	// zero keeps the stored size, one fits it to the object and two fits it
	// proportionally.
	Empty      int32
	HasEmpty   bool
	Fitting    int32
	HasFitting bool
	// Rotation is the image-specific rotation half-word, distinct from the
	// drawing-object current-angle member.
	Rotation                    int32
	HasRotation                 bool
	ImagePath                   string
	HasImagePath                bool
	ImagePathVariableOI         int32
	HasImagePathVariable        bool
	ImagePathLocation           int32
	HasImagePathLocation        bool
	PickerCaptionVariableOI     int32
	HasPickerCaptionVariable    bool
	PickerSelectionsVariableOI  int32
	HasPickerSelectionsVariable bool
	ImageRecordFlag             int32
	HasImageRecordFlag          bool
	FittingVariableOI           int32
	HasFittingVariable          bool
	AlignFrom                   int32
	HasAlignFrom                bool
	AlignFromVariableOI         int32
	HasAlignFromVariable        bool
	SnapBoundingBoxToImage      int32
	HasSnapBoundingBoxToImage   bool
	UseAspectRatio              int32
	HasUseAspectRatio           bool
	InitialWidth                int32
	InitialHeight               int32
	ImageRect                   Rect
	HasImageRect                bool
	// ImportType is the code DXF reports as import-type. The repository's
	// IMPORTTYPE enum labels 7 jpegpassthrough.
	ImportType           int32
	HasImportType        bool
	ImageSizeAdjusted    int32
	HasImageSizeAdjusted bool
	UpdatePreference     int32
	HasUpdatePreference  bool
	// DeferredPlaceholderCode is a stored word whose meaning is not established. The
	// reader reports it raw.
	DeferredPlaceholderCode       int32
	HasDeferredPlaceholderCode    bool
	DeferredPlaceholderCodeOffset int
	// HasSettings reports that the version carried those
	// fields at all, so a caller can tell a zero that was read from a field the
	// version does not store.
	HasSettings bool

	// Words are the scalars this package locates but cannot name, in stored
	// order.
	Words []int32
	// Stopped names the record the reader could not cross.
	Stopped string
	// End is the offset the reader reached.
	End int
}

// Version thresholds for the fields that follow, all against the drawing-object
// version.
const (
	imageRecordEarlyAfter                int32 = -5
	imageRecordPathBefore                int32 = -0x6c
	imageRecordBindingBefore             int32 = -0x83
	imageRecordThumbnailBefore           int32 = -0x86
	imageRecordPlaceholderBefore         int32 = -0x89
	imageRecordEmptyBefore               int32 = -0x8a
	imageRecordFittingBefore             int32 = -0x8c
	imageRecordPromptAfter               int32 = -0x91
	imageRecordPickerCaptionBefore       int32 = -0x92
	imageRecordPickerSelectionsBefore    int32 = -0x93
	imageRecordFlagBefore                int32 = -0x99
	imageRecordFittingVariableBefore     int32 = -0x9f
	imageRecordLaterFittingFrom          int32 = -0xa2
	imageRecordSnapBoxBefore             int32 = -0xa2
	imageRecordInitialSizeBefore         int32 = -0xa6
	imageRecordImportTypeBefore          int32 = -0xa7
	imageRecordSizeAdjustedBefore        int32 = -0xa8
	imageRecordDeferredPlaceholderBefore int32 = -0xaf
	imageRecordUpdatePreferenceBefore    int32 = -0xb5
)
