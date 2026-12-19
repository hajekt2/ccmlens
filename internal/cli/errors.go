package cli

import (
	"fmt"
)

const (
	ExitInternal    = 1
	ExitUsage       = 2
	ExitOperational = 3
	ExitTimeout     = 4
	// ExitGate reports that a --fail-on flag matched the content of a result the
	// command produced successfully.
	//
	// It is a separate code because it is a separate thing. The command did its
	// work and wrote its payload; the gate is a verdict on that payload, not a
	// failure to produce it. Reusing an error code would tell a caller the run
	// failed, and would contradict the contract's guarantee that a JSON payload
	// on standard output means the command succeeded.
	ExitGate = 5
	// ExitNotFound means the source was read but the requested object did not
	// exist in the selected scope. It is distinct from an operational read
	// failure so automation does not turn missing data into emptiness.
	ExitNotFound = 7
)

type codedError struct {
	code int
	err  error
}

func (e codedError) Error() string { return e.err.Error() }
func (e codedError) Unwrap() error { return e.err }

func usageError(err error) error {
	if err == nil {
		return nil
	}
	return codedError{code: ExitUsage, err: err}
}

func usageErrorf(format string, args ...any) error {
	return usageError(fmt.Errorf(format, args...))
}

// gateErrorf reports that a --fail-on flag matched. The payload has already been
// written by the time this is returned, and it stays valid.
func gateErrorf(format string, args ...any) error {
	return codedError{code: ExitGate, err: fmt.Errorf(format, args...)}
}
