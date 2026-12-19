package cli

import (
	"github.com/hajekt2/ccmlens/internal/capability"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// DesignFormatCoverage is the one part of the discovery document that is not
// shared vocabulary. It states which repository schema version this build
// reads as validated; the package CLI answers the same question about Design
// Manager generations, in a shape that has nothing in common with this one.
type DesignFormatCoverage struct {
	ValidatedRepositoryVersion string `json:"validated_repository_version"`
	OtherRepositoryVersions    string `json:"other_repository_versions"`
	Note                       string `json:"note"`
}

func newCapabilitiesCommand(info version.Info, opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:         "capabilities",
		Short:       "Describe the machine automation contract",
		Annotations: map[string]string{"skip_config": "true"},
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			capabilities := designCapabilities(info.Complete())
			rows := make([][]string, 0, len(capabilities.Operations))
			for _, operation := range capabilities.Operations {
				command := ""
				if len(operation.Commands) != 0 {
					command = operation.Commands[0]
				}
				rows = append(rows, []string{operation.Name, operation.Support, command})
			}
			return writePayload(cmd.OutOrStdout(), effectiveOutput(*opts), KindCapabilities, capabilities,
				output.Table{Columns: []string{"OPERATION", "SUPPORT", "COMMAND"}, Rows: rows}, info.Complete())
		},
	}
}

func rowsCapabilitiesOperation() capability.Operation {
	return capability.Operation{
		Name: capability.OperationRows, Support: capability.Supported,
		Commands:    []string{"db rows TABLE (--key-file REQUEST.json|--history-key-file REQUEST.json|--page) [--after-file PAGE.json] --json"},
		OutputKinds: []string{string(KindDBRows)},
		Bounds:      []string{"One stored table page, default 100 rows, limit 1-1000; exact-key reads return at most one row", "Default 8 MiB serialized envelope and 1 MiB raw cell; explicit maxima 64 MiB and 16 MiB", "Restricted cells are redacted; --include-sensitive requires --output-file and secure no-overwrite creation; compiled body is never fetched"},
		Coverage:    []string{"Independent logical stored reads, not a snapshot or backup; no caller SQL", "Not in the minimal automation command subset; file output requires Linux unnamed-inode and anchored-directory publication; other hosts or unsupported filesystems refuse"},
	}
}

func designFormatCoverage() DesignFormatCoverage {
	return DesignFormatCoverage{
		ValidatedRepositoryVersion: exstream.SupportedRepositorySchemaVersion,
		OtherRepositoryVersions:    "unvalidated",
		Note:                       "A successful connection to another repository version does not establish complete object, relation, or compiled-body coverage.",
	}
}
