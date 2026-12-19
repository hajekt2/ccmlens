package payload

// Cursor reads forward through one payload. Errors are sticky: after the first
// failure every later read is a no-op returning the zero value, so a decoder
// can state a whole record's field order and check Err once at the end. This
// keeps a partially consumed record from being reported as decoded.
type Cursor struct {
	data              []byte
	at                int
	err               error
	stop              string
	rejectionCategory RejectionCategory
	width             CharWidth
	blockHeaders      bool
	objects           []*Object
	codecClassVisit   func(scope string, class *codecClass, version Version)
}
