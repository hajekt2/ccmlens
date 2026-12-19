package output

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/hajekt2/ccmlens/internal/version"
)

const JSONSchemaVersion = 2

// Kind names the payload carried under "data".
//
// A consumer that reads a document from a pipe, a file, or a queue did not
// necessarily run the command that produced it, so the shape of "data" has to
// be discoverable from the document rather than from the invocation. The kind
// is also the key the committed schemas are published under: every value here
// has a file in schemas/design-cli, and internal/cli/contract.go is the
// registry that keeps the two in step.
type Kind string

type JSONEnvelope struct {
	SchemaVersion int          `json:"schema_version"`
	Kind          Kind         `json:"kind"`
	Generator     version.Info `json:"generator"`
	Data          any          `json:"data"`
}

type Table struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

type IndentedJSONWriter interface {
	WriteIndentedJSON(io.Writer, string, string) error
}

// Bounded is implemented by an answer whose lists can stop at a bound.
//
// A bounded answer prints a page or a capped list. JSON carries that fact in the
// bound fields themselves, `truncated` or `has_more`; a table, a CSV and a
// Markdown table render rows and nothing else, so the same answer prints there
// looking complete when it is not. The note below is how a reader of those three
// formats learns the answer stopped, and it is stated from the payload's own
// bound fields so the note and the document cannot disagree.
//
// The shape is primitives rather than a type from this package, which is how a
// repository read model can answer for its own bound without importing the
// rendering layer, the same arrangement `WriteIndentedJSON` already uses.
//
// entries counts what the answer printed and noun names those entries the way
// the command names them, such as "used-by entries" or "objects", so the number
// is never read as a count of something else the same answer also names. stopped
// says whether this answer stopped: one that printed everything claims nothing,
// which is how one write path serves bounded and complete answers alike without a
// list of the commands that page.
type Bounded interface {
	AnswerBound() (entries int, noun string, stopped bool)
}

// WriteBoundedNote writes the one line that says where a bounded answer stopped.
//
// It goes to standard error because standard output carries exactly one document
// in the requested format: a footer line there would be read as another row, and
// a connector piping CSV would have to strip it. Diagnostic text is free here,
// while the document's bytes are a published contract.
func WriteBoundedNote(w io.Writer, entries int, noun string) error {
	_, err := fmt.Fprintf(w, "note: this answer is truncated: %d %s listed, more remain\n", entries, noun)
	return err
}

// WriteCompactJSON writes one envelope on a single line.
//
// It exists for standard error, where the envelope shares the stream with human
// diagnostics. An indented document interleaved with log records cannot be
// found again by a consumer; a single line can, which is what makes "the last
// line of standard error" a rule worth documenting.
func WriteCompactJSON(w io.Writer, kind Kind, value any, generator version.Info) error {
	encoded, err := json.Marshal(JSONEnvelope{
		SchemaVersion: JSONSchemaVersion,
		Kind:          kind,
		Generator:     generator.Complete(),
		Data:          value,
	})
	if err != nil {
		return err
	}
	_, err = w.Write(append(encoded, '\n'))
	return err
}

func Write(w io.Writer, format string, kind Kind, value any, table Table, generator version.Info) error {
	switch strings.ToLower(format) {
	case "json":
		if streamer, ok := value.(IndentedJSONWriter); ok {
			generatorJSON, err := json.MarshalIndent(generator.Complete(), "  ", "  ")
			if err != nil {
				return err
			}
			kindJSON, err := json.Marshal(kind)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "{\n  \"schema_version\": %d,\n  \"kind\": %s,\n  \"generator\": %s,\n  \"data\": ",
				JSONSchemaVersion, kindJSON, generatorJSON); err != nil {
				return err
			}
			if err := streamer.WriteIndentedJSON(w, "  ", "  "); err != nil {
				return err
			}
			_, err = io.WriteString(w, "\n}\n")
			return err
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(JSONEnvelope{
			SchemaVersion: JSONSchemaVersion,
			Kind:          kind,
			Generator:     generator.Complete(),
			Data:          value,
		})
	case "csv":
		return writeCSV(w, table)
	case "markdown":
		return writeMarkdown(w, table)
	case "html":
		return errHTMLNotRendered
	default:
		return writeTable(w, table)
	}
}

// errHTMLNotRendered is what --output html means for a command that has no HTML
// rendering: a refusal, rather than a table under another name. The one thing a
// format option must not do is produce a different format without saying so,
// and there is no table-as-HTML here. app diff and app state have renderings of
// their own and do not come through here.
var errHTMLNotRendered = errors.New("--output html renders a review page and is accepted by app diff and app state only")

// WriteTabular renders a table or a CSV and nothing else.
//
// It exists for a command whose JSON form is not an envelope payload. The
// design-state document is one: it carries its own schema version, kind, and
// tool version, both CLIs emit it in exactly the same shape so that either can
// read the other's file, and it is produced and validated by
// internal/designstate rather than by the payload registry here.
//
// It writes no envelope and names no kind, so it must never be used for JSON. A
// JSON document written from here would carry no kind and no published schema,
// which is the one failure the registry and writePayload exist to prevent. Pass
// "csv" for CSV; anything else renders the table.
func WriteTabular(w io.Writer, format string, table Table) error {
	switch strings.ToLower(format) {
	case "csv":
		return writeCSV(w, table)
	case "markdown":
		return writeMarkdown(w, table)
	case "html":
		return errHTMLNotRendered
	default:
		return writeTable(w, table)
	}
}

func writeTable(w io.Writer, table Table) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, strings.Join(table.Columns, "\t")); err != nil {
		return err
	}
	for _, row := range table.Rows {
		if _, err := fmt.Fprintln(tw, strings.Join(row, "\t")); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// writeMarkdown renders the same table as a Markdown table.
//
// It is what --output markdown means for a command that has no rendering of its
// own: the command's data, in the format a pull request or a wiki takes. The
// diff commands do have one, and render the review document instead.
//
// Every cell is escaped rather than trusted. A pipe in a value would open a
// column and a newline would end the row, and both appear in design data.
func writeMarkdown(w io.Writer, table Table) error {
	cells := strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ")
	render := func(row []string) error {
		rendered := make([]string, 0, len(row))
		for _, cell := range row {
			if cell == "" {
				cell = " "
			}
			rendered = append(rendered, cells.Replace(cell))
		}
		_, err := fmt.Fprintf(w, "| %s |\n", strings.Join(rendered, " | "))
		return err
	}
	if err := render(table.Columns); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "|%s\n", strings.Repeat(" --- |", len(table.Columns))); err != nil {
		return err
	}
	for _, row := range table.Rows {
		if err := render(row); err != nil {
			return err
		}
	}
	return nil
}

func writeCSV(w io.Writer, table Table) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(table.Columns); err != nil {
		return err
	}
	for _, row := range table.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
