package cli

import (
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/spf13/cobra"
)

func newLanguageCommand() *cobra.Command { return newLanguageCommandWith(database.Open) }

func newLanguageCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	cmd := &cobra.Command{Use: "language", Short: "Inspect Exstream language objects"}
	var mode string
	var includeRaw bool
	var oi int64
	describe := &cobra.Command{Use: "describe [name-or-oi]", Short: "Describe an Exstream language object", Args: descriptionIdentifierArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if err := validatedMode(mode); err != nil {
			return err
		}
		return runLanguageDescription(cmd, open, args, oi, mode, includeRaw)
	}}
	describe.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	describe.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	describe.Flags().Int64Var(&oi, "oi", 0, "select an exact stored language OI, including zero; omit the positional identifier")
	cmd.AddCommand(describe)
	return cmd
}

func descriptionIdentifierArgs(cmd *cobra.Command, args []string) error {
	if cmd.Flags().Changed("oi") {
		if len(args) != 0 {
			return usageErrorf("--oi cannot be combined with a positional identifier")
		}
		return nil
	}
	return cobra.ExactArgs(1)(cmd, args)
}

func runLanguageDescription(cmd *cobra.Command, open func(config.DatabaseProfile) (*database.Client, error), args []string, oi int64, mode string, includeRaw bool) error {
	app, client, err := openConfiguredDatabaseWith(cmd, func(profile config.DatabaseProfile) (*database.Client, error) {
		return open(singleConnectionAccessProfile(profile))
	})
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
	var result exstream.ObjectDescription
	if cmd.Flags().Changed("oi") {
		result, err = store.LanguageDescriptionByOI(ctx, oi, mode)
	} else {
		result, err = store.LanguageDescription(ctx, args[0], mode)
	}
	if err != nil {
		return err
	}
	if !includeRaw {
		result.Columns = nil
	}
	return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, result, objectDescriptionTable(result), app.Version)
}
