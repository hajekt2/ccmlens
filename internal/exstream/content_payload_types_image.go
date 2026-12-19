package exstream

// DecodedContentImage contains the independently validated appearance fields
// owned by a type-6 image payload. Links and resource variants remain separate
// proprietary boundaries.
type DecodedContentImage struct {
	Name                    string                        `json:"name"`
	RefID                   int64                         `json:"ref_id,omitempty"`
	LockProportions         Reported[bool]                `json:"lock_proportions,omitzero"`
	Dynamic                 Reported[int64]               `json:"dynamic,omitzero"`
	CurrentAngle            Reported[int64]               `json:"current_angle,omitzero"`
	CurrentAngleUnit        string                        `json:"current_angle_unit,omitempty"`
	PositionRelativeToAbove Reported[int64]               `json:"position_relative_to_above,omitzero"`
	Pen                     Reported[bool]                `json:"pen,omitzero"`
	PenStyle                string                        `json:"pen_style,omitempty"`
	PenColor                Reported[DecodedContentColor] `json:"pen_color,omitzero"`
	PenWidth                Reported[int64]               `json:"pen_width,omitzero"`
	PenWidthUnit            string                        `json:"pen_width_unit,omitempty"`
	SettingsStatus          string                        `json:"settings_status"`
	SettingsReason          string                        `json:"settings_reason,omitempty"`
	PlaceholderVariableOI   int64                         `json:"placeholder_variable_oi,omitempty"`
	IsEmptyPlaceholder      *bool                         `json:"is_empty_placeholder,omitempty"`
	MaintainFilesize        string                        `json:"maintain_filesize,omitempty"`
	ImportStatus            string                        `json:"import_status"`
	ImportReason            string                        `json:"import_reason,omitempty"`
	ImportType              string                        `json:"import_type,omitempty"`
	AvailableObjectsListed  Reported[bool]                `json:"in_available_objects,omitzero"`
	// These fields belong to the image record, not the base drawing record. Their
	// names stay explicit so they cannot be mistaken for the base reference name or
	// for relational resource data.
	ClickOn                    *bool  `json:"click_on,omitempty"`
	ClickLabel                 string `json:"click_text,omitempty"`
	ImageName                  string `json:"image_name,omitempty"`
	PickerVariableOI           *int64 `json:"picker_variable_oi,omitempty"`
	ThumbnailHeight            *int64 `json:"thumbnail_height,omitempty"`
	ThumbnailWidth             *int64 `json:"thumbnail_width,omitempty"`
	ImageEntryCount            *int64 `json:"image_element_count,omitempty"`
	DeferredPlaceholderCode    *int64 `json:"deferred_placeholder_code,omitempty"`
	ImageUploaded              *bool  `json:"uploaded,omitempty"`
	UploadValue                string `json:"upload_value,omitempty"`
	UploadFilename             string `json:"upload_filename,omitempty"`
	UploadArchive              string `json:"upload_archive,omitempty"`
	ThumbnailResolution        *int64 `json:"thumbnail_resolution,omitempty"`
	EmbeddedBitmapSelected     *int64 `json:"embedded_bitmap_selected,omitempty"`
	ImagePath                  string `json:"image_path,omitempty"`
	ImagePathVariableOI        *int64 `json:"image_path_variable_oi,omitempty"`
	ImagePathLocation          string `json:"image_path_location,omitempty"`
	ImagePathLocationCode      *int64 `json:"image_path_location_code,omitempty"`
	PickerCaptionVariableOI    *int64 `json:"picker_caption_variable_oi,omitempty"`
	PickerSelectionsVariableOI *int64 `json:"picker_selections_variable_oi,omitempty"`
	// ImageRecordFlag is a stored boolean of the image record whose meaning is
	// not established; it is reported as stored.
	ImageRecordFlag        *bool               `json:"image_record_flag,omitempty"`
	FittingVariableOI      *int64              `json:"fitting_variable_oi,omitempty"`
	AlignFrom              *int64              `json:"align_from,omitempty"`
	AlignFromVariableOI    *int64              `json:"align_from_variable_oi,omitempty"`
	SnapBoundingBoxToImage *bool               `json:"snap_bounding_box_to_image,omitempty"`
	UseAspectRatio         *bool               `json:"use_aspect_ratio,omitempty"`
	InitialWidth           *int64              `json:"initial_width,omitempty"`
	InitialHeight          *int64              `json:"initial_height,omitempty"`
	ImageRect              *DecodedContentRect `json:"image_rect,omitempty"`
	Rotation               *int64              `json:"rotation,omitempty"`
	// ImageSizeAdjusted is the image record's stored size-adjusted flag.
	ImageSizeAdjusted *bool                      `json:"image_size_adjusted,omitempty"`
	UpdatePreference  *int64                     `json:"update_preference,omitempty"`
	ImageEntries      []DecodedContentImageEntry `json:"image_elements,omitempty"`
}

// DecodedContentImageEntry contains one image element record. Bitmap metadata
// is reported independently because a selector entry may be text-only or may
// carry its own bounded image block.
type DecodedContentImageEntry struct {
	BitmapPresent Reported[bool]                 `json:"bitmap_present,omitzero"`
	Match         string                         `json:"match"`
	Caption       string                         `json:"caption"`
	IsDefault     Reported[bool]                 `json:"is_default,omitzero"`
	Uploaded      Reported[bool]                 `json:"uploaded,omitzero"`
	Binary        Reported[DecodedContentBinary] `json:"binary,omitzero"`
}

// DecodedContentBinary describes a strictly bounded binary resource embedded
// in repository CONTENT. The bytes are identified by hash rather than copied
// into describe output; a DXF export may transcode the stored resource.
type DecodedContentBinary struct {
	MediaType     string `json:"media_type"`
	PayloadOffset int64  `json:"payload_offset"`
	Bytes         int64  `json:"bytes"`
	SHA256        string `json:"sha256"`
	Width         int64  `json:"width"`
	Height        int64  `json:"height"`
	BitsPerSample int64  `json:"bits_per_sample"`
	Components    int64  `json:"components"`
	JPEGProcess   string `json:"jpeg_process"`
	DensityUnit   string `json:"density_unit,omitempty"`
	DensityX      int64  `json:"density_x,omitempty"`
	DensityY      int64  `json:"density_y,omitempty"`
}
