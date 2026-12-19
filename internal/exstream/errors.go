package exstream

import (
	"errors"
	"fmt"
)

// NotFoundError means the source was read successfully but the requested
// object was absent from the selected version scope.
type NotFoundError struct {
	Message string
}

func (e NotFoundError) Error() string { return e.Message }

func notFoundf(format string, args ...any) error {
	return NotFoundError{Message: fmt.Sprintf(format, args...)}
}

// IsNotFound reports whether an error means a successful source read found no
// requested object. It stays distinct from connection and parsing failures.
func IsNotFound(err error) bool {
	var target NotFoundError
	return errors.As(err, &target)
}
