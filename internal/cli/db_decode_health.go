package cli

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newDBDecodeHealthCommand() *cobra.Command { return newDBDecodeHealthCommandWith(database.Open) }

func newDBDecodeHealthCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "decode-health",
		Short: "Report sequential CONTENT decoder coverage",
		Long: `Scan every non-null COMPONENT and LIBRARYCOMPONENT payload and report
whether the sequential reader consumes it exactly. The census is grouped by
component family. It names each structural stop and each payload version past
the supported ceiling.`,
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
			health, err := store.ContentDecodeHealth(ctx)
			if err != nil {
				return err
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBDecodeHealth, health, repoDecodeHealthTable(health), app.Version)
		},
	}
}

func repoDecodeHealthTable(value exstream.ContentDecodeHealth) output.Table {
	stops := map[string][]string{}
	for _, finding := range value.Stops {
		stops[finding.Family] = append(
			stops[finding.Family],
			fmt.Sprintf("%s (%d)", finding.Reason, finding.Rows),
		)
	}
	rows := make([][]string, 0, len(value.Families))
	for _, family := range value.Families {
		rows = append(rows, []string{
			decodeHealthComponentTypes(family.ComponentTypes),
			family.Family,
			fmt.Sprint(family.ReaderRegistered),
			intString(family.Rows),
			intString(family.NoContentRows),
			intString(family.ReadExactly),
			intString(family.Stopped),
			intString(family.OutsideSupportedVersions),
			strings.Join(stops[family.Family], "; "),
		})
	}
	return output.Table{
		Columns: []string{
			"COMPTYPES",
			"FAMILY",
			"READER",
			"ROWS",
			"NO_CONTENT",
			"EXACT",
			"STOPPED",
			"VERSION_STOPS",
			"STOP_REASONS",
		},
		Rows: rows,
	}
}

func decodeHealthComponentTypes(values []int64) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = intString(value)
	}
	return strings.Join(parts, ",")
}
