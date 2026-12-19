package cli

// typedInputError never quotes an untrusted key, value or decoder error. The
// containing canonical path plus property ordinal/offset locate unknown keys.
type typedInputError struct {
	Code     string
	Path     string
	Property int
	Offset   int64
}

func (e *typedInputError) Error() string {
	switch e.Code {
	case "unsupported_request_version":
		return "The requested input version is not supported."
	case "unknown_input_field":
		return "An input property is not supported at this location."
	case "duplicate_input_field":
		return "An input property is repeated at this location."
	case "missing_input_field":
		return "A required input property is missing at this location."
	default:
		return "The request is not valid at this location."
	}
}
