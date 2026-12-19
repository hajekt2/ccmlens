package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
)

type options struct {
	format      string
	jsonMode    string
	objectTypes []string
	out         string
	jsonOut     string
	compact     bool
	pubFile     string
	version     bool
}

// diff, contract, capabilities, inspect, and state are the subcommands.
// Everything else is the original single-package invocation, so a package
// path stays the first argument.
const diffCommandName = "diff"

func runReport(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	opts, err := parseArgs(flagArgs, positional, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if opts.version {
		fmt.Fprintln(stdout, buildinfo.String(buildinfo.PackageTool))
		return 0
	}
	if err := validatePaths([]namedPath{{"input package", opts.pubFile}}, opts.out, opts.jsonOut); err != nil {
		return errorReport.fail(2, "%v", err)
	}
	// The text report is the inventory layout and carries no code or wording,
	// so the whole-file detail scans run only when JSON is written.
	includeCode := opts.jsonMode != "standard" && (opts.format == "json" || opts.jsonOut != "")
	report, err := pubformat.BuildPackageReport(opts.pubFile, includeCode)
	if err != nil {
		return errorReport.fail(1, "%v", err)
	}
	report = pubformat.FilterByObjectTypes(report, opts.objectTypes)
	writeReportWarnings(stderr, report.Warnings)
	writeUnknownTypeWarnings(stderr, report.UnknownCatalogTypes)
	// The report document is encoded as it is written, so a detailed report of a
	// large package never holds its whole output beside the model it came from.
	writeJSON := func(out io.Writer) error { return pubformat.WriteJSONReport(out, report, opts.compact) }
	writePrimary := func(out io.Writer) error {
		if opts.format == "json" {
			return writeJSON(out)
		}
		_, writeErr := io.WriteString(out, pubformat.FormatTextReport(report))
		return writeErr
	}
	if opts.out == "" {
		// A failed write to the caller's own stream is the caller's to notice, as
		// it was when the whole document was handed over in one call.
		_ = writePrimary(stdout)
	} else if err := writeOutputWith(opts.out, writePrimary); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	if opts.jsonOut != "" {
		if err := writeOutputWith(opts.jsonOut, writeJSON); err != nil {
			return errorReport.fail(1, "%v", err)
		}
	}
	return 0
}

func writeReportWarnings(output io.Writer, warnings []string) {
	for _, warning := range warnings {
		fmt.Fprintf(output, "warning: %s\n", warning)
	}
}

// objectTypeFlag reads one --type value. The value is the exact, case-sensitive
// object_type, and one that no package can hold is refused rather than
// selecting nothing, because an empty inventory is a successful answer.
func objectTypeFlag(opts *options) func(string) error {
	return func(value string) error {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("--type requires a non-empty object type")
		}
		names := pubformat.ObjectTypeNames()
		if !slices.Contains(names, value) {
			return fmt.Errorf("unknown object type %q; use one of: %s", value, strings.Join(names, ", "))
		}
		opts.objectTypes = append(opts.objectTypes, value)
		return nil
	}
}

// newFlagSet registers the options both the report and the diff command accept.
// Command-specific options are added by the caller, so each command rejects the
// other's flags instead of silently ignoring them.
func newFlagSet(opts *options, stderr io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(buildinfo.PackageTool, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.format, "format", "text", "primary output format: text or json")
	flags.Func("type", "include only this object type; repeat to include more types", objectTypeFlag(opts))
	flags.StringVar(&opts.out, "out", "", "output path for the primary output")
	flags.StringVar(&opts.jsonOut, "json-out", "", "additional structured JSON output path")
	flags.BoolVar(&opts.compact, "compact", false, "emit JSON output on one line")
	return flags
}

// valueFlags are the flags that consume the following argument when no "="
// value is attached. The error reporter reads the same table, so its pre-parse
// and the real parse agree about which tokens are values rather than flags.
var valueFlags = map[string]bool{"format": true, "json-mode": true, "depth": true, "type": true,
	"out": true, "json-out": true, "lineage": true, "population": true, "generation": true, "offset": true, "limit": true}

func splitArgs(args []string) ([]string, []string, error) {
	var flagArgs, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flagArgs = append(flagArgs, arg)
		nameValue := strings.TrimLeft(arg, "-")
		name, _, hasValue := strings.Cut(nameValue, "=")
		if valueFlags[name] && !hasValue {
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("flag --%s requires a value", name)
			}
			i++
			flagArgs = append(flagArgs, args[i])
		}
	}
	return flagArgs, positional, nil
}

func writeOutput(path, content string) error {
	return writeOutputWith(path, func(out io.Writer) error {
		_, err := io.WriteString(out, content)
		return err
	})
}

// writeOutputWith writes what write produces to path, and publishes it only once
// it is complete, so a failed write never leaves a partial output behind.
func writeOutputWith(path string, write func(io.Writer) error) error {
	parent := filepath.Dir(path)
	if parent != "." {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("write %s: output already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect output %s: %w", path, err)
	}
	temp, err := os.CreateTemp(parent, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("create temporary output for %s: %w", path, err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("protect temporary output for %s: %w", path, err)
	}
	if err := write(temp); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary output for %s: %w", path, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temporary output for %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary output for %s: %w", path, err)
	}
	if err := os.Link(tempPath, path); err != nil {
		if _, statErr := os.Lstat(path); statErr == nil {
			return fmt.Errorf("write %s: output already exists", path)
		}
		return fmt.Errorf("publish output %s atomically: %w", path, err)
	}
	return nil
}

type namedPath struct {
	name string
	path string
}

// validatePaths refuses any output that aliases an input or another output, and
// any output that already exists. Inputs may alias each other: comparing a
// package with itself is a legitimate, read-only request.
func validatePaths(inputs []namedPath, primary, secondary string) error {
	outputs := []namedPath{}
	if primary != "" {
		outputs = append(outputs, namedPath{"--out", primary})
	}
	if secondary != "" {
		outputs = append(outputs, namedPath{"--json-out", secondary})
	}
	all := append(append([]namedPath{}, inputs...), outputs...)
	for i := range all {
		for j := i + 1; j < len(all); j++ {
			if j < len(inputs) {
				continue
			}
			same, err := pathsReferToSameFile(all[i].path, all[j].path)
			if err != nil {
				return err
			}
			if same {
				return fmt.Errorf("%s and %s must not refer to the same file", all[i].name, all[j].name)
			}
		}
	}
	for _, output := range outputs {
		if _, err := os.Lstat(output.path); err == nil {
			return fmt.Errorf("%s path already exists: %s", output.name, output.path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect %s path %s: %w", output.name, output.path, err)
		}
	}
	return nil
}

func pathsReferToSameFile(first, second string) (bool, error) {
	firstAbs, err := filepath.Abs(first)
	if err != nil {
		return false, fmt.Errorf("resolve path %s: %w", first, err)
	}
	secondAbs, err := filepath.Abs(second)
	if err != nil {
		return false, fmt.Errorf("resolve path %s: %w", second, err)
	}
	if firstAbs == secondAbs || runtime.GOOS == "windows" && strings.EqualFold(firstAbs, secondAbs) {
		return true, nil
	}
	firstInfo, firstErr := os.Stat(firstAbs)
	secondInfo, secondErr := os.Stat(secondAbs)
	if firstErr == nil && secondErr == nil {
		return os.SameFile(firstInfo, secondInfo), nil
	}
	for path, statErr := range map[string]error{first: firstErr, second: secondErr} {
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return false, fmt.Errorf("inspect path %s: %w", path, statErr)
		}
	}
	return false, nil
}

func writeUnknownTypeWarnings(output io.Writer, unknownTypes []pubformat.UnknownCatalogType) {
	for _, unknown := range unknownTypes {
		objectLabel := "objects"
		if unknown.Count == 1 {
			objectLabel = "object"
		}
		fmt.Fprintf(output, "warning: omitted %d %s with unsupported catalog type code %d", unknown.Count, objectLabel, unknown.TypeCode)
		if detail := unknownTypeDetail(unknown); detail != "" {
			fmt.Fprintf(output, " (%s)", detail)
		}
		fmt.Fprintln(output)
	}
}

// unknownTypeDetail says what an omitted type was, as far as that is known. A
// type code identifies the class to the parser but not to a reader, so the
// format's own label is given where there is one, and example object names where
// the rows resolved any. A class this parser cannot name and whose rows resolve
// no name yields nothing, and the message stays at the bare type code.
func unknownTypeDetail(unknown pubformat.UnknownCatalogType) string {
	var parts []string
	if name := pubformat.CatalogTypeName(unknown.TypeCode); name != "" {
		parts = append(parts, name)
	}
	if len(unknown.Examples) > 0 {
		parts = append(parts, "examples: "+strings.Join(unknown.Examples, ", "))
	}
	return strings.Join(parts, "; ")
}
