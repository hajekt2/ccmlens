package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/jsonschema"
)

// contractCommandName serves the JSON contract from the binary itself.
//
// A consumer that pins to a build should be able to ask that build what it
// writes, rather than trusting that whichever checkout is at hand matches the
// binary in use. It reads no package and needs no arguments beyond the kind.
const contractCommandName = "contract"

func runContract(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	flags := flag.NewFlagSet(buildinfo.PackageTool+" contract", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: "+buildinfo.PackageTool+` contract list
       `+buildinfo.PackageTool+` contract show <kind>

Describe the JSON this CLI writes.

A report, a diff, and a design state are separate documents with separate
version lines. Each one names itself in "kind" and states its own
"schema_version", so a stored file is identified rather than guessed at from the
fields that happen to be present.

The schemas are JSON Schema 2020-12, generated from the types this build
serializes, and are also committed under schemas/. They stay open to unknown
properties on purpose: a minor release may add optional fields, and a consumer
must ignore what it does not recognize.
`)
	}
	if err := flags.Parse(flagArgs); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if len(positional) == 0 {
		flags.Usage()
		return 2
	}

	switch positional[0] {
	case "list":
		if len(positional) > 1 {
			return errorReport.fail(2, "contract list takes no arguments")
		}
		return listContracts(stdout, errorReport)
	case "show":
		if len(positional) != 2 {
			return errorReport.fail(2, "contract show needs exactly one kind")
		}
		return showContract(positional[1], stdout, errorReport)
	default:
		return errorReport.fail(2, "unknown contract subcommand %q; expected list or show", positional[0])
	}
}

// contractDocument is one document this build writes, with the path its schema
// is committed at. The path is per document rather than one prefix because the
// design state is not a package-CLI document: both CLIs emit it, which is the
// whole point of it, so it is published on its own line under schemas/.
type contractDocument struct {
	kind        string
	file        string
	description string
	schema      *jsonschema.Schema
}

func listContracts(stdout io.Writer, errorReport *reporter) int {
	documents, err := contractDocuments()
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	writer := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "KIND\tSCHEMA_FILE\tDESCRIPTION")
	for _, document := range documents {
		fmt.Fprintf(writer, "%s\t%s\t%s\n", document.kind, document.file, firstLine(document.description))
	}
	if err := writer.Flush(); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	return 0
}

func showContract(kind string, stdout io.Writer, errorReport *reporter) int {
	documents, err := contractDocuments()
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	for _, document := range documents {
		if document.kind != kind {
			continue
		}
		encoded, encodeErr := jsonschema.Encode(document.schema)
		if encodeErr != nil {
			return errorReport.fail(1, "%v", encodeErr)
		}
		if _, writeErr := stdout.Write(encoded); writeErr != nil {
			return errorReport.fail(1, "%v", writeErr)
		}
		return 0
	}
	return errorReport.fail(2, "unknown document kind %q; run `contract list` for the kinds this build writes", kind)
}

func firstLine(description string) string {
	line, _, _ := strings.Cut(description, "\n")
	return line
}
