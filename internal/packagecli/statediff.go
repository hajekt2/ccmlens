package packagecli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/hajekt2/ccmlens/internal/designstate"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
	"github.com/hajekt2/ccmlens/internal/statediff"
)

// Comparing a package with a design state.
//
// This is the cross-source case reaching a CLI that has no database and is not
// getting one. The repository side arrives as an exported design_state document
// - the shape `ccmlens-design app state` writes and this CLI's own `state`
// command writes too - and the package side is parsed here, so the operator runs
// one export and one diff rather than exporting both sides.
//
// The comparison is the shared engine, not a second one. What this file does is
// decide which reader each input needs, project a package onto the same
// vocabulary the state document is written in, and refuse to invent the two
// judgements the engine will not assume.

// diffInputKind is which reader an input needs. It is decided from the file's
// content rather than its name, as the package-versus-report distinction already
// was: a package begins with the fixed binary header the parser validates, and
// the two JSON documents name their own kind.
type diffInputKind int

const (
	inputPackage diffInputKind = iota
	inputReport
	inputState
)

// classifyDiffInput names the document an input holds.
//
// A JSON input is identified by its own kind member rather than by which reader
// happens to accept it, so a design state handed to the wrong reader fails with
// what it is instead of with a parse error twenty fields in.
//
// Whether it is JSON at all is decided from a bounded prefix rather than from
// the whole file. This command supports packages of hundreds of megabytes, and
// each input is read again by the reader its kind selects, so reading every byte
// to look at the first one would double the I/O and allocate a second copy of a
// package before parsing had begun.
func classifyDiffInput(path string) (diffInputKind, error) {
	structured, err := beginsAsJSON(path)
	if err != nil {
		return inputPackage, err
	}
	if !structured {
		return inputPackage, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return inputPackage, err
	}
	var header struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return inputPackage, fmt.Errorf("read %s: not a package report and not a design state: %w", path, err)
	}
	switch header.Kind {
	case designstate.Kind:
		return inputState, nil
	case pubformat.PackageReportKind:
		return inputReport, nil
	default:
		kind := header.Kind
		if kind == "" {
			kind = "none"
		}
		return inputPackage, fmt.Errorf("read %s: document kind is %s, want %s or %s",
			path, kind, pubformat.PackageReportKind, designstate.Kind)
	}
}

// beginsAsJSON reports whether a file's first meaningful byte opens a JSON
// object, reading only as far as it takes to find one. A package begins with the
// fixed binary header the parser validates and a document with '{', so the two
// cannot be confused, and a file named neither way still reaches the right
// reader.
func beginsAsJSON(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	prefix := make([]byte, 64)
	read, err := file.Read(prefix)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	for _, b := range prefix[:read] {
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return true, nil
		default:
			return false, nil
		}
	}
	return false, nil
}

// runStateDiff compares two design states, at least one of which was named as a
// stored state document.
func runStateDiff(opts diffOptions, kinds [2]diffInputKind, stdout, stderr io.Writer, errorReport *reporter) int {
	if len(opts.objectTypes) > 0 {
		return errorReport.fail(2, "--type cannot narrow a design-state comparison: a design state describes a "+
			"whole design, and comparing a narrowed side with a whole one would report everything outside the "+
			"narrower scope as missing")
	}
	left, right, err := loadStateSides(opts, kinds, stderr)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	options, err := stateDiffJudgements(opts, left.Source, right.Source)
	if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	result, err := statediff.Compare(left, right, options)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}

	primary, err := renderStateDiff(result, opts)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if opts.out == "" {
		fmt.Fprint(stdout, primary)
	} else if err := writeOutput(opts.out, primary); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if opts.jsonOut != "" {
		encoded, encodeErr := statediff.FormatJSON(result, opts.compact)
		if encodeErr != nil {
			return errorReport.fail(1, "%v", encodeErr)
		}
		if err := writeOutput(opts.jsonOut, encoded); err != nil {
			return errorReport.fail(1, "%v", err)
		}
	}
	if opts.failOnChange && stateDiffIsGating(result) {
		return exitChanged
	}
	return 0
}

// renderStateDiff renders a diff in the requested primary format.
//
// markdown is the review rendering: the document somebody reads before
// approving a deployment, in the format a pull request, a wiki, and a build
// artifact all take. html is the same review as one self-contained file for a
// browser, with the findings as a tree and a search box over them. Both are
// built from the same statediff.Summarize and statediff.DescribeChange the text
// report is, so a difference reads identically whichever format and whichever
// CLI produced it. --json-out is unaffected and still writes the complete JSON
// record beside it.
func renderStateDiff(result statediff.Result, opts diffOptions) (string, error) {
	switch opts.format {
	case "json":
		return statediff.FormatJSON(result, opts.compact)
	case "markdown":
		return statediff.FormatMarkdown(result), nil
	case "html":
		return statediff.FormatHTML(result), nil
	default:
		return statediff.FormatText(result), nil
	}
}

// stateDiffIsGating decides whether --fail-on-change fires. The rule itself
// lives on the shared summary, so this CLI and the design CLI cannot drift into
// gating on different things.
func stateDiffIsGating(result statediff.Result) bool {
	return result.Gates()
}

// stateDiffJudgements reads the two required judgements, and when one is missing
// says what the documents look like without acting on it. It takes the two
// source blocks because that is all it reads.
func stateDiffJudgements(opts diffOptions, left, right designstate.Source) (statediff.Options, error) {
	lineage, lineageErr := statediff.ParseLineage(opts.lineage)
	population, populationErr := statediff.ParsePopulation(opts.population)
	for _, err := range []error{lineageErr, populationErr} {
		if err == nil {
			continue
		}
		if suggestion, ok := statediff.SuggestJudgements(left, right); ok {
			return statediff.Options{}, fmt.Errorf("%w; %s", err, statediff.DescribeSuggestion(suggestion))
		}
		return statediff.Options{}, err
	}
	return statediff.Options{
		Lineage:                    lineage,
		Population:                 population,
		Depth:                      designstate.Depth(opts.jsonMode),
		IncludeUnchanged:           opts.includeUnchange,
		IncludeNotComparableFields: opts.includeNotComparable,
		IncludeOutOfPopulation:     opts.includeOutOfPopulation,
		IncludeFullValues:          opts.includeFullValues,
	}, nil
}

// loadStateSides reads both inputs as design states.
//
// Stored state documents are read first because they fix the ceiling on
// comparison depth, exactly as a stored report already does for the package
// diff: a state produced at standard depth carries no code and no wording, so
// parsing a package in detail to compare against it would buy nothing and cost
// the whole-file scans detail needs.
func loadStateSides(opts diffOptions, kinds [2]diffInputKind, stderr io.Writer) (
	designstate.DesignState, designstate.DesignState, error) {

	sides := [2]struct {
		label string
		path  string
	}{{"left", opts.leftFile}, {"right", opts.rightFile}}
	var loaded [2]designstate.DesignState
	var pending []int
	depth := designstate.Depth(opts.jsonMode)

	for index, side := range sides {
		if kinds[index] != inputState {
			pending = append(pending, index)
			continue
		}
		data, err := os.ReadFile(side.path)
		if err != nil {
			return loaded[0], loaded[1], fmt.Errorf("%s side: read state: %w", side.label, err)
		}
		state, err := designstate.Decode(data, side.path)
		if err != nil {
			return loaded[0], loaded[1], fmt.Errorf("%s side: %w", side.label, err)
		}
		loaded[index] = state
		depth = depth.Weaker(state.Depth)
	}

	for _, index := range pending {
		snapshot, err := loadSnapshot(sides[index].path, kinds[index], depth)
		if err != nil {
			return loaded[0], loaded[1], fmt.Errorf("%s side: %w", sides[index].label, err)
		}
		writeSideWarnings(stderr, sides[index].label, snapshot)
		loaded[index] = pubformat.NewDesignState(snapshot)
	}
	return loaded[0], loaded[1], nil
}

func loadSnapshot(path string, kind diffInputKind, depth designstate.Depth) (pubformat.PackageSnapshot, error) {
	if kind == inputReport {
		return readStoredReport(path)
	}
	report, err := pubformat.BuildPackageReport(path, depth.Detailed())
	if err != nil {
		return pubformat.PackageSnapshot{}, err
	}
	return pubformat.NewPackageSnapshot(report), nil
}
