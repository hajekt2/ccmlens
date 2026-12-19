package cli

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/jsonschema"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// ContractSummary is one row of `contract list`: enough for a consumer to find
// the schema it needs without knowing the file layout.
type ContractSummary struct {
	Kind        output.Kind `json:"kind"`
	Description string      `json:"description"`
	SchemaFile  string      `json:"schema_file"`
	ShowCommand string      `json:"show_command"`
}

func newContractListCommand(info version.Info, opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:         "list",
		Short:       "List the payload kinds this CLI can write",
		Annotations: map[string]string{"skip_config": "true"},
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			documents, err := contractDocuments()
			if err != nil {
				return err
			}
			summaries := make([]ContractSummary, 0, len(documents))
			rows := make([][]string, 0, len(documents))
			for _, document := range documents {
				summary := ContractSummary{
					Kind:        document.kind,
					Description: document.description,
					SchemaFile:  document.file,
					ShowCommand: "contract show " + string(document.kind),
				}
				summaries = append(summaries, summary)
				rows = append(rows, []string{string(summary.Kind), tableDescription(summary.Description)})
			}
			table := output.Table{Columns: []string{"KIND", "DESCRIPTION"}, Rows: rows}
			return writePayload(cmd.OutOrStdout(), effectiveOutput(*opts), KindContractList, summaries, table, info.Complete())
		},
	}
}

// tableDescription keeps the text list at one row per kind. The design
// documents declare their contract as several paragraphs, and that prose is
// published in full in the JSON row and at the top of the schema itself, so the
// table shows its opening sentence rather than a block that breaks the columns.
func tableDescription(description string) string {
	line, _, _ := strings.Cut(description, "\n")
	return line
}

func newContractShowCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "show <kind>",
		Short: "Print the JSON Schema for one document kind",
		Long: `Print the JSON Schema for one document kind.

A command result's schema describes the whole envelope, not only the payload, so
it can be handed to a validator or a client generator as it stands. The design
documents this CLI writes with app state and app diff, design_state and
design_state_diff, carry their own schema_version and kind instead of the
envelope; their schemas are the ones committed under schemas/design-state and
schemas/design-state-diff, and both CLIs publish them unchanged.`,
		Annotations: map[string]string{"skip_config": "true"},
		Args:        cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := output.Kind(args[0])
			documents, err := contractDocuments()
			if err != nil {
				return err
			}
			var schema *jsonschema.Schema
			for _, document := range documents {
				if document.kind == kind {
					schema = document.schema
					break
				}
			}
			if schema == nil {
				return usageError(fmt.Errorf("unknown payload kind %q; run `contract list` for the kinds this build writes", kind))
			}
			encoded, err := jsonschema.Encode(schema)
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(encoded)
			return err
		},
	}
}
