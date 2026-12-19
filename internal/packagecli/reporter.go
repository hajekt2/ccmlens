package packagecli

import (
	"fmt"
	"io"
	"strings"

	pubformat "github.com/hajekt2/ccmlens/internal/pub"
)

// reporter writes a command's failures in the shape the caller asked for.
//
// Standard output stays reserved for the report or the diff, so a failure is
// written to standard error whichever shape it takes. Asking for JSON changes
// what a failure looks like, not where it arrives: a caller that pipes stdout
// into a decoder must never receive an error document where a package report
// belongs.
type reporter struct {
	stderr io.Writer
	asJSON bool
}

func newReporter(stderr io.Writer, args []string) *reporter {
	return &reporter{stderr: stderr, asJSON: requestedFormat(args) == "json"}
}

// newJSONReporter is for a command whose only output shape is JSON, where the
// caller cannot ask for text and a text failure would be the one line in the
// stream a decoder could not read.
func newJSONReporter(stderr io.Writer) *reporter {
	return &reporter{stderr: stderr, asJSON: true}
}

// fail reports an error and returns the exit code, so a call site reads as one
// statement rather than as a write followed by a return that could drift from
// it.
func (r *reporter) fail(exitCode int, format string, args ...any) int {
	message := fmt.Sprintf(format, args...)
	if !r.asJSON {
		fmt.Fprintf(r.stderr, "error: %s\n", message)
		return exitCode
	}
	// Always one line, whatever --compact says about standard output. Standard
	// error also carries warnings, so an indented document interleaved among
	// them could not be found again.
	// One line makes "decode the last line of standard error" a rule a consumer
	// can rely on.
	document, err := pubformat.EncodeErrorDocument(pubformat.NewErrorDocument(exitCode, message), true)
	if err != nil {
		// Reporting the failure failed. Say something rather than exit silently.
		fmt.Fprintf(r.stderr, "error: %s\n", message)
		return exitCode
	}
	fmt.Fprint(r.stderr, document)
	return exitCode
}

// requestedFormat reads the effective --format out of the raw arguments.
//
// The reporter has to know the requested shape before the flags are parsed,
// because an unparseable argument list is itself one of the failures it reports,
// and a caller passing bad arguments is exactly the caller that wants a
// machine-readable answer.
//
// It follows the same rules as splitArgs rather than scanning for a substring,
// so its answer matches what the real parse would have concluded: only
// dash-prefixed tokens are flags, "--" ends them, a value-taking flag consumes
// the token after it, and the last --format wins. Getting any of those wrong
// means a run reports its failure in a shape the caller did not ask for.
func requestedFormat(args []string) string {
	format := ""
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch {
		case name == "format" && hasValue:
			format = strings.ToLower(value)
		case name == "format":
			if index+1 < len(args) {
				index++
				format = strings.ToLower(args[index])
			}
		case valueFlags[name] && !hasValue:
			// Its value is the next token, not a flag of its own.
			index++
		}
	}
	return format
}
