package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
)

// searchCommandName finds the fields of one package that contain a term.
//
// It is a separate command rather than a filter on the report because the two
// answer different questions. The report describes a package, so it must not
// quietly omit the objects that do not match; a search answers "where is this",
// and its whole value is that it returns only the matches. Keeping them apart is
// also what lets a search state its own scope without making a report lie about
// its completeness.
const searchCommandName = "search"

// The search bounds match design `object search`. One pager reads both CLIs
// only if a page means the same thing on each side, including where a request
// stops being accepted.
const (
	maxSearchOffset = 10000
	maxSearchLimit  = 1000
)

func runSearch(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	var opts options
	var offset, limit int
	flags := flag.NewFlagSet(buildinfo.PackageTool+" search", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.format, "format", "text", "output format: text or json")
	flags.Func("type", "search only this object type; repeat to search more types", objectTypeFlag(&opts))
	flags.IntVar(&offset, "offset", 0, "zero-based number of matching fields to skip")
	flags.IntVar(&limit, "limit", 25, "maximum number of hits to return")
	flags.BoolVar(&opts.compact, "compact", false, "emit JSON output on one line")
	flags.StringVar(&opts.out, "out", "", "output path for the primary output")
	flags.StringVar(&opts.jsonOut, "json-out", "", "additional structured JSON output path")
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: "+buildinfo.PackageTool+` search [options] <term> <file.pub>

Find the fields of one .pub that contain a literal term, and report where.

The term is a case-insensitive literal substring, never a pattern: what you type
is what has to appear. Search reads object names, decoded paragraph wording,
variable settings, and formula, function, and rule source. The .pub is always
read at detailed depth, because wording and source exist only there, so a blank
hit list means nothing matched rather than that the search did not look.

Each hit names the object and the report field that matched, and carries a
snippet of at most 160 characters around the match rather than the whole field.
Hits follow the report's object order, so the same .pub and the same
term page identically on every run.

The result also states how many fields matched across the whole searched scope,
as a total and split by object type. One call therefore answers "how many places
say this": the page returned with it is a delivery limit, not a bound on the
answer.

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
	if len(positional) != 2 {
		flags.Usage()
		return errorReport.fail(2, "expected a search term and one .pub file, got %d", len(positional))
	}
	term, packagePath := positional[0], positional[1]
	if term == "" {
		// An empty literal substring is contained in every field, so accepting
		// it would turn a search into a full inventory with extra steps. The
		// default report is the command that enumerates a package.
		return errorReport.fail(2, "search term must not be empty; use the report command to enumerate the package")
	}
	if err := validateSearchPage(offset, limit); err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if opts.format != "text" && opts.format != "json" {
		return errorReport.fail(2, "invalid --format %q (want text or json)", opts.format)
	}
	if err := validatePaths([]namedPath{{"input package", packagePath}}, opts.out, opts.jsonOut); err != nil {
		return errorReport.fail(2, "%v", err)
	}

	result, err := pubformat.SearchPackage(packagePath, term, offset, limit, opts.objectTypes)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	writeReportWarnings(stderr, result.Warnings)
	writeUnknownTypeWarnings(stderr, result.UnsupportedTypes)

	primary := pubformat.FormatTextSearch(result)
	if opts.format == "json" {
		primary, err = pubformat.EncodeSearchResult(result, opts.compact)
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
		encoded, encodeErr := pubformat.EncodeSearchResult(result, opts.compact)
		if encodeErr != nil {
			return errorReport.fail(1, "%v", encodeErr)
		}
		if err := writeOutput(opts.jsonOut, encoded); err != nil {
			return errorReport.fail(1, "%v", err)
		}
	}
	return 0
}

// validateSearchPage applies the same bounds and the same messages as design
// object search, so a caller that pages both CLIs gets the same refusal.
func validateSearchPage(offset, limit int) error {
	if offset < 0 {
		return fmt.Errorf("offset must not be negative")
	}
	if offset > maxSearchOffset {
		return fmt.Errorf("offset must not exceed %d", maxSearchOffset)
	}
	if limit <= 0 {
		return fmt.Errorf("limit must be greater than zero")
	}
	if limit > maxSearchLimit {
		return fmt.Errorf("limit must not exceed %d", maxSearchLimit)
	}
	return nil
}
