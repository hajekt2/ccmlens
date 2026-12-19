package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/designstate"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
	"github.com/hajekt2/ccmlens/internal/statehtml"
)

// stateCommandName emits the package as a design state.
//
// It is a separate command rather than a format of the report because it is a
// separate document: the report describes a .pub file, and a design state
// describes a design in a vocabulary a repository can answer in too, so the two
// have their own kinds, their own schema lines, and their own depth member. The
// report options are untouched by it.
const stateCommandName = "state"

func runState(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	var opts options
	flags := flag.NewFlagSet(buildinfo.PackageTool+" state", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.jsonMode, "depth", "standard", "how far to take the document: standard or detailed")
	flags.StringVar(&opts.format, "format", "json", "output format: json or html")
	flags.StringVar(&opts.out, "out", "", "output path for the document")
	flags.BoolVar(&opts.compact, "compact", false, "emit the document on one line")
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: "+buildinfo.PackageTool+` state [options] <package.pub>

Emit the package as a design state: one document shape that describes an
Exstream design regardless of which of the two sources it was read from, so a
compiled package and the repository it was built from can be compared in one
vocabulary.

The document names its own kind and schema version, and carries the digest of
the package bytes behind it and the container generation it belongs to. What
this build could not fill is declared in the document's own availability list,
with the reason for each: a field the source type cannot carry reads
not-in-source, and one it carries that this build does not read yet reads
not-decoded. A path the list does not name is real, and no value there is a
real emptiness.

Depth carries the same meaning as the report's --json-mode: code bodies and
wording exist in detailed only, and the document records the depth it was
produced at so a consumer knows the comparison ceiling.

The whole package is always described. There is no --type here, because a
narrowed document would claim to be a design state of the package while
describing part of it.

--format html renders the same document as a self-contained description page
instead: the inventory as a searchable tree on the left and the selected object
on the right with its properties, settings, mappings, code, and - at detailed
depth - its wording, with variable references linked to the variables they
name. The page is one file with nothing fetched from anywhere, and what this
build could not fill is shown as its availability declaration rather than
blending into real emptiness.

Options:
`)
		flags.PrintDefaults()
	}
	if err := flags.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return errorReport.fail(2, "%v", err)
	}
	if len(positional) != 1 {
		flags.Usage()
		return errorReport.fail(2, "expected exactly one .pub file, got %d", len(positional))
	}
	if opts.jsonMode != "standard" && opts.jsonMode != "detailed" {
		return errorReport.fail(2, "invalid --depth %q (want standard or detailed)", opts.jsonMode)
	}
	if opts.format != "json" && opts.format != "html" {
		return errorReport.fail(2, "invalid --format %q (want json or html)", opts.format)
	}
	if opts.format == "html" && opts.compact {
		// --compact shapes the JSON document; accepting it beside html would
		// let the flag silently mean nothing.
		return errorReport.fail(2, "--compact shapes the JSON document; omit it with --format html")
	}
	if err := validatePaths([]namedPath{{"input package", positional[0]}}, opts.out, ""); err != nil {
		return errorReport.fail(2, "%v", err)
	}

	report, err := pubformat.BuildPackageReport(positional[0], opts.jsonMode == "detailed")
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	writeReportWarnings(stderr, report.Warnings)
	writeUnknownTypeWarnings(stderr, report.UnknownCatalogTypes)
	document, err := renderState(pubformat.NewPackageSnapshot(report), opts)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if opts.out == "" {
		fmt.Fprint(stdout, document)
		return 0
	}
	if err := writeOutput(opts.out, document); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	return 0
}

// renderState renders the design state in the asked-for format. Both formats
// go through the same projection and the same validation, so the page cannot
// describe a document the JSON form would have refused to write.
func renderState(snapshot pubformat.PackageSnapshot, opts options) (string, error) {
	if opts.format == "html" {
		state := pubformat.NewDesignState(snapshot)
		if err := designstate.Validate(state); err != nil {
			return "", err
		}
		return statehtml.FormatHTML(state), nil
	}
	return pubformat.EncodeDesignState(snapshot, opts.compact)
}
