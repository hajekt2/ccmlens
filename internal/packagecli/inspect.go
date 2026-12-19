package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
)

// inspectCommandName reports what a file is without committing to parsing it.
//
// The default report output has to refuse anything it cannot read correctly, which is
// right for a document a caller will act on and useless for the question "what
// is this file". Inspection answers that question for a package from a version
// this build has never seen, and for one whose catalog does not walk. It fails
// only when the file cannot be read from disk.
const inspectCommandName = "inspect"

func runInspect(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	var opts options
	flags := flag.NewFlagSet(buildinfo.PackageTool+" inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.format, "format", "text", "output format: text or json")
	flags.StringVar(&opts.out, "out", "", "output path for the primary output")
	flags.StringVar(&opts.jsonOut, "json-out", "", "additional structured JSON output path")
	flags.BoolVar(&opts.compact, "compact", false, "emit JSON output on one line")
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: "+buildinfo.PackageTool+` inspect [options] <package.pub>

Report what a .pub file is: the container header, the format generation it
belongs to, which decoders read that generation, and whether a full report can
be produced from it.

Unlike the default report output this does not refuse a file it cannot parse. A package
from an unrecognized version, and one whose object catalog does not walk, both
produce a document that says so. Only a file that cannot be read from disk is an
error, so this is the command to reach for when a package is rejected and the
question is why.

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
	if opts.format != "text" && opts.format != "json" {
		return errorReport.fail(2, "invalid --format %q (want text or json)", opts.format)
	}
	if err := validatePaths([]namedPath{{"input package", positional[0]}}, opts.out, opts.jsonOut); err != nil {
		return errorReport.fail(2, "%v", err)
	}

	inspection, err := pubformat.InspectPackage(positional[0])
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	primary := pubformat.FormatTextInspection(inspection)
	if opts.format == "json" {
		primary, err = pubformat.EncodeInspection(inspection, opts.compact)
		if err != nil {
			return errorReport.fail(1, "%v", err)
		}
	}
	if opts.out == "" {
		fmt.Fprint(stdout, primary)
	} else if err := writeOutput(opts.out, primary); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if opts.jsonOut != "" {
		encoded, encodeErr := pubformat.EncodeInspection(inspection, opts.compact)
		if encodeErr != nil {
			return errorReport.fail(1, "%v", encodeErr)
		}
		if err := writeOutput(opts.jsonOut, encoded); err != nil {
			return errorReport.fail(1, "%v", err)
		}
	}
	return 0
}
