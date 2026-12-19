package exstream

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"

	"github.com/hajekt2/ccmlens/internal/payload"
)

func init() {
	registerSequentialAdapter(6, adaptImage)
}

// The image family's adapter, COMPTYPE 6.
//
// The image record is a long run of version-gated scalars around six strings, and
// the fields DXF reports are members throughout it: placeholder and picker
// variables, upload and path values, image fitting, alignment, rotation, and
// import type. On an image that stores its picture rather than a path to it,
// the bitmap itself is serialized in a length-delimited block. The availability
// flag DXF reports as in-available-objects is not in this record at all; it is in
// the base record, which is why it is read for every family and not only for
// images.

// The two entry points the shared decoder calls for an image. See the
// shape adapter's for why they carry no decoding of their own.
func decodeComponentInlineImagePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48-inline-image"
	result.Reason = imageSequentialStopReason
	return result
}

func decodeLibraryComponentImagePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-library-component-0xffffff48-image"
	result.Reason = imageSequentialStopReason
	return result
}

const imageSequentialStopReason = "the implemented image classes did not consume the payload exactly"

// adaptImage maps an image's sequential read onto the decode result.
func adaptImage(got payload.Component, a *sequentialDecode) {
	if got.Image == nil {
		return
	}
	h := got.Header
	image := &DecodedContentImage{}
	adaptDecodedComponent(got, a)

	a.ownString(&image.Name, h.ReferenceName, h.HasReferenceName)
	a.ownInt64(&image.RefID, int64(h.RefID), h.BaseComplete)
	if got.Image.HasClickOn && (got.Image.ClickOn == 0 || got.Image.ClickOn == 1) {
		a.ownBool(&image.ClickOn, got.Image.ClickOn == 1, true)
	}
	a.ownString(&image.ClickLabel, got.Image.ClickLabel, got.Image.HasClickLabel)
	a.ownString(&image.ImageName, got.Image.ImageName, got.Image.HasImageName)
	a.ownOptionalInt64(&image.PickerVariableOI, int64(got.Image.PickerVariableOI), got.Image.HasPickerVariable)
	a.ownOptionalInt64(&image.ThumbnailHeight, int64(got.Image.ThumbnailHeight), got.Image.HasThumbnail)
	a.ownOptionalInt64(&image.ThumbnailWidth, int64(got.Image.ThumbnailWidth), got.Image.HasThumbnail)
	a.ownOptionalInt64(&image.ImageEntryCount, int64(got.Image.ImageEntryCount), got.Image.HasImageEntries)
	a.ownOptionalInt64(&image.DeferredPlaceholderCode, int64(got.Image.DeferredPlaceholderCode), got.Image.HasDeferredPlaceholderCode)
	if got.Image.HasImageUploaded && (got.Image.ImageUploaded == 0 || got.Image.ImageUploaded == 1) {
		a.ownBool(&image.ImageUploaded, got.Image.ImageUploaded == 1, true)
	}
	a.ownString(&image.UploadValue, got.Image.UploadValue, got.Image.HasUploadValue)
	a.ownString(&image.UploadFilename, got.Image.UploadFilename, got.Image.HasUploadFilename)
	a.ownString(&image.UploadArchive, got.Image.UploadArchive, got.Image.HasUploadArchive)
	a.ownOptionalInt64(&image.ThumbnailResolution, int64(got.Image.ThumbnailResolution), got.Image.HasThumbnailResolution)
	a.ownOptionalInt64(&image.EmbeddedBitmapSelected, int64(got.Image.EmbeddedBitmapSelected), got.Image.HasEmbeddedBitmapSelected)
	a.ownString(&image.ImagePath, got.Image.ImagePath, got.Image.HasImagePath)
	a.ownOptionalInt64(&image.ImagePathVariableOI, int64(got.Image.ImagePathVariableOI), got.Image.HasImagePathVariable)
	if got.Image.HasImagePathLocation {
		a.ownOptionalInt64(&image.ImagePathLocationCode, int64(got.Image.ImagePathLocation), true)
		if label := imagePathLocationLabel(got.Image.ImagePathLocation); label != "" {
			a.ownString(&image.ImagePathLocation, label, true)
		}
	}
	a.ownOptionalInt64(&image.PickerCaptionVariableOI, int64(got.Image.PickerCaptionVariableOI), got.Image.HasPickerCaptionVariable)
	a.ownOptionalInt64(&image.PickerSelectionsVariableOI, int64(got.Image.PickerSelectionsVariableOI), got.Image.HasPickerSelectionsVariable)
	if got.Image.HasImageRecordFlag && (got.Image.ImageRecordFlag == 0 || got.Image.ImageRecordFlag == 1) {
		a.ownBool(&image.ImageRecordFlag, got.Image.ImageRecordFlag == 1, true)
	}
	a.ownOptionalInt64(&image.FittingVariableOI, int64(got.Image.FittingVariableOI), got.Image.HasFittingVariable)
	a.ownOptionalInt64(&image.AlignFrom, int64(got.Image.AlignFrom), got.Image.HasAlignFrom)
	a.ownOptionalInt64(&image.AlignFromVariableOI, int64(got.Image.AlignFromVariableOI), got.Image.HasAlignFromVariable)
	if got.Image.HasSnapBoundingBoxToImage && (got.Image.SnapBoundingBoxToImage == 0 || got.Image.SnapBoundingBoxToImage == 1) {
		a.ownBool(&image.SnapBoundingBoxToImage, got.Image.SnapBoundingBoxToImage == 1, true)
	}
	if got.Image.HasUseAspectRatio && (got.Image.UseAspectRatio == 0 || got.Image.UseAspectRatio == 1) {
		a.ownBool(&image.UseAspectRatio, got.Image.UseAspectRatio == 1, true)
	}
	a.ownOptionalInt64(&image.InitialWidth, int64(got.Image.InitialWidth), got.Image.HasImageRect)
	a.ownOptionalInt64(&image.InitialHeight, int64(got.Image.InitialHeight), got.Image.HasImageRect)
	if got.Image.HasImageRect {
		a.ownRect(&image.ImageRect, decodedRect(got.Image.ImageRect), true)
	}
	if got.Image.HasRotation {
		a.ownOptionalInt64(&image.Rotation, int64(got.Image.Rotation), true)
	}
	if got.Image.HasImageSizeAdjusted && (got.Image.ImageSizeAdjusted == 0 || got.Image.ImageSizeAdjusted == 1) {
		a.ownBool(&image.ImageSizeAdjusted, got.Image.ImageSizeAdjusted == 1, true)
	}
	a.ownOptionalInt64(&image.UpdatePreference, int64(got.Image.UpdatePreference), got.Image.HasUpdatePreference)
	a.ownAppearance(imageAppearanceFields(image), appearanceFromHeader(h))
	adaptComponentRect(h, a)
	adaptImageSettings(*got.Image, a, image)
	adaptImageBinary(*got.Image, a)
	image.ImageEntries = adaptImageEntries(got.Image.ImageEntries)
	// The availability flag is stored in the base header. The sequential reader
	// reads it there for every family.
	if h.AvailableObjectsListed == 0 || h.AvailableObjectsListed == 1 {
		image.AvailableObjectsListed = ReportedDecoded(h.AvailableObjectsListed == 1)
	} else {
		image.AvailableObjectsListed = ReportedUnknown[bool]("image in-available-objects value is not boolean")
	}
	a.result.Image = ReportedDecoded(*image)
}

func adaptImageEntries(elements []payload.ImageEntry) []DecodedContentImageEntry {
	if len(elements) == 0 {
		return nil
	}
	out := make([]DecodedContentImageEntry, 0, len(elements))
	for _, element := range elements {
		decoded := DecodedContentImageEntry{
			Match:   element.Match,
			Caption: element.Caption,
		}
		bitmapStatus, bitmapReason, bitmap := imageEntryBitmap(
			element.BitmapPresent, element.HasBitmap)
		decoded.BitmapPresent = reportedPointerState(bitmap, bitmapStatus, bitmapReason)
		defaultStatus, defaultReason, defaultValue := imageEntryBool(
			element.IsDefault, element.HasDefault, "image element default word is not Boolean")
		decoded.IsDefault = reportedPointerState(defaultValue, defaultStatus, defaultReason)
		uploadedStatus, uploadedReason, uploadedValue := imageEntryBool(
			element.Uploaded, element.HasUploaded, "image element uploaded word is not Boolean")
		decoded.Uploaded = reportedPointerState(uploadedValue, uploadedStatus, uploadedReason)
		binaryValue, binaryStatus, binaryReason := decodeImageEntryBinary(element.EmbeddedBitmap)
		decoded.Binary = reportedPointerState(binaryValue, binaryStatus, binaryReason)
		out = append(out, decoded)
	}
	return out
}

func imageEntryBitmap(raw int32, present bool) (string, string, *bool) {
	if !present {
		return "absent", "", nil
	}
	switch raw {
	case 0:
		value := true
		return "decoded", "", &value
	case 1:
		value := false
		return "decoded", "", &value
	default:
		return "unknown", "image element bitmap-presence word is not Boolean", nil
	}
}

func imageEntryBool(raw int32, present bool, reason string) (string, string, *bool) {
	if !present {
		return "absent", "", nil
	}
	switch raw {
	case 0:
		value := false
		return "decoded", "", &value
	case 1:
		value := true
		return "decoded", "", &value
	default:
		return "unknown", reason, nil
	}
}

func decodeImageEntryBinary(bitmap *payload.EmbeddedBitmap) (*DecodedContentBinary, string, string) {
	if bitmap == nil || len(bitmap.Bits) == 0 {
		return nil, "absent", "image element has no embedded bitmap"
	}
	decoded, reason := decodeStoredImageMetadata(bitmap.Bits)
	if reason != "" {
		return nil, "unknown", "the image element picture metadata envelope is not recognized: " + reason
	}
	sum := sha256.Sum256(bitmap.Bits)
	decoded.PayloadOffset = int64(bitmap.BitsAt)
	decoded.Bytes = int64(len(bitmap.Bits))
	decoded.SHA256 = hex.EncodeToString(sum[:])
	return decoded, "decoded", ""
}

// Image fitting codes as the image record stores them, with their
// maintain-filesize labels.
const (
	imageFittingNoResizing   int32 = 0
	imageFittingToObject     int32 = 1
	imageFittingProportional int32 = 2
)

// adaptImageSettings owns the placeholder, empty-placeholder, fitting and
// import fields.
func adaptImageSettings(img payload.ImageRecord, a *sequentialDecode, image *DecodedContentImage) {
	fitting := ""
	if img.HasFittingVariable && img.FittingVariableOI > 0 {
		fitting = "variable"
	} else {
		switch img.Fitting {
		case imageFittingNoResizing:
			fitting = "no-resizing"
		case imageFittingToObject:
			fitting = "fit-image-to-object"
		case imageFittingProportional:
			fitting = "fit-image-proportionally"
		}
	}
	switch {
	case !img.HasSettings || fitting == "" || !img.HasEmpty || img.Empty < 0 || img.Empty > 1 || img.PlaceholderVariableOI < 0:
		image.SettingsStatus = "unknown"
		image.SettingsReason = "image settings values are not recognized"
	default:
		image.SettingsStatus = "decoded"
		image.SettingsReason = ""
		a.ownInt64(&image.PlaceholderVariableOI,
			int64(img.PlaceholderVariableOI), img.HasPlaceholderVariable)

		a.ownBool(&image.IsEmptyPlaceholder, img.Empty == 1, true)
		a.ownString(&image.MaintainFilesize, fitting, true)
	}

	label := ""
	if img.HasImportType {
		label = variableEnumLabel("IMPORTTYPE", strconv.FormatInt(int64(img.ImportType), 10))
	}
	if label == "" {
		image.ImportStatus = "unknown"
		image.ImportReason = "image import type is not one the repository enum names"
		return
	}
	image.ImportStatus = "decoded"
	image.ImportReason = ""
	a.ownString(&image.ImportType, label, true)
}

func imagePathLocationLabel(code int32) string {
	switch code {
	case 0:
		return "user-specified-path"
	case 1:
		return "user-specified-variable"
	case 2:
		return "use-output-dir"
	default:
		return ""
	}
}

// adaptImageBinary owns the stored picture.
//
// An image that carries its own bitmap serializes it as a length-delimited block
// the reader crosses without interpreting. What is reported is strict metadata
// for the bounded image block: the byte count, the hash and the format-specific
// header fields. The bytes themselves stay out of describe output, because an
// embedded picture can be large. A DXF export may carry a transcoded copy rather
// than these bytes, so only the hash of the stored block is claimed.
func adaptImageBinary(img payload.ImageRecord, a *sequentialDecode) {
	if img.EmbeddedBitmap == nil || len(img.EmbeddedBitmap.Bits) == 0 {
		a.result.Binary = ReportedUnknown[DecodedContentBinary]("the image stores a reference to its picture rather than the picture")
		return
	}
	decoded, reason := decodeStoredImageMetadata(img.EmbeddedBitmap.Bits)
	if reason != "" {
		a.result.Binary = ReportedUnknown[DecodedContentBinary]("the stored picture metadata envelope is not recognized: " + reason)
		return
	}
	sum := sha256.Sum256(img.EmbeddedBitmap.Bits)
	decoded.PayloadOffset = int64(img.EmbeddedBitmap.BitsAt)
	decoded.Bytes = int64(len(img.EmbeddedBitmap.Bits))
	decoded.SHA256 = hex.EncodeToString(sum[:])
	a.result.Binary = ReportedDecoded(*decoded)
}

func decodeStoredImageMetadata(bits []byte) (*DecodedContentBinary, string) {
	if len(bits) >= 2 && bits[0] == 'B' && bits[1] == 'M' {
		return decodeBMPMetadata(bits)
	}
	if len(bits) >= 4 && bytes.Equal(bits[:4], []byte("LTRI")) {
		return decodeLTRIMetadata(bits)
	}
	return decodeJPEGMetadata(bits)
}

// decodeLTRIMetadata reads the fixed header of an LTRi image block.
// The enclosing image block length owns the remaining raster bytes, so this
// reader only interprets the bounded header at byte zero and does not search the
// opaque raster body.
func decodeLTRIMetadata(ltri []byte) (*DecodedContentBinary, string) {
	const headerBytes = 18
	if len(ltri) < headerBytes || !bytes.Equal(ltri[:4], []byte("LTRI")) {
		return nil, "LTRI header is not recognized"
	}

	bitsPerSample := int64(binary.LittleEndian.Uint16(ltri[8:10]))
	width := int64(binary.LittleEndian.Uint16(ltri[10:12]))
	height := int64(binary.LittleEndian.Uint16(ltri[12:14]))
	if bitsPerSample == 0 || width == 0 || height == 0 {
		return nil, "LTRI dimensions or sample depth are not recognized"
	}

	components := int64(1)
	if ltri[4]&0xf0 != 0 {
		components = 4
	}
	result := &DecodedContentBinary{
		MediaType:     "image/tiff",
		Width:         width,
		Height:        height,
		BitsPerSample: bitsPerSample,
		Components:    components,
	}
	if densityX := int64(binary.LittleEndian.Uint16(ltri[14:16])); densityX != 0 {
		result.DensityUnit = "dpi"
		result.DensityX = densityX
		result.DensityY = int64(binary.LittleEndian.Uint16(ltri[16:18]))
	}
	return result, ""
}

func imageAppearanceFields(image *DecodedContentImage) appearanceFields {
	return appearanceFields{
		prefix:          "image.",
		lockProportions: &image.LockProportions,
		dynamic:         &image.Dynamic,
		angle:           &image.CurrentAngle,
		angleUnit:       &image.CurrentAngleUnit,
		position:        &image.PositionRelativeToAbove,
		pen:             &image.Pen,
		penStyle:        &image.PenStyle,
		penColor:        &image.PenColor,
		penWidth:        &image.PenWidth,
		penWidthUnit:    &image.PenWidthUnit,
	}
}
