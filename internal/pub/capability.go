package pub

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/capability"
)

// CapabilitySchemaVersion is the compatibility boundary for the package CLI's
// discovery document.
const CapabilitySchemaVersion = 1

// CapabilityKind names the package CLI discovery document.
const CapabilityKind = "capabilities"

// GenerationEvidence is one package-format version with its stated support.
type GenerationEvidence struct {
	DesignManagerVersion string         `json:"design_manager_version"`
	Support              string         `json:"support"`
	Decoders             FormatDecoders `json:"decoders"`
	Note                 string         `json:"note"`
}

// CapabilityFormatCoverage is the package CLI's own format coverage. It is
// the one part of the discovery document that is not shared vocabulary: the
// design CLI answers the same question about repository schema versions, in a
// shape that has nothing in common with this one.
type CapabilityFormatCoverage struct {
	ValidatedGeneration string               `json:"validated_generation"`
	ObservedGenerations []GenerationEvidence `json:"observed_generations"`
}

// CapabilityDocument describes the package CLI without opening a package.
// AssessedGeneration is present only when the caller supplies --generation.
type CapabilityDocument struct {
	SchemaVersion      int                      `json:"schema_version"`
	Kind               string                   `json:"kind"`
	CLI                capability.Build         `json:"cli"`
	Contracts          []capability.Contract    `json:"contracts"`
	Operations         []capability.Operation   `json:"operations"`
	FormatCoverage     CapabilityFormatCoverage `json:"format_coverage"`
	AssessedGeneration *FormatGeneration        `json:"assessed_generation,omitempty"`
}

// DescribeGeneration returns the support status for one Design Manager
// version without requiring a package to be opened.
func DescribeGeneration(version uint32) FormatGeneration { return describeGeneration(version) }

// GenerationCoverage returns a copy of the generation table.
func GenerationCoverage() []GenerationEvidence {
	items := make([]GenerationEvidence, 0, len(generationEvidenceTable))
	for _, evidence := range generationEvidenceTable {
		items = append(items, GenerationEvidence{
			DesignManagerVersion: itoa(int(evidence.version)), Support: evidence.support,
			Decoders: evidence.decoders, Note: evidence.note,
		})
	}
	return items
}

// EncodeCapabilityDocument renders the discovery document with the same JSON
// rules as the package report and inspection documents.
func EncodeCapabilityDocument(document *CapabilityDocument, compact bool) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if !compact {
		encoder.SetIndent("", "  ")
	}
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return "", fmt.Errorf("encode the capability document: %w", err)
	}
	return out.String(), nil
}
