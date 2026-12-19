package payload

import (
	"errors"
	"fmt"
)

// decodeImageRecord reads the image derived record. A read that keeps the field
// tree returns it with kept set; otherwise the record is projected as it is
// read.
func decodeImageRecord(c *Cursor, baseVersion int32, retain bool) (img ImageRecord, value codecValue, kept bool) {
	initiallyOK := c.Ok()
	if !initiallyOK {
		retain = true
	}
	RequireVersion(c, imageRecordCodec.versions, Version(baseVersion))
	// Check the leading version word before any resource is read.
	start := c.At()
	if c.Ok() && c.Remaining() >= 8 && c.PeekI32() == 0 {
		c.Seek(start + 4)
		caller := c.I32()
		if caller != embeddedBitmapDatabaseLeadVersion {
			c.FailWith(ErrVersion, fmt.Sprintf("%s: leading version word %d, expected %d", boundaryEmbeddedBitmapLead, caller, embeddedBitmapDatabaseLeadVersion))
			d := EmbeddedBitmap{LeadVersion: caller, Stopped: "an embedded bitmap's leading version word"}
			return ImageRecord{EmbeddedBitmap: &d, Stopped: d.Stopped}, codecValue{}, false
		}
		c.Seek(start)
	}
	context := databaseContext()
	context.TextVersion = Version(baseVersion)
	var elements []ImageEntry
	var elementStop string
	projection := imageRecordProjection{data: c.data}
	visit := codecVisitor(func(scope string, field *codecField, value codecProjectionValue, listItem bool) {
		if !retain {
			projection.observe(scope, field, value, listItem)
		}
		if listItem || scope != "Settings" || field.name != "ImageEntryCount" {
			return
		}
		count := int32(value.word)
		if count < 0 {
			c.Fail(ErrMismatch)
			return
		}
		if count == 0 {
			return
		}
		minimumElementBytes := int64(10)
		if baseVersion >= imageEntryUploadedBefore {
			minimumElementBytes = 6
		}
		if int64(count)*minimumElementBytes > int64(c.Remaining()) {
			elementStop = "image element count exceeds the remaining payload"
			c.Fail(ErrMismatch)
			return
		}
		for i := int32(0); i < count && c.Ok(); i++ {
			element := ReadImageEntry(c, baseVersion)
			elements = append(elements, element)
			if !c.Ok() {
				elementStop = element.Stopped
				if elementStop == "" {
					elementStop = "an image element"
				}
			}
		}
	})
	value = decodeCodecContext(c, &imageRecordCodec, 0, retain, visit, "", context)
	// A primitive string failure has no name of its own. Keep the cursor stop as
	// well as the public Stopped field; already-declared EmbeddedBitmap failures
	// and hand-read element failures keep their own diagnostics.
	if initiallyOK && c.Err() != nil && elementStop == "" {
		bitmapComplete := projection.img.EmbeddedBitmap == nil || projection.bitmapComplete
		if retain {
			bitmap := value.field("EmbeddedBitmap")
			bitmapComplete = bitmap == nil || bitmap.end != 0
		}
		var rejection *Rejection
		if bitmapComplete && errors.As(c.Err(), &rejection) &&
			(rejection.Field == "length-prefixed string body" || rejection.Field == "length-prefixed string encoding") {
			c.stop = ""
		}
	}
	if !retain {
		if !c.Ok() {
			// A short read projects the same declaration again on a separate
			// cursor with the field tree kept, so this cursor's diagnostics and
			// consumption stay unchanged.
			partial := NewWithWidth(c.data, c.Width())
			partial.Seek(start)
			img, _, _ := decodeImageRecord(partial, baseVersion, true)
			return img, codecValue{}, false
		}
		projection.img.ImageEntries = elements
		projection.img.End = c.At()
		return projection.img, codecValue{}, false
	}
	return projectImageRecord(&value, c, elements, elementStop), value, true
}

// Projection follows the declaration's active field order even after a short
// read. That keeps zero-valued Words, partial Has* flags, offset accounting and
// stop strings consistent without a second wire grammar.
func projectImageRecord(value *codecValue, c *Cursor, elements []ImageEntry, elementStop string) ImageRecord {
	if len(value.children) == 0 && !c.Ok() && c.Stop() != "" {
		return ImageRecord{Stopped: c.Stop()}
	}
	var img ImageRecord
	x := codecContext{version: value.version, effective: int32(value.version)}
	var project func([]codecField, *codecValue) bool
	project = func(fields []codecField, parent *codecValue) bool {
		for _, f := range fields {
			if elementStop != "" && f.name == "ImageUploaded" {
				img.Stopped = elementStop
				return false
			}
			if !x.enabled(f.conditions) {
				continue
			}
			v := parent.field(f.name)
			if v == nil {
				v = &codecValue{}
			}
			word, has := int32(v.word), v.end != 0
			if f.kind == codecGroup {
				if !project(f.fields, v) {
					return false
				}
				continue
			}
			switch f.name {
			case "Embedded":
				img.Embedded = word
				x.words = map[string]uint64{"Embedded": uint64(uint32(word))}
			case "EmbeddedBitmap":
				d := projectEmbeddedBitmap(v)
				img.EmbeddedBitmap = &d
				if !has {
					d.Stopped = "an embedded bitmap"
					if first := v.field("LeadVersion"); first == nil || first.end == 0 {
						d.Stopped = "an embedded bitmap's leading version word"
					}
					img.Stopped = d.Stopped
					return false
				}
			default:
				applyImageRecordField(&img, &f, projectionValue(*v), c.At())
				if img.Stopped != "" {
					img.Words = append(img.Words, word)
					return false
				}
			}
			if f.kind == codecU32 && f.name != "Embedded" && f.name != "ClickOn" && f.name != "DeferredPlaceholderCode" {
				img.Words = append(img.Words, word)
			}
		}
		return true
	}
	if project(imageRecordCodec.fields, value) && (c.Ok() || int32(value.version) > imageRecordEarlyAfter || int32(value.version) >= imageRecordPromptAfter) {
		img.End = c.At()
	}
	img.ImageEntries = elements
	if elementStop != "" {
		img.Stopped = elementStop
	}
	return img
}

// Shared successful-field projection for kept-tree and planned traversals.
func applyImageRecordField(img *ImageRecord, f *codecField, v codecProjectionValue, fallbackAt int) {
	word, has := int32(v.word), v.end != 0
	switch f.name {
	case "ClickOn":
		img.ClickOn, img.HasClickOn = word, has
	case "ClickLabel":
		img.ClickLabel, img.HasClickLabel = v.text.string(), has
	case "ImageName":
		img.ImageName, img.HasImageName = v.text.string(), has
	case "PickerVariableOI":
		img.PickerVariableOI, img.HasPickerVariable = word, has
	case "ThumbnailHeight":
		img.ThumbnailHeight = word
	case "ThumbnailWidth":
		img.ThumbnailWidth, img.HasThumbnail = word, has
	case "ImageEntryCount":
		img.ImageEntryCount, img.HasImageEntries = word, has
		img.ImageEntryCountOffset = v.start
		if v.start == 0 && v.end == 0 {
			img.ImageEntryCountOffset = fallbackAt
		}
		if word < 0 {
			img.Stopped = "a negative image element count"
			return
		}
	case "ImageUploaded":
		img.ImageUploaded, img.HasImageUploaded = word, has
	case "UploadValue":
		img.UploadValue, img.HasUploadValue = v.text.string(), has
	case "UploadFilename":
		img.UploadFilename, img.HasUploadFilename = v.text.string(), has
	case "UploadArchive":
		img.UploadArchive, img.HasUploadArchive = v.text.string(), has
	case "ThumbnailResolution":
		img.ThumbnailResolution, img.HasThumbnailResolution = word, has
	case "PlaceholderVariableOI":
		img.PlaceholderVariableOI, img.HasPlaceholderVariable = word, has
	case "EmbeddedBitmapSelected":
		img.EmbeddedBitmapSelected, img.HasEmbeddedBitmapSelected = word, has
	case "Empty":
		img.Empty, img.HasEmpty = word, has
	case "Fitting", "LaterFitting":
		img.Fitting, img.HasFitting, img.HasSettings = word, has, has
	case "Rotation":
		img.Rotation, img.HasRotation = word, has
	case "ImagePath":
		img.ImagePath, img.HasImagePath = v.text.string(), has
	case "ImagePathVariableOI":
		img.ImagePathVariableOI, img.HasImagePathVariable = word, has
	case "ImagePathLocation":
		img.ImagePathLocation, img.HasImagePathLocation = word, has
	case "PickerCaptionVariableOI":
		img.PickerCaptionVariableOI, img.HasPickerCaptionVariable = word, has
	case "PickerSelectionsVariableOI":
		img.PickerSelectionsVariableOI, img.HasPickerSelectionsVariable = word, has
	case "ImageRecordFlag":
		img.ImageRecordFlag, img.HasImageRecordFlag = word, has
	case "FittingVariableOI":
		img.FittingVariableOI, img.HasFittingVariable = word, has
	case "AlignFrom":
		img.AlignFrom, img.HasAlignFrom = word, has
	case "AlignFromVariableOI":
		img.AlignFromVariableOI, img.HasAlignFromVariable = word, has
	case "SnapBoundingBoxToImage":
		img.SnapBoundingBoxToImage, img.HasSnapBoundingBoxToImage = word, has
	case "UseAspectRatio":
		img.UseAspectRatio, img.HasUseAspectRatio = word, has
	case "InitialWidth":
		img.InitialWidth = word
	case "InitialHeight":
		img.InitialHeight = word
	case "RectLeft":
		img.ImageRect.Left = word
	case "RectTop":
		img.ImageRect.Top = word
	case "RectRight":
		img.ImageRect.Right = word
	case "RectBottom":
		img.ImageRect.Bottom, img.HasImageRect = word, has
	case "ImportType":
		img.ImportType, img.HasImportType = word, has
	case "ImageSizeAdjusted":
		img.ImageSizeAdjusted, img.HasImageSizeAdjusted = word, has
	case "DeferredPlaceholderCode":
		img.DeferredPlaceholderCode, img.HasDeferredPlaceholderCode = word, has
		img.DeferredPlaceholderCodeOffset = v.start
		if v.start == 0 && v.end == 0 {
			img.DeferredPlaceholderCodeOffset = fallbackAt
		}
	case "UpdatePreference":
		img.UpdatePreference, img.HasUpdatePreference = word, has
	}
}
