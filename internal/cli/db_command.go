package cli

import "github.com/spf13/cobra"

func newDBCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "db",
		Aliases: []string{"repo"},
		Short:   "Inspect Exstream design databases",
	}

	cmd.AddCommand(newDBInspectCommand())
	cmd.AddCommand(newDBCoverageCommand())
	cmd.AddCommand(newDBCompatibilityCommand())
	cmd.AddCommand(newDBContentPayloadsCommand())
	cmd.AddCommand(newDBApplicationsCommand())
	cmd.AddCommand(newDBAssetsCommand())
	cmd.AddCommand(newCatalogRowsCommand())
	cmd.AddCommand(newDBEventsCommand())
	cmd.AddCommand(newDBDecodeHealthCommand())

	return cmd
}
