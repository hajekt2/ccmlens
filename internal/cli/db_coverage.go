package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/spf13/cobra"
)

func newDBCoverageCommand() *cobra.Command { return newDBCoverageCommandWith(database.Open) }

func newDBCoverageCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "coverage",
		Short: "Summarize Exstream object and relation table coverage",
		Long: `Summarize Exstream object and relation table coverage.

The coverage view is intended for DXF comparison and agent analysis. It reports
which application hierarchy object families exist relationally, which relation
tables are empty, and which COMPONENT type codes are present without parsing
proprietary CONTENT payloads.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			app, client, err := openConfiguredDatabaseWith(cmd, open)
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
			coverage, err := store.Coverage(ctx)
			if err != nil {
				return err
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBCoverage, coverage, repoCoverageTable(coverage), app.Version)
		},
	}
}
