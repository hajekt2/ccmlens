package cli

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

// The report is the one payload too large for its JSON to be built in a buffer,
// so it writes itself into the envelope instead of being marshalled into one.
// This is where that promise is checked. internal/output reaches for the interface
// by value; internal/exstream may not import internal/output to say it implements
// the interface; and this command is the one place both are visible.
var _ output.IndentedJSONWriter = exstream.ApplicationSnapshot{}

func newAppReportCommand() *cobra.Command {
	var mode, outPath string
	cmd := &cobra.Command{
		Use:   "report <application>",
		Short: "Render a deterministic application migration report",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedApplicationMode(mode); err != nil {
				return err
			}
			configuredApp, err := getApp(cmd)
			if err != nil {
				return err
			}
			// --out writes the Markdown report. An output format from the config
			// file or the environment is a default, and --out is the more
			// specific request, so it wins. Only a format asked for on this
			// command line can contradict --out.
			format := strings.ToLower(configuredApp.Config.Output)
			if strings.TrimSpace(outPath) != "" {
				if !outputFlagGiven(cmd) {
					format = "markdown"
				} else if format != "table" && format != "markdown" {
					return usageErrorf("--out writes Markdown only; pass --output markdown or omit --out for %s output", configuredApp.Config.Output)
				}
			}
			app, client, err := openConfiguredDatabase(cmd)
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
			snapshot, err := applicationSnapshotAtMode(ctx, store, args[0], mode)
			if err != nil {
				return err
			}
			writer, closeWriter, err := appReportWriter(cmd.OutOrStdout(), outPath)
			if err != nil {
				return err
			}
			if closeWriter != nil {
				defer closeWriter()
			}
			switch format {
			case "json", "csv", "html":
				// html reaches the shared writer so that it is refused there,
				// as it is for every command without an HTML rendering.
				return writePayload(writer, format, KindAppReport, snapshot, appReportTable(snapshot), app.Version)
			case "markdown":
				// This command has a Markdown rendering of its own - the report
				// document --out already writes - so --output markdown emits that
				// rather than the summary table with pipes around it. That is the
				// rule internal/output states for a command that has one.
				_, err = writer.Write(exstream.RenderApplicationReportMarkdown(snapshot))
				return err
			default:
				if strings.TrimSpace(outPath) == "" {
					return writePayload(writer, "table", KindAppReport, snapshot, appReportTable(snapshot), app.Version)
				}
				_, err = writer.Write(exstream.RenderApplicationReportMarkdown(snapshot))
				return err
			}
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest, approved, or version:<N> for one stored application version")
	cmd.Flags().StringVar(&outPath, "out", "", "write the report to a file instead of stdout")
	return cmd
}

func appReportWriter(fallback io.Writer, path string) (io.Writer, func() error, error) {
	if strings.TrimSpace(path) == "" {
		return fallback, nil, nil
	}
	file, err := os.Create(path)
	if err != nil {
		return nil, nil, err
	}
	return file, file.Close, nil
}

func appReportTable(snapshot exstream.ApplicationSnapshot) output.Table {
	rows := [][]string{{
		"summary", snapshot.Application.Name, strconv.FormatInt(snapshot.Application.OI, 10), strconv.FormatInt(snapshot.Application.Version, 10),
		strconv.Itoa(len(snapshot.Nodes)), strconv.Itoa(len(snapshot.TextItems)), strconv.Itoa(snapshot.Accounting.Decoded), strconv.Itoa(snapshot.Accounting.Partial), strconv.Itoa(snapshot.Accounting.Unknown),
	}}
	for _, node := range snapshot.Nodes {
		rows = append(rows, []string{
			node.Kind, node.Name, strconv.FormatInt(node.OI, 10), strconv.FormatInt(node.Version, 10), "", "",
			strconv.Itoa(node.Accounting.Decoded), strconv.Itoa(node.Accounting.Partial), strconv.Itoa(node.Accounting.Unknown),
		})
	}
	// An approval inconsistency is not an accounting number, so it gets its own
	// row rather than a column nobody would read.
	for _, finding := range snapshot.LifecycleFindings {
		rows = append(rows, []string{"lifecycle_finding", finding, "", "", "", "", "", "", ""})
	}
	return output.Table{Columns: []string{"KIND", "NAME", "OI", "VERSION", "NODES", "TEXT_ITEMS", "DECODED", "PARTIAL", "UNKNOWN"}, Rows: rows}
}

// outputFlagGiven reports whether this command line named an output format,
// through --output or its --json shortcut, rather than inheriting one from the
// config file or the environment.
func outputFlagGiven(cmd *cobra.Command) bool {
	for _, name := range []string{"output", "json"} {
		if flag := cmd.Flag(name); flag != nil && flag.Changed {
			return true
		}
	}
	return false
}
