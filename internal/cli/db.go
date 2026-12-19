package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newDBCompatibilityCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "compatibility",
		Short: "Report repository schema compatibility with the registered model",
		Long: `Compare the repository version and schema with the model covered by the
CLI. The command reports absent registered tables, missing columns needed
by core extraction surfaces, classified schema boundaries, and unclassified
populated tables. Findings for unknown or unsupported versions are advisory.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.RepositoryCompatibility, output.Table, error) {
				value, err := store.Compatibility(ctx)
				if err != nil {
					return exstream.RepositoryCompatibility{}, output.Table{}, err
				}
				return value, repoCompatibilityTable(value), nil
			}, func(app *App, value exstream.RepositoryCompatibility, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBCompatibility, value, table, app.Version)
			})
		},
	}
}

func newDBContentPayloadsCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "content-payloads",
		Aliases: []string{"payloads", "content-inventory"},
		Short:   "Summarize proprietary CONTENT payload presence by table",
		Long: `Summarize proprietary CONTENT payload presence by table.

The command reports row counts, CONTENT row counts, and byte totals for the
repository tables that carry Exstream layout/content payloads. It does not
decode the proprietary payload format.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.ContentPayloadInventory, output.Table, error) {
				inventory, err := store.ContentPayloadInventory(ctx)
				if err != nil {
					return exstream.ContentPayloadInventory{}, output.Table{}, err
				}
				return inventory, repoContentPayloadsTable(inventory), nil
			}, func(app *App, inventory exstream.ContentPayloadInventory, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBContentPayloads, inventory, table, app.Version)
			})
		},
	}
}

func newDBApplicationsCommand() *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "applications",
		Short: "List applications in the database with folder paths",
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
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBApplications, items, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	return cmd
}
