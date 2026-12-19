package payload

// SubscribeEntry is one entry of a drawing object's subscribe list, the
// counted list at the end of the base record.
//
// The entries are an array of 32-byte records. The field names follow the
// stored member order.
//
// The record is read rather than skipped because it is the first
// variable-length thing after the reference name: each entry carries a string,
// so a payload with entries pushes every later field along by an amount nothing
// else declares.

// SubscribeBase is the class base for a subscribe entry.
const SubscribeBase int32 = 100

// subscribeVersioned is the first version that carries a version word.
//
// Below it there is no version word at all, and the first thing in the record
// is Disable. The reader tells the two apart by value: Disable is a boolean, so
// a word of 101 or more can only be a version. An unversioned record carries no
// terminator: a terminator is present only once the version exceeds the class
// base.
const subscribeVersioned int32 = 101

// A SubscribeEntry is one subscribe record.
type SubscribeEntry struct {
	Version Version
	// Disable is the entry's flag. In an unversioned record it is the first word
	// in the stream, and the version word is taken as the class base.
	Disable int32
	// Action is an enumerator whose members are not established.
	Action int32
	// Name is the entry's string.
	Name string
}

// ReadSubscribeEntry reads one subscribe record and leaves the cursor after it.
func ReadSubscribeEntry(c *Cursor) SubscribeEntry {
	var e SubscribeEntry
	obj := ReadObject(c, SubscribeBase)
	if int32(obj.Version) < subscribeVersioned {
		// No version word: what was read as one is Disable.
		e.Version = Version(SubscribeBase)
		e.Disable = int32(obj.Version)
		obj.Version = e.Version
	} else {
		e.Version = obj.Version
		RequireVersion(c, SubscribeVersions, obj.Version)
		e.Disable = c.I32()
	}
	e.Action = c.I32()
	e.Name = c.Text()
	obj.End()
	return e
}
