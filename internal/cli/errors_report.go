package cli

import (
	"io"

	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// ReportError writes a failure and returns the process exit code.
//
// It goes to standard error, never to standard output. The contract is that a
// JSON document on stdout means the command succeeded, and consumers rely on
// it: a caller that pipes stdout into a decoder must not suddenly receive an
// error document where a payload belongs. Asking for JSON changes the shape of
// the failure, not the stream it arrives on.
//
// The document is one line, and it is the last thing written. Standard error
// also carries the logger's human diagnostics and any repository-version
// advisory, so an indented document interleaved among them could not be found
// again. One line makes "decode the last line of standard error" a rule a
// consumer can rely on.
func ReportError(stderr io.Writer, executed *cobra.Command, err error, info version.Info, rawArgs []string) int {
	code := ExitCode(err)
	if err == nil {
		return 0
	}
	message := redactFailure(executed, err.Error())
	if !wantsJSONError(executed, rawArgs) {
		if _, writeErr := io.WriteString(stderr, message+"\n"); writeErr != nil {
			return ExitInternal
		}
		return code
	}

	detail := ErrorDetail{
		Category: ErrorCategory(code),
		ExitCode: code,
		Command:  commandPath(executed),
		Message:  message,
	}
	if writeErr := writeCompactPayload(stderr, KindError, detail, info.Complete()); writeErr != nil {
		// Reporting the failure failed. Say something rather than exit silently.
		_, _ = io.WriteString(stderr, message+"\n")
	}
	return code
}
