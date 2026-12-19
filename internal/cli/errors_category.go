package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
)

// ErrorCategory names an exit code. The mapping is one-to-one so that a
// consumer can branch on either and get the same answer.
func ErrorCategory(code int) string {
	switch code {
	case ExitUsage:
		return ErrorCategoryUsage
	case ExitOperational:
		return ErrorCategoryOperational
	case ExitTimeout:
		return ErrorCategoryTimeout
	case ExitGate:
		return ErrorCategoryGate
	case ExitNotFound:
		return ErrorCategoryNotFound
	default:
		return ErrorCategoryInternal
	}
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return ExitTimeout
	}
	if exstream.IsNotFound(err) {
		return ExitNotFound
	}
	var coded codedError
	if errors.As(err, &coded) {
		return coded.code
	}
	message := err.Error()
	for _, prefix := range []string{
		"unknown command ",
		"unknown flag: ",
		"flag needs an argument: ",
		"required flag(s) ",
		"accepts ",
		"requires ",
	} {
		if strings.HasPrefix(message, prefix) {
			return ExitUsage
		}
	}
	return ExitOperational
}
