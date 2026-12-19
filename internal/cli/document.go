package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newDocumentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "document",
		Aliases: []string{"doc"},
		Short:   "Inspect Exstream document objects",
	}

	cmd.AddCommand(newDocumentDescribeCommand())

	return cmd
}

func newDocumentDescribeCommand() *cobra.Command {
	var mode string
	var references bool
	cmd := &cobra.Command{
		Use:   "describe <document-name>",
		Short: "Describe an Exstream document with pages, sections, paragraphs, and component references",
		Long: `Describe an Exstream document from DOCUMENT.

The command resolves the selected document version, then follows DOCUMENT_X_MESSAGE,
DOCUMENT_X_SECTION, SECTION_X_PARA, and COMPONENT. It reports component reference
OIs without decoding proprietary binary content blobs.

With --references it also lists the variables, rules, functions, data files and
data fields the document uses. Each entry carries the role "app content-tree"
gives the same edge and the document path that reaches it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.DocumentDescription, output.Table, error) {
				describe := store.DocumentDescription
				if references {
					describe = store.DocumentDescriptionWithReferences
				}
				description, err := describe(ctx, args[0], mode)
				if err != nil {
					return exstream.DocumentDescription{}, output.Table{}, err
				}
				return description, documentDescriptionTable(description), nil
			}, func(app *App, description exstream.DocumentDescription, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDocumentDescribe, description, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	cmd.Flags().BoolVar(&references, "references", false, "also list the variables, rules, functions, data files and data fields the document uses")
	return cmd
}
