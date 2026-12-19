package payload

// ReadContext carries state that is not stored in a paragraph.
// TextVersion is the enclosing text-body version, not the paragraph-value
// version. ParentVersion is the immediate class version for records whose own
// version word is conditional on the record that holds them. Form 3 is the
// repository form of drawing objects.
type ReadContext struct {
	TextVersion   Version
	ParentVersion Version
	Form          int32
}

const DatabaseForm int32 = 3

func databaseContext() ReadContext {
	return ReadContext{Form: DatabaseForm}
}
