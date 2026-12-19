package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/capability"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/statediff"
	"github.com/hajekt2/ccmlens/internal/version"
)

// Capabilities is the discovery document for this build.
type Capabilities struct {
	CLI            version.Info           `json:"cli"`
	Contracts      []capability.Contract  `json:"contracts"`
	Operations     []capability.Operation `json:"operations"`
	FormatCoverage DesignFormatCoverage   `json:"format_coverage"`
}

func completeCapabilities(info version.Info, contracts []capability.Contract, operations []capability.Operation) Capabilities {
	operations = append(operations, rowsCapabilitiesOperation())
	return Capabilities{
		CLI:            info,
		Contracts:      contracts,
		Operations:     operations,
		FormatCoverage: designFormatCoverage(),
	}
}

// designCapabilities builds the discovery document. Its prose states what the
// CLI does and refuses; support comes from the descriptor table.
func designCapabilities(info version.Info) Capabilities {
	contracts := make([]capability.Contract, 0, len(payloads)+2)
	for _, payload := range Payloads() {
		contracts = append(contracts, capability.Contract{
			Kind:          string(payload.Kind),
			SchemaVersion: output.JSONSchemaVersion,
			SchemaFile:    fmt.Sprintf("schemas/design-cli/v%d/%s.json", output.JSONSchemaVersion, payload.Kind),
		})
	}
	contracts = append(contracts,
		capability.Contract{Kind: designstate.Kind, SchemaVersion: designstate.SchemaVersion,
			SchemaFile: "schemas/design-state/v" + strconv.Itoa(designstate.SchemaVersion) + "/design-state.json"},
		capability.Contract{Kind: statediff.Kind, SchemaVersion: statediff.SchemaVersion,
			SchemaFile: "schemas/design-state-diff/v" + strconv.Itoa(statediff.SchemaVersion) + "/design-state-diff.json"},
	)

	operations := []capability.Operation{
		{
			// Describing is more than its final read. A caller
			// reaching one object first establishes that the profile
			// is reachable and which repository version answers,
			// learns which kinds this build can discover, and pages
			// that kind. Naming only the last command would leave a
			// consumer to guess the three it actually has to run.
			Name: capability.OperationDescribe, Support: capability.Supported,
			Commands: []string{
				"object describe --kind <kind> <name-or-oi> --json",
				"object describe --kind language --oi <oi> --json",
				"app state <application> --depth <standard|detailed> --json",
				"connect --json",
				"object kinds --json",
				"object list --kind <kind> [--offset <n>] [--limit <n>] [--unused] --json",
				"object where-used --kind <kind> <name-or-oi> [--mode latest|approved] --json",
				"outputqueue configuration <name-or-oi> [--mode latest|approved] [--fail-on findings|incomplete] --json",
				"outputdevice configuration <name-or-oi> [--mode latest|approved] [--fail-on findings|incomplete] --json",
			},
			OutputKinds: []string{string(KindObjectDescribe), string(KindObjectWhereUsed), string(KindAppDescribe), string(KindDocumentDescribe), designstate.Kind, string(KindConnect), string(KindObjectKinds), string(KindObjectList), string(KindOutputConfiguration)},
			Bounds: []string{
				"object describe selects exactly one object",
				"Output configuration selects one queue and its device/report file, or one device; read-only; no application traversal or runtime access, and a blank or zero destination is reported as stored rather than declared invalid",
				"language descriptions accept --oi instead of a positional identifier to select an exact stored object identity, including zero; positional 0 remains a literal name",
				"app state selects one application and an explicit depth",
				"connect and object kinds each return one bounded document",
				"object list pages one kind: offset is zero-based and at most 10000, limit defaults to 25 and is between 1 and 1000",
				"object list orders by object identity and reports offset, limit, and has_more, so a truncated page is never mistaken for a complete kind",
				"object list --unused keeps the objects of one kind that no stored row of any version places or references and whose selected version is not in the Trashcan, names the reference families it read, and refuses a kind whose families are not established: " + strings.Join(exstream.UnusedKinds(), ", "),
				"object where-used selects any of the " + strconv.Itoa(len(exstream.WhereUsedKinds())) + " object kinds whose describe reports used-by families and walks its direct users to the sections, documents and applications they belong to; a kind whose describe reports no used-by family is refused by that cause, a terminal user family is reported but not walked, and an entry list stops at 1000 entries and says truncated",
			},
			Coverage: []string{
				"Output configuration reports complete when this read resolved every value and reference of the selected queue, device and report file, and incomplete when one value or reference is unresolved; the checks claim no Engine readiness, diagnostic severity, packaging or Engine override selection, or validation of content controls, conditional references, owned arrays, cross-queue constraints, licensing and runtime filesystem access",
				"design_state availability preserves unknown and not-decoded fields",
				"object kinds lists only the standalone families this build can discover; a kind absent from it is described through its owner",
				"connect reports the repository schema verdict, which is advisory: an unsupported version still answers, with unvalidated coverage",
			},
		},
		{
			Name: capability.OperationSearch, Support: capability.Supported,
			Commands:    []string{"object search <term> [--kind <kind>] [--offset <n>] [--limit <n>] --json"},
			OutputKinds: []string{string(KindObjectSearch)},
			Bounds:      []string{"literal name fragment", "optional exact object-kind filter", "offset is zero-based and at most 10000", "limit defaults to 25 and is between 1 and 1000", "results order by kind and object identity"},
			Coverage: []string{
				"SQLite literal search is verified against the embedded SQLite engine",
				"name search folds the case of the stored name and of the caller's term on every backend, so accented letters such as É and é match in either spelling; SQLite folds in the tool's own upper-casing, SQL Server and Access in the engine's function",
				"object kinds lists the searchable standalone families",
				"deeper relationship traversal is not part of search",
			},
		},
		{
			Name: capability.OperationCompare, Support: capability.Supported,
			Commands:    []string{"app diff <application> [--right-state <design-state.json>] --json"},
			OutputKinds: []string{statediff.Kind},
			Bounds:      []string{"one application", "depth standard or detailed", "optional inclusion flags control detailed findings"},
			Coverage:    []string{"summary verdict and comparability must be read together", "not-comparable fields remain explicit"},
		},
	}
	return completeCapabilities(info, contracts, operations)
}
