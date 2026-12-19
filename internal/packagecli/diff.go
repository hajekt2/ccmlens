package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/designstate"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
	"github.com/hajekt2/ccmlens/internal/statediff"
)

// exitChanged is returned instead of 0 when --fail-on-change is set and the
// comparison found object or subject differences, or no fields were comparable.
// It is a fourth code rather than a reuse of 1, so a CI job can still tell a
// detected change from a failure to read a package.
const exitChanged = 3

type diffOptions struct {
	options
	leftFile        string
	rightFile       string
	failOnChange    bool
	includeUnchange bool
	// lineage and population are the two judgements the shared diff engine
	// refuses to make. They are read only when a side is a design state, and
	// they have no defaults there: see internal/statediff.
	lineage                string
	population             string
	includeNotComparable   bool
	includeOutOfPopulation bool
	includeFullValues      bool
}

func runDiff(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	opts, err := parseDiffArgs(flagArgs, positional, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if err := validatePaths([]namedPath{{"left input", opts.leftFile}, {"right input", opts.rightFile}},
		opts.out, opts.jsonOut); err != nil {
		return errorReport.fail(2, "%v", err)
	}
	// A design state on either side is the cross-source path and therefore needs
	// the operator's two judgements. Two packages, two stored reports, or one of
	// each are the package-only path, but they are projected onto the same
	// design-state vocabulary before comparison too. There is one engine and one
	// result document now; the source only decides how a side is read.
	var kinds [2]diffInputKind
	for index, side := range []struct {
		label string
		path  string
	}{{"left", opts.leftFile}, {"right", opts.rightFile}} {
		kind, kindErr := classifyDiffInput(side.path)
		if kindErr != nil {
			// The side is named here rather than in the classifier, so that a
			// failure to read an input says which input, as every other read
			// failure in this command already does.
			return errorReport.fail(1, "%s side: %v", side.label, kindErr)
		}
		kinds[index] = kind
	}
	if kinds[0] == inputState || kinds[1] == inputState {
		return runStateDiff(opts, kinds, stdout, stderr, errorReport)
	}
	// Two packages are their own populations, so --population is fixed and
	// refused rather than accepted and discarded. Lineage is not settled by the
	// files: two builds of one application share the repository's oi space and
	// a rename keeps its oi, but nothing in a package proves that, so name
	// pairing stays the default and an explicit --lineage is honoured.
	if opts.population != "" {
		return errorReport.fail(2, "--population does not apply to a package-against-package"+
			" comparison: two packages are their own populations, so it is fixed at same-population."+
			" It is required only when a design-state document is one of the sides")
	}
	lineage := statediff.UnrelatedLineage
	if opts.lineage != "" {
		parsed, lineageErr := statediff.ParseLineage(opts.lineage)
		if lineageErr != nil {
			return errorReport.fail(2, "%v", lineageErr)
		}
		lineage = parsed
	}
	left, right, err := loadDiffSides(opts, kinds)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if err := validatePackageScopes(left, right); err != nil {
		return errorReport.fail(2, "%v", err)
	}
	// Each side's own warnings still reach standard error, prefixed with the side
	// they came from, so a diff is as loud about a limit as a report is. A stored
	// report carries the warnings it was produced with, so they survive the trip.
	writeSideWarnings(stderr, "left", left)
	writeSideWarnings(stderr, "right", right)
	writeToolVersionWarning(stderr, left, right)

	// Package-to-package is a same-population comparison: the two package
	// inventories are the populations being compared, so an object only one
	// side holds is a package change rather than an application-closure scope
	// remainder.
	result, err := statediff.Compare(pubformat.NewDesignState(left), pubformat.NewDesignState(right), statediff.Options{
		Lineage:                    lineage,
		Population:                 statediff.SamePopulation,
		PackageArtifactPair:        true,
		Depth:                      designstate.Depth(opts.jsonMode),
		IncludeUnchanged:           opts.includeUnchange,
		IncludeNotComparableFields: opts.includeNotComparable,
		IncludeOutOfPopulation:     opts.includeOutOfPopulation,
		IncludeFullValues:          opts.includeFullValues,
	})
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

// validatePackageScopes keeps the package CLI's input-scope guard at the
// reader boundary. A filtered package state is a legitimate shared-engine
// input, but only when both package sides were filtered to the same set; a
// narrower left side against a whole right side would turn scope into false
// removals.
func validatePackageScopes(left, right pubformat.PackageSnapshot) error {
	leftScope, rightScope := packageScopeKey(left.ObjectTypes), packageScopeKey(right.ObjectTypes)
	if leftScope == rightScope {
		return nil
	}
	return fmt.Errorf("left covers %s and right covers %s; compare snapshots narrowed to the same object types",
		describePackageScope(left.ObjectTypes), describePackageScope(right.ObjectTypes))
}

func packageScopeKey(values []string) string {
	return strings.Join(sortedPackageScope(values), "\x00")
}

func describePackageScope(values []string) string {
	unique := sortedPackageScope(values)
	if len(unique) == 0 {
		return "every object type"
	}
	return "only " + strings.Join(unique, ", ")
}

func sortedPackageScope(values []string) []string {
	unique := make(map[string]struct{}, len(values))
	for _, value := range values {
		unique[value] = struct{}{}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// loadDiffSides reads both inputs, each of which may be a package or a stored
// JSON report.
//
// Stored reports are read first because they fix the ceiling on comparison
// depth: a report produced at standard depth never carried code or wording, so
// parsing a package in detail to compare against it would buy nothing and cost
// the whole-file scans detail needs - on packages that run to hundreds of
// megabytes.
func loadDiffSides(opts diffOptions, kinds [2]diffInputKind) (pubformat.PackageSnapshot, pubformat.PackageSnapshot, error) {
	sides := []struct {
		label string
		path  string
	}{{"left", opts.leftFile}, {"right", opts.rightFile}}
	loaded := make([]pubformat.PackageSnapshot, len(sides))
	pending := []int{}
	mode := pubformat.JSONMode(opts.jsonMode)
	for index, side := range sides {
		if kinds[index] != inputReport {
			pending = append(pending, index)
			continue
		}
		snapshot, err := readStoredReport(side.path)
		if err != nil {
			return loaded[0], loaded[1], fmt.Errorf("%s side: %w", side.label, err)
		}
		loaded[index] = snapshot
		mode = mode.Weaker(snapshot.JSONMode)
	}
	for _, index := range pending {
		report, err := pubformat.BuildPackageReport(sides[index].path, mode.Detailed())
		if err != nil {
			return loaded[0], loaded[1], fmt.Errorf("%s package: %w", sides[index].label, err)
		}
		loaded[index] = pubformat.NewPackageSnapshot(report)
	}
	for index := range loaded {
		loaded[index] = pubformat.FilterSnapshotByObjectTypes(loaded[index], opts.objectTypes)
	}
	return loaded[0], loaded[1], nil
}

func readStoredReport(path string) (pubformat.PackageSnapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return pubformat.PackageSnapshot{}, fmt.Errorf("read report: %w", err)
	}
	return pubformat.ParsePackageSnapshot(data, path)
}

func writeSideWarnings(output io.Writer, side string, snapshot pubformat.PackageSnapshot) {
	for _, warning := range snapshot.Warnings {
		fmt.Fprintf(output, "warning: %s package: %s\n", side, warning)
	}
	for _, unknown := range snapshot.UnsupportedTypes {
		fmt.Fprintf(output, "warning: %s package omitted %d object(s) with unsupported catalog type code %d",
			side, unknown.Count, unknown.TypeCode)
		if detail := unknownTypeDetail(unknown); detail != "" {
			fmt.Fprintf(output, " (%s)", detail)
		}
		fmt.Fprintln(output)
	}
}

// writeToolVersionWarning flags two snapshots projected by different builds.
// It is not an error - the projection is a contract, not a build artifact - but
// a difference is worth seeing, because a decoder fix between the two versions
// can move a field without anything in the packages having changed.
func writeToolVersionWarning(output io.Writer, left, right pubformat.PackageSnapshot) {
	if left.ToolVersion == right.ToolVersion {
		return
	}
	fmt.Fprintf(output, "warning: sides were produced by different builds (left %s, right %s); "+
		"a decoder change between them can show as a difference\n",
		orUnknown(left.ToolVersion), orUnknown(right.ToolVersion))
}

func orUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

func parseDiffArgs(flagArgs, positional []string, stderr io.Writer) (diffOptions, error) {
	var opts diffOptions
	flags := newFlagSet(&opts.options, stderr)
	// diff is the one command with a rendering of its own, so it is the one
	// command that takes markdown and html. The shared flag's usage is narrowed
	// here rather than widened for report, which has no such rendering.
	flags.Lookup("format").Usage = "primary output format: text, json, markdown, or html"
	flags.StringVar(&opts.jsonMode, "json-mode", "standard", "comparison depth: standard or detailed")
	flags.BoolVar(&opts.failOnChange, "fail-on-change", false, "exit 3 when object or subject differences are found, or nothing is comparable")
	flags.BoolVar(&opts.includeUnchange, "include-unchanged", false, "emit a finding for every unchanged object")
	flags.StringVar(&opts.lineage, "lineage", "", "required when a design-state document is one side: "+statediff.LineageFlagUsage)
	flags.StringVar(&opts.population, "population", "", "required when a design-state document is one side: "+statediff.PopulationFlagUsage)
	flags.BoolVar(&opts.includeNotComparable, "include-not-comparable-fields", false,
		"list, per finding, every field that could not be compared and which document declared it")
	flags.BoolVar(&opts.includeOutOfPopulation, "include-out-of-population", false,
		"list the objects only one side holds when the two populations only intersect")
	flags.BoolVar(&opts.includeFullValues, "include-full-values", false,
		"carry both sides' whole lists beside a delta change in the JSON; the delta itself is always present")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: "+buildinfo.PackageTool+" diff [options] <left> <right>")
		fmt.Fprintln(stderr, "\nCompare two inputs. Each is a .pub package, a JSON report this tool wrote, or a")
		fmt.Fprintln(stderr, "design-state document from either CLI; the reader is chosen from the file's own")
		fmt.Fprintln(stderr, "content, not its name.")
		fmt.Fprintln(stderr, "\nEvery input is projected to a design-state document and compared with the shared")
		fmt.Fprintln(stderr, "design-state engine. A repository state exported by "+buildinfo.DesignTool+" is compared")
		fmt.Fprintln(stderr, "with a package here without a database, because the repository reaches this CLI as")
		fmt.Fprintln(stderr, "a document.")
		fmt.Fprintln(stderr, "\nWhen a design-state document is one side, both judgement flags are required,")
		fmt.Fprintln(stderr, "because both change the answer and nothing in either document settles them.")
		fmt.Fprintln(stderr, "Between two .pub files or stored")
		fmt.Fprintln(stderr, "reports, --population is fixed and refused, and objects pair by name unless")
		fmt.Fprintln(stderr, "--lineage same-lineage pairs two builds of one application by object id, so a")
		fmt.Fprintln(stderr, "rename reads as a rename.")
		fmt.Fprintln(stderr, "\nIts result leads with a verdict and the fraction of the comparison that was")
		fmt.Fprintln(stderr, "possible. no-differences-among-comparable-fields is not the same statement as no")
		fmt.Fprintln(stderr, "differences. --fail-on-change gates on object or subject differences, or when nothing is")
		fmt.Fprintln(stderr, "comparable; a partial comparison with no differences does not gate.")
		fmt.Fprintln(stderr, "\nOptions:")
		flags.PrintDefaults()
	}
	if err := flags.Parse(flagArgs); err != nil {
		return opts, err
	}
	if len(positional) != 2 {
		flags.Usage()
		return opts, fmt.Errorf("expected exactly two inputs, got %d", len(positional))
	}
	switch opts.format {
	case "text", "json", "markdown", "html":
	default:
		return opts, fmt.Errorf("invalid --format %q (want text, json, markdown, or html)", opts.format)
	}
	if opts.jsonMode != "standard" && opts.jsonMode != "detailed" {
		return opts, fmt.Errorf("invalid --json-mode %q (want standard or detailed)", opts.jsonMode)
	}
	opts.leftFile, opts.rightFile = positional[0], positional[1]
	return opts, nil
}
