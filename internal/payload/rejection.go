package payload

import (
	"errors"
	"fmt"
)

// RejectionCategory distinguishes format invalidity from incomplete coverage
// and deliberate reader policies. These are not interchangeable diagnoses.
type RejectionCategory string

const (
	NativeRejection     RejectionCategory = "native rejection"
	UnsupportedGrammar  RejectionCategory = "unsupported grammar"
	BoundedReaderSafety RejectionCategory = "bounded-reader safety"
	UnresolvedReference RejectionCategory = "unresolved reference"
	ResourcePolicy      RejectionCategory = "resource policy"
)

// Rejection retains the underlying sentinel for errors.Is and the byte offset
// at which the reader detected the failure. Field is a record or block label.
type Rejection struct {
	Category RejectionCategory
	Offset   int
	Field    string
	Cause    error
}

func (r *Rejection) Error() string {
	return fmt.Sprintf("%s at byte %d: %s: %v", r.Category, r.Offset, r.Field, r.Cause)
}
func (r *Rejection) Unwrap() error { return r.Cause }

// RejectionCategory reports an explicit diagnosis, or the category of an
// unchanged primitive failure. Empty means no error or an uncategorized reader.
func (c *Cursor) RejectionCategory() RejectionCategory {
	if c.rejectionCategory != "" {
		return c.rejectionCategory
	}
	var rejection *Rejection
	if errors.As(c.Err(), &rejection) {
		return rejection.Category
	}
	if errors.Is(c.Err(), ErrVersion) {
		return UnsupportedGrammar
	}
	if errors.Is(c.Err(), ErrExtendedLength) {
		return BoundedReaderSafety
	}
	if errors.Is(c.Err(), ErrShort) {
		return NativeRejection
	}
	return ""
}

func (c *Cursor) reject(category RejectionCategory, field string, cause error) {
	if c.Ok() {
		r := &Rejection{Category: category, Offset: c.At(), Field: field, Cause: cause}
		stop := ""
		if category == UnsupportedGrammar {
			stop = r.Error()
		}
		c.FailWith(r, stop)
	}
}

func (c *Cursor) wrapRejection(category RejectionCategory, field string, cause error, stop string) {
	if cause == nil {
		return
	}
	r := &Rejection{Category: category, Offset: c.At(), Field: field, Cause: cause}
	c.err = r
	if c.stop == "" {
		if stop != "" {
			c.stop = stop
		} else {
			c.stop = r.Error()
		}
	}
}
