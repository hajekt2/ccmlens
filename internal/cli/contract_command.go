package cli

import (
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// newContractCommand serves the JSON contract from the binary itself.
//
// A consumer that pins to a build should be able to ask that build what it
// emits. Reading the schema out of the repository instead would answer for
// whichever checkout happened to be at hand, which is the same class of mistake
// as documenting a format in prose and hoping the code agrees.
//
// It needs no database, so it works before a profile is configured.
func newContractCommand(info version.Info, opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "contract",
		Short: "Describe the JSON this CLI writes",
		Long: `Describe the JSON this CLI writes.

Every JSON document is an envelope of schema_version, kind, generator, and data.
The kind names the shape under data, so a stored or piped document identifies
itself. The schemas are JSON Schema 2020-12, generated from the types this build
serializes, and are also committed under schemas/design-cli.

The schemas stay open to unknown properties on purpose: a minor release may add
optional fields, and a consumer must ignore what it does not recognize.`,
		Annotations: map[string]string{"skip_config": "true"},
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newContractListCommand(info, opts), newContractShowCommand())
	return cmd
}
