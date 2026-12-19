package cli

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

func newVersionCommand(info version.Info, opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:         "version",
		Short:       "Print version information",
		Annotations: map[string]string{"skip_config": "true"},
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			complete := info.Complete()
			format := effectiveOutput(*opts)
			if format == "table" {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s (%s, %s/%s, built %s; drivers %s)\n",
					cmd.Root().Name(), complete.Version, complete.Commit, complete.OS, complete.Arch,
					complete.BuiltAt, strings.Join(complete.Drivers, ","))
				return err
			}
			table := output.Table{
				Columns: []string{"VERSION", "COMMIT", "BUILT_AT", "GO", "OS", "ARCH", "DRIVERS"},
				Rows:    [][]string{{complete.Version, complete.Commit, complete.BuiltAt, complete.Go, complete.OS, complete.Arch, strings.Join(complete.Drivers, ",")}},
			}
			return writePayload(cmd.OutOrStdout(), format, KindVersion, complete, table, complete)
		},
	}
}
