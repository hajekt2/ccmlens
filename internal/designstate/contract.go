package designstate

import (
	"fmt"
	"reflect"

	"github.com/hajekt2/ccmlens/internal/jsonschema"
)

// SchemaBaseURI is the identity prefix the generated document declares. Nothing
// is fetched from it: a $id is a name, and these schemas travel with the binary
// and the repository rather than being resolved over the network.
const SchemaBaseURI = "https://github.com/hajekt2/ccmlens/schemas/design-state/"

// SchemaFileName is the document's path under schemas/, relative to the
// design-state directory.
var SchemaFileName = fmt.Sprintf("v%d/design-state.json", SchemaVersion)

const schemaDescription = "One Exstream design as a comparable state, emitted by both CLIs in the same" +
	" shape so a repository and a compiled package can be diffed against each other." +
	" Objects are paired by oi, which is the same number on both sides: a package catalog row's" +
	" local id is the database OI it was built from." +
	"\n\nAbsence is declared, not inferred. The availability list names the" +
	" contract paths this document could not fill, as not-in-source when the source type cannot" +
	" carry the field, not-decoded when it carries it and this build does not read it yet, and" +
	" not-stated when this build read it and this particular row never stated it." +
	" All three mean not-comparable; a path the document does not name is comparable, and no value" +
	" there is a real emptiness. A second list, object_type_availability, names the object classes a" +
	" source cannot carry at all, so an object of one of those classes in the other document of a" +
	" comparison is outside that source's boundary rather than an object it holds alone." +
	"\n\nEvery collection has one documented order, so the same state rendered twice is" +
	" byte-identical. Versions are integer hundredths: 100 is design version 1.00." +
	"\n\nUnknown properties are permitted on purpose: a minor release may add optional fields," +
	" and consumers must ignore what they do not recognize." +
	" See docs/design-state-contract.md for the full contract."

// Schema builds the published document, generated from the types this package
// defines rather than read from a file, so it cannot describe a shape the code
// does not produce.
func Schema() (jsonschema.NamedSchema, error) {
	schema, err := jsonschema.For(reflect.TypeOf(DesignState{}), jsonschema.Options{
		ID:          SchemaBaseURI + SchemaFileName,
		Title:       "Exstream design state",
		Description: schemaDescription,
	})
	if err != nil {
		return jsonschema.NamedSchema{}, fmt.Errorf("generate schema for %s: %w", Kind, err)
	}
	if err := pinDocumentConstants(schema); err != nil {
		return jsonschema.NamedSchema{}, err
	}
	return jsonschema.NamedSchema{Kind: Kind, FileName: SchemaFileName, Description: schemaDescription, Schema: schema}, nil
}

// pinDocumentConstants fixes the members that identify the document and closes
// the enumerations the contract defines. A stored state outlives the run that
// made it, so a reader has to be able to refuse a document that is not what it
// claims without parsing the rest of it.
func pinDocumentConstants(schema *jsonschema.Schema) error {
	if schema.Ref != "" {
		return fmt.Errorf("schema for %s is a reference, not a document body", Kind)
	}
	version, ok := schema.Properties["schema_version"]
	if !ok {
		return fmt.Errorf("schema for %s has no schema_version", Kind)
	}
	version.Const = SchemaVersion
	version.Description = "The compatibility boundary for this document. A reader must refuse a version it does not know."

	kind, ok := schema.Properties["kind"]
	if !ok {
		return fmt.Errorf("schema for %s has no kind", Kind)
	}
	kind.Const = Kind
	kind.Description = "Names the document, so a stored file is identified rather than inferred from the fields present."

	depth, ok := schema.Properties["depth"]
	if !ok {
		return fmt.Errorf("schema for %s has no depth", Kind)
	}
	depth.Enum = []any{string(DepthStandard), string(DepthDetailed)}
	depth.Description = "The depth this document was produced at. Code bodies and wording exist in detailed only."

	coverage, ok := schema.Properties["coverage"]
	if !ok {
		return fmt.Errorf("schema for %s has no coverage", Kind)
	}
	coverage.Enum = []any{string(CoverageHierarchy), string(CoverageInventory), string(CoverageBoth)}
	coverage.Description = "Which structural projections this document populates. An unclaimed collection is empty because it was not produced, not because the design has none."

	scope, ok := schema.Properties["scope"]
	if !ok {
		return fmt.Errorf("schema for %s has no scope", Kind)
	}
	scope.Description = "Absent when the document describes the subject's whole design. Present when it was restricted to the named documents: their node subtrees, the wording those subtrees own, and the objects those nodes and their wording reference. In a scoped document an absent object or node is outside the scope rather than absent from the design, and two documents may be compared only when both are unscoped or both name the same documents."

	if err := pinDefinition(schema, "designstate.Source", "type",
		[]any{string(SourceRepository), string(SourcePackage)},
		"Which input this document was read from. A repository document carries profile, mode, and dialect; a package document carries file, sha256, and format_generation."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "designstate.FieldAvailability", "state",
		availabilityEnum(),
		"Why the declared path could not be filled at full fidelity. not-in-source, not-decoded and not-stated all mean not-comparable: the source type cannot carry the field, the source carries it and this build does not read it yet, and this particular row never stated it. available exists to narrow a broader declaration. partial means the value is reported at the reduced fidelity the declaration names and still compares."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "designstate.ObjectTypeAvailability", "state",
		availabilityEnum(),
		"Which object class this document's source declares it cannot carry at all. An object of a declared class in the other document of a comparison is outside this source's boundary rather than an object this document holds alone."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "designstate.Code", "origin",
		[]any{CodeStoredSource, CodeReconstructed},
		"Whether the body is the source the author wrote or a reconstruction from the compiled form. Two bodies of different origin may differ without differing in meaning."); err != nil {
		return err
	}
	return nil
}

// pinDefinition closes one property of a hoisted definition. It reports a
// missing definition rather than skipping, so renaming a type without updating
// this list fails the generator instead of silently publishing an open field.
func pinDefinition(schema *jsonschema.Schema, definition, property string, values []any, description string) error {
	target, ok := schema.Defs[definition]
	if !ok {
		return fmt.Errorf("schema for %s has no definition %s", Kind, definition)
	}
	member, ok := target.Properties[property]
	if !ok {
		return fmt.Errorf("schema for %s: definition %s has no %s", Kind, definition, property)
	}
	member.Enum = values
	member.Description = description
	return nil
}

// availabilityEnum publishes the states from the one list that defines them, so
// the schema cannot refuse a state the type allows.
func availabilityEnum() []any {
	values := make([]any, 0, len(Availabilities))
	for _, state := range Availabilities {
		values = append(values, string(state))
	}
	return values
}
