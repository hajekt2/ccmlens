package pub

import (
	"fmt"
	"reflect"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/jsonschema"
)

// SchemaBaseURI is the identity prefix generated documents declare. Nothing is
// fetched from it: a $id is a name, and these schemas travel with the binary
// and the repository rather than being resolved over the network.
const SchemaBaseURI = "https://github.com/hajekt2/ccmlens/schemas/package-cli/"

const schemaCompatibilityNote = "\n\nUnknown properties are permitted on purpose: a minor release may add" +
	" optional fields, and consumers must ignore what they do not recognize." +
	" See docs/package/command-reference.md for the full contract."

// Schemas builds every document this CLI writes.
//
// They are generated from the types the parser actually serializes rather than
// read from a file, so what `contract show` prints is what this binary writes.
// Package comparisons are design-state diffs, so this package publishes only
// the package-specific documents it emits directly. The shared diff schema is
// registered by both CLI contract surfaces from internal/statediff.
func Schemas() ([]jsonschema.NamedSchema, error) {
	capabilities, err := schemaFor(reflect.TypeOf(CapabilityDocument{}), documentSpec{
		Kind:          CapabilityKind,
		FileName:      "v" + itoa(CapabilitySchemaVersion) + "/capabilities.json",
		SchemaVersion: CapabilitySchemaVersion,
		Title:         buildinfo.PackageTool + " capabilities",
		Description: "The released build, JSON contracts, design.* operations, and package-format" +
			" support known to this binary. Validated generations are separated from formats" +
			" that merely decode or parse." + schemaCompatibilityNote,
	})
	if err != nil {
		return nil, err
	}
	report, err := schemaFor(reflect.TypeOf(PackageSnapshot{}), documentSpec{
		Kind:          PackageReportKind,
		FileName:      "v" + itoa(JSONSchemaVersion) + "/package-report.json",
		SchemaVersion: JSONSchemaVersion,
		Title:         buildinfo.PackageTool + " package report",
		Description: "A whole .pub package as this tool's report describes it: the overview, the object" +
			" inventory, and the limits that applied while it was produced. It is also a" +
			" comparison input, which is why it carries the digest of the package bytes" +
			" behind it and the depth it was produced at." + schemaCompatibilityNote,
	})
	if err != nil {
		return nil, err
	}
	inspection, err := schemaFor(reflect.TypeOf(PackageInspection{}), documentSpec{
		Kind:          PackageInspectionKind,
		FileName:      "v" + itoa(InspectionSchemaVersion) + "/package-inspection.json",
		SchemaVersion: InspectionSchemaVersion,
		Title:         buildinfo.PackageTool + " package inspection",
		Description: "What a .pub file is, read without committing to parsing it: the container" +
			" header, the format generation it belongs to and which decoders read that" +
			" generation, and whether a full report could be produced. It is produced for" +
			" files this build cannot parse, which is what separates it from a report." +
			schemaCompatibilityNote,
	})
	if err != nil {
		return nil, err
	}
	search, err := schemaFor(reflect.TypeOf(SearchResult{}), documentSpec{
		Kind:          PackageSearchKind,
		FileName:      "v" + itoa(SearchSchemaVersion) + "/package-search.json",
		SchemaVersion: SearchSchemaVersion,
		Title:         buildinfo.PackageTool + " package search",
		Description: "Fields of one .pub package that contain a literal term, in package report" +
			" object order, one page at a time. Each hit names the object and the report field it" +
			" matched, and carries a snippet bounded to 160 characters rather than the whole field." +
			" An empty hits array means no field matched, not that search is unavailable." + schemaCompatibilityNote,
	})
	if err != nil {
		return nil, err
	}
	// Search always reads at detailed depth, so the document says so instead of
	// leaving a reader to infer that wording and source were in scope.
	if mode, ok := search.Schema.Properties["json_mode"]; ok {
		mode.Const = string(JSONModeDetailed)
		mode.Enum = nil
		mode.Description = "The depth the search read the package at. Search is always detailed, so wording and source are in scope."
	}
	failure, err := schemaFor(reflect.TypeOf(ErrorDocument{}), documentSpec{
		Kind:          ErrorKind,
		FileName:      "v" + itoa(ErrorSchemaVersion) + "/error.json",
		SchemaVersion: ErrorSchemaVersion,
		Title:         buildinfo.PackageTool + " error",
		Description: "A failed run, written to standard error when --format json is requested." +
			" Standard output stays reserved for the report or the diff, so a caller piping it" +
			" into a decoder never receives an error where a payload belongs." + schemaCompatibilityNote,
	})
	if err != nil {
		return nil, err
	}
	return []jsonschema.NamedSchema{capabilities, report, search, inspection, failure}, nil
}

type documentSpec struct {
	Kind          string
	FileName      string
	SchemaVersion int
	Title         string
	Description   string
}

func schemaFor(target reflect.Type, spec documentSpec) (jsonschema.NamedSchema, error) {
	schema, err := jsonschema.For(target, jsonschema.Options{
		ID:          SchemaBaseURI + spec.FileName,
		Title:       spec.Title,
		Description: spec.Description,
	})
	if err != nil {
		return jsonschema.NamedSchema{}, fmt.Errorf("generate schema for %s: %w", spec.Kind, err)
	}
	if err := pinDocumentConstants(schema, spec); err != nil {
		return jsonschema.NamedSchema{}, err
	}
	return jsonschema.NamedSchema{Kind: spec.Kind, FileName: spec.FileName, Description: spec.Description, Schema: schema}, nil
}

// pinDocumentConstants fixes the two members that identify the document, and
// closes json_mode to the two depths the CLI accepts. A stored report outlives
// the run that made it, so a reader has to be able to refuse a document that is
// not what it claims without parsing the rest of it.
func pinDocumentConstants(schema *jsonschema.Schema, spec documentSpec) error {
	if schema.Ref != "" {
		return fmt.Errorf("schema for %s is a reference, not a document body", spec.Kind)
	}
	versionProperty, ok := schema.Properties["schema_version"]
	if !ok {
		return fmt.Errorf("schema for %s has no schema_version", spec.Kind)
	}
	versionProperty.Const = spec.SchemaVersion
	versionProperty.Description = "The compatibility boundary for this document. A reader must refuse a version it does not know."

	kindProperty, ok := schema.Properties["kind"]
	if !ok {
		return fmt.Errorf("schema for %s has no kind", spec.Kind)
	}
	kindProperty.Const = spec.Kind
	kindProperty.Description = "Names the document, so a stored file is identified rather than inferred from the fields present."

	if mode, ok := schema.Properties["json_mode"]; ok {
		mode.Enum = []any{string(JSONModeStandard), string(JSONModeDetailed)}
		mode.Description = "The depth this document was produced at. Code, arguments, and wording exist in detailed only."
	}
	return nil
}

func itoa(value int) string { return fmt.Sprintf("%d", value) }
