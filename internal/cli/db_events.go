package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

// newDBEventsCommand surfaces the repository's own audit trail.
//
// The details are behind a flag rather than in the listing because a single
// event report can run to megabytes of text, and a listing that inlined every
// one of them would be unusable in a terminal and unhelpful as JSON.
func newDBEventsCommand() *cobra.Command {
	var (
		oi      int64
		limit   int
		details bool
	)
	cmd := &cobra.Command{
		Use:     "events",
		Aliases: []string{"event-log", "audit"},
		Short:   "List repository administration events and their stored detail logs",
		Long: `List repository administration events and their stored detail logs.

EVENT_LOG records what was done to the repository itself: database creation,
copies between environments, schema updates, and the repair operations run
against object names. Each row carries a one-line description and, for many of
them, the operation's whole report compressed into the DETAILS column.

The report is what says where a repository came from. A copy log names the
source database, the tables copied, and every error the copy raised, which is
usually the only record an inherited design database carries of its own origin.

Pass --details to decode the reports, and --oi to read one event in full.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.EventLog, output.Table, error) {
				// Asking for one event is asking to read it, so the flag is
				// implied rather than required alongside --oi.
				events, err := store.EventLogEntries(ctx, exstream.EventLogOptions{
					OI:          oi,
					Limit:       limit,
					WithDetails: details || oi != 0,
				})
				if err != nil {
					return exstream.EventLog{}, output.Table{}, err
				}
				return events, repoEventLogTable(events), nil
			}, func(app *App, events exstream.EventLog, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBEvents, events, table, app.Version)
			})
		},
	}
	cmd.Flags().Int64Var(&oi, "oi", 0, "read one event by OI, with its detail log")
	cmd.Flags().IntVar(&limit, "limit", 50, "maximum events to list, 0 for all")
	cmd.Flags().BoolVar(&details, "details", false, "decode the stored detail log of every listed event")
	return cmd
}

func repoEventLogTable(value exstream.EventLog) output.Table {
	rows := make([][]string, 0, len(value.Entries))
	for _, item := range value.Entries {
		rows = append(rows, []string{
			intString(item.OI),
			item.StartedAt,
			displayCodeLabel(intString(item.Program), item.ProgramLabel),
			intString(item.EventType),
			item.EventID,
			item.WindowsUser,
			item.Description,
			eventDetailValue(item),
		})
	}
	return output.Table{
		Columns: []string{"OI", "STARTED", "PROGRAM", "EVENT_TYPE", "EVENT_ID", "USER", "DESCRIPTION", "DETAILS"},
		Rows:    rows,
	}
}

// eventDetailValue renders the detail column for the table view: the decoded
// status where the caller asked for it, and the stored size otherwise, so a
// listing still says which events have a report to read.
func eventDetailValue(item exstream.EventLogEntry) string {
	switch {
	case item.Details.Status == "decoded" && item.Details.Value != nil:
		return intString(int64(len([]rune(*item.Details.Value)))) + " characters"
	case item.Details.Status == "unknown":
		return "unknown: " + item.Details.Reason
	case item.DetailBytes > 0:
		return intString(item.DetailBytes) + " bytes"
	default:
		return ""
	}
}
