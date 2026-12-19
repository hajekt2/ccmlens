package statediff

import (
	"fmt"
	"reflect"

	"github.com/hajekt2/ccmlens/internal/jsonschema"
)

// The published contract for a stored diff.
//
// A diff is its own document kind, emitted by both CLIs in the same shape and
// carrying no command envelope, for the same reason the design-state document
// carries none: a stored diff that only the CLI that produced it could read
// would put the coupling back that the shared vocabulary exists to remove.

// SchemaBaseURI is the identity prefix the generated document declares. Nothing
// is fetched from it: a $id is a name, and these schemas travel with the binary
// and the repository rather than being resolved over the network.
const SchemaBaseURI = "https://github.com/hajekt2/ccmlens/schemas/design-state-diff/"

// SchemaFileName is the document's path under schemas/, relative to the
// design-state-diff directory.
var SchemaFileName = fmt.Sprintf("v%d/design-state-diff.json", SchemaVersion)

const schemaDescription = "The classified differences between two Exstream design states, produced by" +
	" comparing two design_state documents from either source: a repository, a compiled package, or one" +
	" of each." +
	"\n\nRead summary.verdict before anything else. no-differences-found is the only value that may be" +
	" read as agreement, because it requires every achievable field to have been possible and no contract" +
	" field family to have gone entirely unobserved. Exact package byte identity is the exception to the" +
	" field-family condition: it proves agreement independently of what the shared projection omits." +
	" Fields outside the participating sources' expressive boundary remain outside the achievable denominator." +
	" no-differences-among-comparable-fields means nothing differed among the fields that" +
	" could be compared and some could not, which is a statement about that fraction and not about the" +
	" design; nothing-comparable means the result says nothing about the design at all." +
	" summary.comparability reports both the achievable denominator, which excludes only" +
	" not-in-source rows, and the contract-total denominator, while limits says in prose what held the" +
	" comparison back." +
	"\n\nlineage and population are the caller's own judgements, recorded here because both change the" +
	" answer and nothing in either input document settles them. lineage says whether an oi names the" +
	" same object on both sides, which holds within one repository lineage - a database and the packages" +
	" built from it - and not across unrelated repositories. population says whether an object only one" +
	" side holds is a difference or was merely never in the other document's scope." +
	"\n\nEvery collection has one documented order, so the same pair of documents always produces a" +
	" byte-identical result." +
	"\n\nUnknown properties are permitted on purpose: a minor release may add optional fields," +
	" and consumers must ignore what they do not recognize." +
	" See docs/design-state-contract.md for the vocabulary the compared documents are written in."

// Schema builds the published document, generated from the types this package
// serializes rather than read from a file, so it cannot describe a shape the
// code does not produce.
func Schema() (jsonschema.NamedSchema, error) {
	schema, err := jsonschema.For(reflect.TypeOf(Result{}), jsonschema.Options{
		ID:          SchemaBaseURI + SchemaFileName,
		Title:       "Exstream design state diff",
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
// the enumerations this package defines. A stored diff outlives the run that
// made it, so a reader has to be able to refuse a document that is not what it
// claims without parsing the rest of it.
func pinDocumentConstants(schema *jsonschema.Schema) error {
	if schema.Ref != "" {
		return fmt.Errorf("schema for %s is a reference, not a document body", Kind)
	}
	for _, pin := range []struct {
		property    string
		value       any
		description string
	}{
		{"schema_version", SchemaVersion,
			"The compatibility boundary for this document. A reader must refuse a version it does not know."},
		{"kind", Kind,
			"Names the document, so a stored file is identified rather than inferred from the fields present."},
	} {
		member, ok := schema.Properties[pin.property]
		if !ok {
			return fmt.Errorf("schema for %s has no %s", Kind, pin.property)
		}
		member.Const = pin.value
		member.Description = pin.description
	}
	for _, closed := range []struct {
		property    string
		values      []any
		description string
	}{
		{"lineage", []any{string(SameLineage), string(UnrelatedLineage)},
			"The caller's judgement about whether an oi names the same object in both documents. Nothing in either document settles it, so it is recorded rather than derived."},
		{"population", []any{string(SamePopulation), string(IntersectingPopulations)},
			"The caller's judgement about whether an object only one side holds is a difference or was outside the other document's scope."},
		{"pairing_rule", []any{PairingIdentityThenName, PairingNameOnly},
			"The rule set this comparison paired under, which follows from lineage."},
	} {
		member, ok := schema.Properties[closed.property]
		if !ok {
			return fmt.Errorf("schema for %s has no %s", Kind, closed.property)
		}
		member.Enum = closed.values
		member.Description = closed.description
	}

	if err := pinDefinition(schema, "statediff.Summary", "verdict",
		[]any{string(VerdictDifferencesFound), string(VerdictNoDifferences),
			string(VerdictNoDifferencesAmongComparable), string(VerdictNothingComparable)},
		"The one-line answer. Only no-differences-found may be read as agreement: it requires every achievable field to have been compared and no contract field family to have gone entirely unobserved, unless exact package byte identity independently proves agreement. Fields outside the participating sources' expressive boundary remain outside the achievable denominator."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "statediff.Finding", "classification",
		[]any{Added, Removed, Moved, PropertyChanged, ContentChanged, Unchanged, NotComparable},
		"What this object's comparison produced. not-comparable means no field of it could be compared at all, and is never collapsed into unchanged."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "statediff.Finding", "paired_by",
		[]any{PairedByIdentity, PairedByName},
		"How this pair was formed: by the contract's primary key (object_type, oi), or by object type and name."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "statediff.NotComparableField", "side",
		[]any{SideLeft, SideRight, SideBoth, SideComparison},
		"Which document declared the field unavailable. comparison is the engine's own refusal rather than a producer's limit."); err != nil {
		return err
	}
	if err := pinDefinition(schema, "statediff.PopulationReport", "mode",
		[]any{string(SamePopulation), string(IntersectingPopulations)},
		"The population judgement this report was produced under."); err != nil {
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

// Encode renders a diff document. It is the one encoder both CLIs use, so a
// stored diff is byte-identical whichever produced it.
func Encode(result Result, compact bool) ([]byte, error) {
	return encodeDocument(result, compact)
}
