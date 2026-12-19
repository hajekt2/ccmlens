package payload

// The stored editable-properties record is the small nested object carried by
// the message outer block 103. It is a base-100 object containing the live
// editable-property OI, an EDITABLE_PROPERTY identifier, and closed by the
// archive terminator.
type StoredLiveControlProperties struct {
	Version            Version
	EditablePropertyOI int32
}

// StoredLiveControlPropertiesBase is the class base of the stored
// editable-properties record.
const StoredLiveControlPropertiesBase int32 = 100

// ReadStoredLiveControlProperties reads the nested block-103 object from byte zero of
// its bounded body and consumes its own terminator when the version carries
// one. Version 100 predates the terminator but still carries the property OI
// word; version 101 adds the terminator.
func ReadStoredLiveControlProperties(c *Cursor) StoredLiveControlProperties {
	obj := ReadObject(c, StoredLiveControlPropertiesBase)
	RequireVersion(c, StoredLiveControlPropertiesVersions, obj.Version)
	out := StoredLiveControlProperties{
		Version:            obj.Version,
		EditablePropertyOI: c.I32(),
	}
	obj.End()
	return out
}
