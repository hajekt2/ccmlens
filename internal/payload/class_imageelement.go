package payload

// ImageEntry is one image-element record nested in an image's image array.
//
// Its field order is the stored layout.
type ImageEntry struct {
	// BitmapPresent is the presence word for the nested bitmap. A zero word
	// means the nested bitmap follows.
	BitmapPresent  int32
	HasBitmap      bool
	EmbeddedBitmap *EmbeddedBitmap

	Match       string
	HasMatch    bool
	Caption     string
	HasCaption  bool
	IsDefault   int32
	HasDefault  bool
	Uploaded    int32
	HasUploaded bool

	Stopped string
	End     int
}

// imageEntryUploadedBefore is the version gate for the uploaded word, which
// older image-element versions do not store.
const imageEntryUploadedBefore int32 = -0x83

// ReadImageEntry reads one complete image-element record at the cursor. The nested bitmap, when present, is the same bitmap record used by
// the parent image and is bounded by its own two declared byte lengths.
func ReadImageEntry(c *Cursor, baseVersion int32) ImageEntry {
	var element ImageEntry
	element.BitmapPresent = c.I32()
	element.HasBitmap = c.Err() == nil
	if element.HasBitmap && element.BitmapPresent == 0 {
		bitmap := ReadEmbeddedBitmap(c, baseVersion, embeddedBitmapDatabaseLeadVersion)
		element.EmbeddedBitmap = &bitmap
		if c.Err() != nil {
			element.Stopped = bitmap.Stopped
			if element.Stopped == "" {
				element.Stopped = "an image element bitmap"
			}
			return element
		}
	}

	element.Match = c.Text()
	element.HasMatch = c.Err() == nil
	element.Caption = c.Text()
	element.HasCaption = c.Err() == nil
	element.IsDefault = c.I32()
	element.HasDefault = c.Err() == nil
	if baseVersion < imageEntryUploadedBefore {
		element.Uploaded = c.I32()
		element.HasUploaded = c.Err() == nil
	}
	if c.Err() != nil {
		element.Stopped = "an image element field"
		return element
	}
	element.End = c.At()
	return element
}
