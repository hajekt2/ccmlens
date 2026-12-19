package cli

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newOutputConfigurationCommand(queue bool) *cobra.Command {
	var mode, failOn string
	cmd := &cobra.Command{
		Use: "configuration <name-or-oi>", Short: "Inspect output configuration and partial validation (read-only)",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			if failOn != "" && failOn != "findings" && failOn != "incomplete" {
				return usageErrorf("--fail-on must be findings or incomplete")
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (*exstream.OutputConfiguration, output.Table, error) {
				result, err := store.OutputConfiguration(ctx, args[0], mode, queue)
				if err != nil {
					return nil, output.Table{}, err
				}
				rows := [][]string{{"support", result.Support}, {"mode", result.Mode}, {"complete", fmt.Sprint(result.Complete)}}
				addNumber := func(field string, value designmodel.OutputConfigurationNumber) {
					text := value.State + ": " + value.Stored
					if value.Effective != nil {
						text += fmt.Sprintf("; effective=%d", *value.Effective)
					}
					rows = append(rows, []string{field, text})
				}
				addText := func(field string, value designmodel.OutputConfigurationText) {
					text := value.State
					if value.Value != nil {
						text += fmt.Sprintf(": %q", *value.Value)
					}
					rows = append(rows, []string{field, text})
				}
				if q := result.Queue; q != nil {
					addNumber("queue.oi", q.Identity.OI)
					addNumber("queue.version", q.Identity.Version)
					addText("queue.name", q.Identity.Name)
					addNumber("queue.printer_oi", q.PrinterOI)
					addNumber("queue.type", q.QueueType)
					addText("queue.local_file", q.LocalFile)
					addText("queue.file_spec", q.FileSpec)
					addNumber("queue.filename_variable_oi", q.FilenameVariableOI)
					addText("queue.disable_print", q.DisablePrint)
					addNumber("queue.report_file_oi", q.ReportFileOI)
					addNumber("queue.mup_use", q.MUPUse)
					addNumber("queue.sequential_ns_mup", q.SequentialNSMUP)
				}
				if d := result.Device; d != nil {
					addNumber("device.oi", d.Identity.OI)
					addNumber("device.version", d.Identity.Version)
					addText("device.name", d.Identity.Name)
					addNumber("device.pdl_type", d.PDLType)
					addNumber("device.resolution", d.Resolution)
					addNumber("device.y_resolution", d.YResolution)
					addNumber("device.color_type", d.ColorType)
					addNumber("device.image_type", d.ImageType)
					addNumber("device.simplex_duplex", d.SimplexDuplex)
				}
				if result.ReportFileType != nil {
					addNumber("report.file_type", *result.ReportFileType)
				}
				for _, finding := range result.Findings {
					rows = append(rows, []string{finding.Field, finding.Code + ": " + finding.Message})
				}
				for _, unknown := range result.Unknowns {
					rows = append(rows, []string{"unknown", unknown})
				}
				return result, output.Table{Columns: []string{"Field", "Value"}, Rows: rows}, nil
			}, func(app *App, result *exstream.OutputConfiguration, table output.Table) error {
				if err := writePayload(cmd.OutOrStdout(), app.Config.Output, KindOutputConfiguration, *result, table, app.Version); err != nil {
					return err
				}
				if failOn == "findings" && len(result.Findings) > 0 || failOn == "incomplete" && !result.Complete {
					return gateErrorf("output configuration --fail-on %s matched; checks do not certify an Engine run", failOn)
				}
				return nil
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "repository version selection: latest or approved (not runtime selection)")
	cmd.Flags().StringVar(&failOn, "fail-on", "", "exit 5 after writing the report on findings or incomplete coverage")
	return cmd
}
