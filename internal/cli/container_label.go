package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/spf13/cobra"
)

func newContainerLabelCommand() *cobra.Command { return newContainerLabelCommandWith(database.Open) }

func newContainerLabelCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	cmd := &cobra.Command{Use: "containerlabel", Short: "Inspect Exstream container label objects", Aliases: []string{"container-label"}}
	var mode string
	var includeRaw bool
	describe := &cobra.Command{Use: "describe <name>", Short: "Describe an Exstream containerlabel object", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if err := validatedMode(mode); err != nil {
			return err
		}
		return runContainerLabelDescription(cmd, open, args[0], mode, includeRaw)
	}}
	describe.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	describe.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	cmd.AddCommand(describe)
	return cmd
}

func runContainerLabelDescription(cmd *cobra.Command, open func(config.DatabaseProfile) (*database.Client, error), name, mode string, includeRaw bool) error {
	app, client, err := openConfiguredDatabaseWith(cmd, func(profile config.DatabaseProfile) (*database.Client, error) {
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
	result, _, err := store.ContainerLabelDescription(ctx, model, name, mode)
	if err != nil {
		return err
	}
	if !includeRaw {
		result.Columns = nil
	}
	return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, result, objectDescriptionTable(result), app.Version)
}
