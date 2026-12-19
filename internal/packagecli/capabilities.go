package packagecli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"text/tabwriter"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/capability"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
)

const capabilitiesCommandName = "capabilities"

func runCapabilities(flagArgs, positional []string, stdout, stderr io.Writer, errorReport *reporter) int {
	var format, generation string
	var compact bool
	flags := flag.NewFlagSet(buildinfo.PackageTool+" capabilities", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&format, "format", "text", "output format: text or json")
	flags.StringVar(&generation, "generation", "", "assess one Design Manager generation")
	flags.BoolVar(&compact, "compact", false, "emit JSON output on one line")
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: "+buildinfo.PackageTool+` capabilities [options]

Describe this build's JSON contracts, design.* operations, and package-format
coverage without opening a package. --generation adds the support status for
one Design Manager version; it does not claim that a package was inspected.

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
	if len(positional) != 0 {
		return errorReport.fail(2, "capabilities takes no positional arguments")
	}
	if format != "text" && format != "json" {
		return errorReport.fail(2, "invalid --format %q (want text or json)", format)
	}
	document, err := packageCapabilities(generation)
	if err != nil {
		return errorReport.fail(2, "%v", err)
	}
	if format == "json" {
		encoded, encodeErr := pubformat.EncodeCapabilityDocument(document, compact)
		if encodeErr != nil {
			return errorReport.fail(1, "%v", encodeErr)
		}
		fmt.Fprint(stdout, encoded)
		return 0
	}
	writer := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "OPERATION\tSUPPORT\tCOMMAND")
	for _, operation := range document.Operations {
		command := ""
		if len(operation.Commands) > 0 {
			command = operation.Commands[0]
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\n", operation.Name, operation.Support, command)
	}
	if document.AssessedGeneration != nil {
		fmt.Fprintf(writer, "generation %s\t%s\t%s\n", document.AssessedGeneration.DesignManagerVersion,
			document.AssessedGeneration.Support, document.AssessedGeneration.Note)
	}
	if err := writer.Flush(); err != nil {
		return errorReport.fail(1, "%v", err)
	}
	return 0
}

func packageCapabilities(generation string) (*pubformat.CapabilityDocument, error) {
	documents, err := contractDocuments()
	if err != nil {
		return nil, err
	}
	contracts := make([]capability.Contract, 0, len(documents))
	for _, document := range documents {
		version, ok := schemaVersion(document)
		if !ok {
			return nil, fmt.Errorf("contract %s has no numeric schema_version", document.kind)
		}
		contracts = append(contracts, capability.Contract{
			Kind: document.kind, SchemaVersion: version, SchemaFile: document.file,
		})
	}
	result := &pubformat.CapabilityDocument{
		SchemaVersion: pubformat.CapabilitySchemaVersion,
		Kind:          pubformat.CapabilityKind,
		CLI: capability.Build{
			Version: buildinfo.Version, Commit: buildinfo.Commit, BuiltAt: buildinfo.Date,
			Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		},
		Contracts: contracts,
		Operations: []capability.Operation{
			{
				Name: capability.OperationDescribe, Support: capability.Supported,
				Commands:    []string{"inspect --format json <package.pub>", "state --depth <standard|detailed> <package.pub>"},
				OutputKinds: []string{pubformat.PackageInspectionKind, "design_state"},
				Bounds:      []string{"one package per invocation", "state depth is standard or detailed"},
				Coverage:    []string{"package inspection reports generation support separately from parse status", "design state availability preserves unknown and not-decoded fields"},
			},
			{
				Name: capability.OperationSearch, Support: capability.Supported,
				Commands:    []string{"search --format json <term> <package.pub>"},
				OutputKinds: []string{pubformat.PackageSearchKind},
				Bounds: []string{"one package per invocation", "the term is a literal substring, not a pattern",
					"zero-based --offset up to 10000 and a positive --limit up to 1000",
					"a snippet is at most 160 characters", "repeatable --type narrows the object types searched"},
				Coverage: []string{"object names, decoded paragraph wording, variable settings, and formula, function, and rule source",
					"the package is read at detailed depth, so wording and source are in scope on every run",
					"hits follow the package report object order, so pages are repeatable",
					"total_hits and hits_by_object_type state the counts for the whole searched scope, not the page",
					"no match is an empty hits array with has_more false"},
			},
			{
				Name: capability.OperationCompare, Support: capability.Supported,
				Commands:    []string{"diff --format json <left> <right>"},
				OutputKinds: []string{"design_state_diff"},
				Bounds:      []string{"exactly two inputs", "repeatable --type filters package reports", "optional inclusion flags control detailed findings"},
				Coverage:    []string{"summary verdict and comparability must be read together", "not-comparable fields remain explicit"},
			},
		},
		FormatCoverage: pubformat.CapabilityFormatCoverage{
			ValidatedGeneration: pubformat.ValidatedDesignManagerVersion,
			ObservedGenerations: pubformat.GenerationCoverage(),
		},
	}
	if generation != "" {
		value, parseErr := strconv.ParseUint(generation, 10, 32)
		if parseErr != nil || value == 0 {
			return nil, fmt.Errorf("invalid --generation %q (want a positive Design Manager version)", generation)
		}
		assessed := pubformat.DescribeGeneration(uint32(value))
		result.AssessedGeneration = &assessed
	}
	return result, nil
}

func schemaVersion(document contractDocument) (int, bool) {
	property, ok := document.schema.Properties["schema_version"]
	if !ok {
		return 0, false
	}
	switch value := property.Const.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	default:
		return 0, false
	}
}
