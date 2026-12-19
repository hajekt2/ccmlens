package cli

import (
	"github.com/spf13/cobra"
)

func newObjectCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "object", Short: "Discover standalone Exstream Design objects"}
	cmd.AddCommand(newObjectKindsCommand(), newObjectListCommand(), newObjectSearchCommand(), newObjectDescribeCommand(), newObjectVersionsCommand(), newObjectWhereUsedCommand())
	return cmd
}
