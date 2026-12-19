package rowstore

import (
	"errors"
)

type ErrorClass string

const (
	ErrorNotFound     ErrorClass = "not-found"
	ErrorConstraint   ErrorClass = "constraint-violation"
	ErrorUnsupported  ErrorClass = "unsupported"
	ErrorTransient    ErrorClass = "transient"
	ErrorUnclassified ErrorClass = "unclassified"
)

type StoreError struct {
	Class ErrorClass
	Op    string
	Table string
	Err   error
}

func (err *StoreError) Error() string {
	message := string(err.Class)
	if err.Op != "" {
		message = err.Op + ": " + message
	}
	if err.Table != "" {
		message += " on " + err.Table
	}
	if err.Err != nil {
		message += ": " + err.Err.Error()
	}
	return message
}

func (err *StoreError) Unwrap() error { return err.Err }

func IsClass(err error, class ErrorClass) bool {
	var storeErr *StoreError
	return errors.As(err, &storeErr) && storeErr.Class == class
}
