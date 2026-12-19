package cli

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newAppCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Inspect Exstream application objects",
	}

	cmd.AddCommand(newAppListCommand())
	cmd.AddCommand(newAppDescribeCommand())
	cmd.AddCommand(newAppVersionsCommand())
	cmd.AddCommand(newAppGraphCommand())
	cmd.AddCommand(newAppContentTreeCommand())
	cmd.AddCommand(newAppReportCommand())
	cmd.AddCommand(newAppStateCommand())
	cmd.AddCommand(newAppDiffCommand())

	return cmd
}

func newAppListCommand() *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List latest Exstream applications",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) ([]exstream.ApplicationVersion, output.Table, error) {
				items, err := store.ListApplications(ctx, mode)
				if err != nil {
					return nil, output.Table{}, err
				}
				return items, appVersionsTable(items), nil
			}, func(app *App, items []exstream.ApplicationVersion, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindAppList, items, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	return cmd
}

func newAppDescribeCommand() *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "describe <application-name>",
		Short: "Describe Exstream application properties",
		Long: `Describe an Exstream application from APPLICATION.

The command returns richer application-level properties such as approval,
publishing, page/weight settings, output naming variables, and selected resolved
variable references. Use app graph for first-level composition.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedApplicationMode(mode); err != nil {
				return err
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.ApplicationDescription, output.Table, error) {
				selectedMode, err := store.ResolveApplicationMode(ctx, args[0], mode)
				if err != nil {
					return exstream.ApplicationDescription{}, output.Table{}, err
				}
				description, err := store.ApplicationDescription(ctx, args[0], selectedMode)
				if err != nil {
					return exstream.ApplicationDescription{}, output.Table{}, err
				}
				return description, appDescriptionTable(description), nil
			}, func(app *App, description exstream.ApplicationDescription, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindAppDescribe, description, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest, approved, or version:<N> for one stored application version")
	return cmd
}

func newAppVersionsCommand() *cobra.Command {
	return newAppVersionsCommandWith(database.Open)
}

func newAppVersionsCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "versions <application-name>",
		Short: "List all versions of one Exstream application",
		Long: `List every stored version of one Exstream application, oldest stored VERSION
first.

The application is named the way every app command names it: its stored NAME, or
its OI when no application carries that NAME. The NAME selects the applications
that have carried it, so a renamed application answers with the versions it
stored under its earlier name as well, and a NAME that several applications share
answers with each application's versions kept together in OI order.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app, client, err := openConfiguredDatabaseWith(cmd, func(profile config.DatabaseProfile) (*database.Client, error) {
				// Scope the Access connection policy to this command only. Folder
				// enrichment starts after the model releases its transaction.
				return open(singleConnectionAccessProfile(profile))
			})
			if err != nil {
				return err
			}
			defer client.Close()
			ctx, cancel := commandContext(cmd, app)
			defer cancel()
			model, err := newReadModel(ctx, client)
			if err != nil {
				return err
			}
			store := exstream.NewStore(client, app.Config.ActiveProfile.Schema).WithReadModel(model)
			items, _, err := store.ApplicationVersions(ctx, model, args[0])
			if err != nil {
				return err
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindAppVersions, items, appVersionsTable(items), app.Version)
		},
	}
}

func newAppGraphCommand() *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "graph <application-name>",
		Short: "Build a first-pass Exstream application graph",
		Long: `Build a read-only Exstream application graph.

The graph starts at APPLICATION, resolves the selected application version, and
then follows the direct document, queue, data-file, variable, style-sheet,
paper-type, interactive-view, and author-view dependencies. It includes compact
dependency counts so the graph stays a fast shallow overview, with unresolved
references and lifecycle status visible for AI-agent use.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedApplicationMode(mode); err != nil {
				return err
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.ApplicationGraph, output.Table, error) {
				selectedMode, err := store.ResolveApplicationMode(ctx, args[0], mode)
				if err != nil {
					return exstream.ApplicationGraph{}, output.Table{}, err
				}
				graph, err := store.ApplicationGraph(ctx, args[0], selectedMode)
				if err != nil {
					return exstream.ApplicationGraph{}, output.Table{}, err
				}
				return graph, graphSummaryTable(graph), nil
			}, func(app *App, graph exstream.ApplicationGraph, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindAppGraph, graph, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest, approved, or version:<N> for one stored application version")
	return cmd
}

func newAppContentTreeCommand() *cobra.Command {
	var mode string
	var maxDepth int
	var diagnostics bool
	cmd := &cobra.Command{
		Use:   "content-tree <application-name>",
		Short: "Walk an Exstream application content tree",
		Long: `Walk a read-only Exstream application content tree.

The content tree starts at APPLICATION, follows the direct application documents and
application view pages/templates, and then drills through document pages, view
content, sections, paragraphs, and paragraph components. Nested library-component
and message references are expanded up to --max-depth so the command can expose
DXF-like contained content without making app graph heavy.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedApplicationMode(mode); err != nil {
				return err
			}
			if maxDepth < 0 {
				return usageErrorf("max-depth must not be negative")
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()

			ctx, cancel := commandContext(cmd, app)
			defer cancel()

			started := time.Now()
			queryCountBefore := client.QueryCount()
			queryMicrosBefore := client.QueryMicros()
			store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			// The resolved mode is what the tree reads and what its diagnostics
			// report, so an answer names the history it came from.
			mode, err = store.ResolveApplicationMode(ctx, args[0], mode)
			if err != nil {
				return err
			}
			contentTree, err := store.ApplicationContentTree(ctx, args[0], mode, maxDepth)
			if err != nil {
				return err
			}
			countedOutput := &countingWriter{Writer: cmd.OutOrStdout()}
			if err := writePayload(countedOutput, app.Config.Output, KindAppContentTree, contentTree, appContentTreeTable(contentTree), app.Version); err != nil {
				return err
			}
			if !diagnostics {
				return nil
			}
			return writeContentTreeDiagnostics(cmd.ErrOrStderr(), contentTreeDiagnostics{
				Application:   args[0],
				Mode:          mode,
				MaxDepth:      contentTree.MaxDepth,
				ElapsedMS:     time.Since(started).Milliseconds(),
				QueryCount:    client.QueryCount() - queryCountBefore,
				QueryMS:       int64((client.QueryMicros() - queryMicrosBefore) / 1000),
				QueryFamilies: client.QueryFamilyCounts(),
				OutputBytes:   countedOutput.Bytes,
				Summary:       contentTree.Summary,
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest, approved, or version:<N> for one stored application version")
	cmd.Flags().IntVar(&maxDepth, "max-depth", 1, "maximum nested component reference depth to expand")
	cmd.Flags().BoolVar(&diagnostics, "diagnostics", false, "write content-tree timing, query, and output statistics as JSON to stderr")
	return cmd
}

type countingWriter struct {
	io.Writer
	Bytes int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.Bytes += int64(n)
	return n, err
}

type contentTreeDiagnostics struct {
	Application string `json:"application"`
	Mode        string `json:"mode"`
	MaxDepth    int    `json:"max_depth"`
	ElapsedMS   int64  `json:"elapsed_ms"`
	QueryCount  uint64 `json:"query_count"`
	// QueryMS is time spent dispatching queries, not the whole command. The
	// gap between it and ElapsedMS is decoding and serialization, which is
	// where a local SQLite run spends most of its time and a networked SQL
	// Server run does not.
	QueryMS       int64                       `json:"query_ms"`
	QueryFamilies []database.QueryFamilyCount `json:"query_families,omitempty"`
	OutputBytes   int64                       `json:"output_bytes"`
	Summary       exstream.ContentTreeSummary `json:"summary"`
}

func writeContentTreeDiagnostics(w io.Writer, diagnostics contentTreeDiagnostics) error {
	return json.NewEncoder(w).Encode(diagnostics)
}
