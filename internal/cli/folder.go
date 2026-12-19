package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/spf13/cobra"
)

func newFolderCommand() *cobra.Command {
	return newFolderCommandWith(database.Open)
}

func newFolderCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	cmd := &cobra.Command{Use: "folder", Short: "Inspect Exstream folder objects", Aliases: []string{"dlg-folder"}}
	var mode string
	var includeRaw bool
	describe := &cobra.Command{
		Use: "describe <name>", Short: "Describe an Exstream folder object", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			return runFolderDescription(cmd, open, args[0], mode)
		},
	}
	describe.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	// FOLDER descriptions never expose raw columns; the flag is accepted for
	// CLI compatibility, as on object describe's equivalent route.
	describe.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	cmd.AddCommand(describe)
	return cmd
}

func runFolderDescription(cmd *cobra.Command, open func(config.DatabaseProfile) (*database.Client, error), name, mode string) error {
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
	store := exstream.NewStore(client, app.Config.ActiveProfile.Schema)
	result, _, err := store.FolderDescription(ctx, model, name, mode)
	if err != nil {
		return err
	}
	return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, result, objectDescriptionTable(result), app.Version)
}
