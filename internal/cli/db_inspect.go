package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/spf13/cobra"
)

func newDBInspectCommand() *cobra.Command { return newDBInspectCommandWith(database.Open) }

func newDBInspectCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "inspect",
		Short: "Inspect low-level Exstream repository tables and version metadata",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			app, client, err := openConfiguredDatabaseWith(cmd, open)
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
			inspection, _, err := exstream.NewStore(client, app.Config.ActiveProfile.Schema).Inspect(ctx, model)
			if err != nil {
				return err
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBInspect, inspection, repoInspectTable(inspection), app.Version)
		},
	}
}
