package cli

import (
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/statehtml"
	"github.com/spf13/cobra"
)

// app state projects one application snapshot onto the shared design-state
// contract, so that a repository state and a compiled package can be compared
// in one vocabulary. See docs/design-state-contract.md.
//
// # Why this command writes no envelope
//
// Every other JSON command here writes {schema_version, kind, generator, data}.
// This one writes the design-state document itself, because the document is
// already its own envelope - it carries a schema version, a kind, and the tool
// version - and because the package CLI writes the identical document with no
// wrapper of its own. Wrapping one side would mean a stored state file could
// only be read by the CLI that produced it, which is the coupling the shared
// contract exists to remove: each CLI's diff accepts a state document from either source.
//
// # What it does not read
//
// It projects exstream.ApplicationSnapshot and nothing else. The snapshot is
// the same deterministic model app report renders and app diff compares, and it
// carries identity, the ordered hierarchy, named inventories, decoded wording,
// and the decode accounting for every payload row it touched. The command adds
// the variable settings, data-file rows, object edit timestamps, source bodies,
// and the repository's languages and regional settings that the snapshot cannot
// carry in bounded repository reads. No CONTENT decoder runs here.
//
// # The reads the snapshot cannot supply
//
// MESSAGE.MSGPAGETYPE is fetched for the handful of OIs this document reaches
// through that table. The snapshot names such a row by the route it arrived on
// - page from a document, paragraph from a section, message from an inventory,
// view from a preview relation - and the contract needs the stored class, which
// only that column carries. See designstate.ObjectTypeForMessagePageType. It is
// one indexed lookup over single-digit OI counts and it runs at both depths,
// because an object's class is identity rather than content.
func newAppStateCommand() *cobra.Command {
	var mode, depth string
	var documents []string
	var compact bool
	cmd := &cobra.Command{
		Use:   "state <application>",
		Short: "Emit an application as a design-state document",
		// One of the two commands with an HTML rendering; see rendersHTML in
		// root.go.
		Annotations: map[string]string{"renders_html": "true"},
		Long: `Emit one application as a design-state document.

The design-state contract is the shared vocabulary both CLIs answer in, so a
repository state and a compiled .pub package can be diffed against each other.
Objects are paired by oi, which is the same number on both sides.

JSON output is the document itself and carries no command envelope: it declares
its own schema_version, kind, and tool_version, and ` + buildinfo.PackageTool + ` emits
the identical shape, so either CLI can read a stored state file from either
source. Table and CSV output summarize the document rather than reproducing it.

--output html renders the document as a self-contained description page: the
design hierarchy as a collapsible, searchable tree on the left and the selected
object on the right with its properties, placements, settings, mappings, code,
and - at detailed depth - its wording, with variable references linked to the
variables they name. The page is one file with nothing fetched from anywhere,
and what this build could not fill is shown as its availability declaration
rather than blending into real emptiness.

--depth standard carries identity, hierarchy, inventories, and properties.
--depth detailed adds decoded wording, the same two words the package CLI's
--json-mode uses.

A field this build could not fill is named in the document's availability list
with the reason, and both unavailable states mean not-comparable rather than
unchanged. An absent value at a path the document does not name is a real
emptiness.

--document restricts the document to the documents you name, and may be given
more than once. A scoped document carries those documents' node subtrees, the
wording they own, and the objects their nodes and wording reference - the same
objects document describe --references names. It states its scope in a scope
member, because an object absent from a scoped document is outside the scope
rather than absent from the design, which is the opposite of the whole-
application document. Two scoped documents may be compared only when they name
the same documents.

--compact writes one line of JSON instead of the indented form. It changes no
value, only the whitespace, and it roughly halves the bytes an agent reads.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedApplicationMode(mode); err != nil {
				return err
			}
			selectedDepth, err := designStateDepth(depth)
			if err != nil {
				return err
			}
			// A blank --document is a caller mistake, and it is refused before
			// the repository is opened rather than after an application walk.
			namedDocuments, err := documentScopeNames(documents)
			if err != nil {
				return err
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()

			ctx, cancel := commandContext(cmd, app)
			defer cancel()

			store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			snapshot, err := applicationSnapshotAtMode(ctx, store, args[0], mode)
			if err != nil {
				return err
			}
			var scope *designstate.DocumentScope
			var reads exstream.DesignStateReads
			if len(namedDocuments) > 0 {
				// One call, because the order matters: the whole-application reads
				// come first, the scope is resolved from them, and the objects the
				// reference lists add are read last, narrowed to what they named.
				scoped, scopedReads, err := store.ReadScopedDesignState(ctx, snapshot, selectedDepth, namedDocuments)
				if err != nil {
					return err
				}
				snapshot = scoped.Snapshot
				reads = scopedReads
				scope = &designstate.DocumentScope{Documents: scoped.Documents}
			} else if reads, err = exstream.ReadDesignState(ctx, store, snapshot, selectedDepth); err != nil {
				return err
			}
			state := exstream.NewDesignState(snapshot, reads, designStateSource(app.Config),
				selectedDepth, app.Version.Complete().Version)
			state.Scope = scope
			if err := designstate.Validate(state); err != nil {
				return err
			}
			switch strings.ToLower(app.Config.Output) {
			case "json":
				// The document goes out as it is rendered. This is the
				// command's largest output, and rendering it into a byte slice
				// first would cost two more copies of the document than the
				// document itself. --compact asks for the one-line form, which
				// the stream writes the way the whole-value render does: no
				// indent, same values.
				return designstate.EncodeTo(cmd.OutOrStdout(), &state, compact)
			case "html":
				_, err := io.WriteString(cmd.OutOrStdout(), statehtml.FormatHTML(state))
				return err
			default:
				return output.WriteTabular(cmd.OutOrStdout(), app.Config.Output, appStateTable(state))
			}
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest, approved, or version:<N> for one stored application version")
	cmd.Flags().StringVar(&depth, "depth", "standard", "document depth: standard or detailed")
	cmd.Flags().StringArrayVar(&documents, "document", nil,
		"restrict the document to this document name or oi; repeat to name more than one")
	cmd.Flags().BoolVar(&compact, "compact", false, "write one line of JSON instead of the indented form")
	return cmd
}

func designStateDepth(value string) (designstate.Depth, error) {
	switch designstate.Depth(strings.ToLower(strings.TrimSpace(value))) {
	case designstate.DepthStandard:
		return designstate.DepthStandard, nil
	case designstate.DepthDetailed:
		return designstate.DepthDetailed, nil
	default:
		return "", usageErrorf("unsupported depth %q; expected %s or %s",
			value, designstate.DepthStandard, designstate.DepthDetailed)
	}
}

// designStateSource records which repository state was read. The mode the
// document carries is the snapshot's own resolved mode, set by the caller, so a
// stored document says which state it describes rather than leaving a reader to
// infer it from a timestamp.
func designStateSource(cfg config.Config) designstate.Source {
	profile := cfg.Profile
	if profile == "" {
		profile = cfg.DefaultProfile
	}
	return designstate.Source{
		Type:    designstate.SourceRepository,
		Profile: profile,
		Dialect: cfg.ActiveProfile.Driver,
	}
}

// appStateTable summarizes a design state for a human. It is a summary and not
// a second rendering of the document: the document is the JSON form.
func appStateTable(state designstate.DesignState) output.Table {
	rows := [][]string{
		{"subject", state.Subject.ObjectType + " " + state.Subject.Name,
			"oi=" + strconv.FormatInt(state.Subject.OI, 10) +
				" version=" + designstate.FormatVersion(state.Subject.Version)},
		{"source", string(state.Source.Type) + " " + state.Source.Profile,
			"mode=" + state.Source.Mode + " dialect=" + state.Source.Dialect},
		{"document", string(state.Depth), "coverage=" + string(state.Coverage) +
			" tool=" + state.ToolVersion},
		{"nodes", "", strconv.Itoa(len(state.Nodes))},
	}
	if state.Scope != nil {
		rows = append(rows, []string{"scope", "documents", appStateScopeSummary(*state.Scope)})
	}

	counts := map[string]int{}
	objectDeclarations := map[string]int{}
	for _, object := range state.Objects {
		counts[object.Identity.ObjectType]++
		for _, entry := range object.Availability {
			if entry.State != designstate.Available {
				objectDeclarations[entry.Path]++
			}
		}
	}
	for _, objectType := range sortedCountKeys(counts) {
		rows = append(rows, []string{"objects", objectType, strconv.Itoa(counts[objectType])})
	}
	for _, entry := range state.Availability {
		rows = append(rows, []string{"availability", entry.Path, string(entry.State) + ": " + entry.Reason})
	}
	for _, path := range sortedCountKeys(objectDeclarations) {
		rows = append(rows, []string{"availability", path,
			"declared unavailable on " + strconv.Itoa(objectDeclarations[path]) + " object(s)"})
	}
	return output.Table{Columns: []string{"SECTION", "NAME", "DETAIL"}, Rows: rows}
}

func sortedCountKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// documentScopeNames reads the --document values the way the flag means them:
// one document each, blank values dropped, and a flag that named nothing refused
// as the usage error it is.
func documentScopeNames(documents []string) ([]string, error) {
	named := make([]string, 0, len(documents))
	for _, document := range documents {
		name := strings.TrimSpace(document)
		if name == "" {
			continue
		}
		named = append(named, name)
	}
	if len(documents) > 0 && len(named) == 0 {
		return nil, usageErrorf("--document needs a document name or oi")
	}
	return named, nil
}

// appStateScopeSummary states the scope in one table cell: which documents the
// document was restricted to, because that is the fact a reader of the summary
// most needs and the one the JSON carries in its scope member.
func appStateScopeSummary(scope designstate.DocumentScope) string {
	labels := make([]string, 0, len(scope.Documents))
	for _, document := range scope.Documents {
		label := document.Name
		if label == "" {
			label = "oi " + strconv.FormatInt(document.OI, 10)
		}
		if document.OI != 0 && document.Name != "" {
			label += " (oi " + strconv.FormatInt(document.OI, 10) + ")"
		}
		labels = append(labels, label)
	}
	return strconv.Itoa(len(labels)) + " document(s): " + strings.Join(labels, ", ")
}
