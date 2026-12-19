package pub

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
)

// ErrorSchemaVersion is the compatibility boundary for the error document. It
// is independent of the report and diff versions: an error is its own document
// kind, and the three evolve for different reasons.
const ErrorSchemaVersion = 1

// ErrorKind names the document so a caller can tell a failure from a report
// without inspecting which fields happen to be present.
const ErrorKind = "error"

// The error categories, one per exit code this CLI fails with.
//
// A category exists so a caller can branch on the kind of failure without
// reading the message. That only holds while every failing exit code maps to a
// category that names it: an unreadable package may simply be a path that is not
// there yet, and a caller told to branch on the category cannot tell that apart
// from another failure if both say operational.
const (
	ErrorCategoryUsage       = "usage"
	ErrorCategoryOperational = "operational"
)

// ErrorDocument is a failed run, written to standard error.
//
// It is flat and self-identifying for the same reason a stored report is: a
// caller reading a captured stream has the document and not the process, so the
// exit code travels inside it rather than only beside it.
type ErrorDocument struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
	ToolVersion   string `json:"tool_version"`
	// Category is derived from the exit code, so the two cannot disagree.
	Category string `json:"category"`
	ExitCode int    `json:"exit_code"`
	Message  string `json:"message"`
}

// NewErrorDocument builds the document for an exit code and message.
func NewErrorDocument(exitCode int, message string) ErrorDocument {
	return ErrorDocument{
		SchemaVersion: ErrorSchemaVersion,
		Kind:          ErrorKind,
		ToolVersion:   buildinfo.Version,
		Category:      ErrorCategory(exitCode),
		ExitCode:      exitCode,
		Message:       message,
	}
}

// EncodeErrorDocument renders the document the way the CLI's other JSON is
// rendered, so one decoder reads all of it.
func EncodeErrorDocument(document ErrorDocument, compact bool) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return "", fmt.Errorf("encode the error document: %w", err)
	}
	return out.String(), nil
}
