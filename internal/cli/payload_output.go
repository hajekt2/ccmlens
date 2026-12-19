package cli

import (
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// writePayload writes one enveloped payload after checking that the value is
// the type the kind publishes a schema for.
//
// The registry in contract.go binds a kind to a type, and the schemas are
// generated from that binding. Nothing else makes the binding true: a command
// could pass a different value under the same kind and every check would stay
// green, because the registry would not change and a schema would still be
// produced. The result would be a published contract for a shape nothing
// writes, which is the one failure this whole surface exists to prevent.
//
// So the write path itself checks. Every command goes through here, and a
// mismatch fails the command rather than emitting a document no schema
// describes.
func writePayload(w io.Writer, format string, kind output.Kind, value any, table output.Table, generator version.Info) error {
	if err := checkPayloadType(kind, value); err != nil {
		return err
	}
	return output.Write(w, format, kind, value, table, generator)
}

// These are the answers the note is owed. The write path reaches them through an
// interface, so a renamed or dropped AnswerBound method would silence the note
// with no build failure and no failing call site; naming the payload types here is
// the check that fails instead, and it is one line per bounded answer rather than a
// list a command has to be added to.
var (
	_ output.Bounded = exstream.WhereUsed{}
	_ output.Bounded = exstream.VariableSearchResult{}
	_ output.Bounded = objectListResult{}
	_ output.Bounded = objectSearchResult{}
)

// writeBoundedAnswer writes one answer and, for the formats that carry no bound
// fields, says on standard error where the answer stopped.
//
// JSON needs nothing extra: its bound fields are the published contract, and a
// connector reads `truncated` or `has_more` beside the rows. The other formats
// this command renders - table, CSV and Markdown - print the rows and no bound,
// so a reader of a table sees 1,000 used-by entries and cannot tell whether more
// exist. This writes the same answer to standard output byte for byte and states
// the bound once on standard error, keyed on what the payload itself reports
// rather than on a list of the commands that page.
//
// A note that cannot be written does not fail the command: the document is
// already on standard output, and a diagnostic cannot change a published exit
// code or turn a successful answer into a failure.
func writeBoundedAnswer(cmd *cobra.Command, format string, kind output.Kind, value any, table output.Table, generator version.Info) error {
	if err := writePayload(cmd.OutOrStdout(), format, kind, value, table, generator); err != nil {
		return err
	}
	if strings.EqualFold(format, "json") {
		return nil
	}
	bounded, ok := value.(output.Bounded)
	if !ok {
		return nil
	}
	entries, noun, stopped := bounded.AnswerBound()
	if !stopped {
		return nil
	}
	output.WriteBoundedNote(cmd.ErrOrStderr(), entries, noun)
	return nil
}

// writeCompactPayload is writePayload for the single-line form used on standard
// error. The check is the same, because an error document is a published shape
// like any other.
func writeCompactPayload(w io.Writer, kind output.Kind, value any, generator version.Info) error {
	if err := checkPayloadType(kind, value); err != nil {
		return err
	}
	return output.WriteCompactJSON(w, kind, value, generator)
}

func checkPayloadType(kind output.Kind, value any) error {
	payload, err := PayloadFor(kind)
	if err != nil {
		return err
	}
	written := reflect.TypeOf(value)
	if written == payload.Type {
		return nil
	}
	return fmt.Errorf(
		"internal: kind %q publishes the schema for %s, but the command wrote %s; "+
			"update the registry in internal/cli/contract.go and regenerate the published schemas",
		kind, payload.Type, written)
}
