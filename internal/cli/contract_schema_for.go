package cli

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/jsonschema"
	"github.com/hajekt2/ccmlens/internal/output"
)

// SchemaFor builds the schema for one payload kind: the whole envelope, with
// the kind's own payload under "data".
//
// The document is generated from the types this build actually serializes
// rather than read from a file, so what `contract show` prints is what this
// binary writes.
func SchemaFor(kind output.Kind) (jsonschema.NamedSchema, error) {
	payload, err := PayloadFor(kind)
	if err != nil {
		return jsonschema.NamedSchema{}, err
	}
	schema, err := jsonschema.For(envelopeType(payload.Type), jsonschema.Options{
		ID:    SchemaBaseURI + string(kind) + ".json",
		Title: buildinfo.DesignTool + " " + string(kind),
		Description: payload.Description +
			"\n\nThe envelope is identical for every kind; only \"data\" differs." +
			"\n\nUnknown properties are permitted on purpose: a minor release may add" +
			" optional fields, and consumers must ignore what they do not recognize." +
			" See docs/json-contract.md for the full compatibility policy.",
	})
	if err != nil {
		return jsonschema.NamedSchema{}, fmt.Errorf("generate schema for %s: %w", kind, err)
	}
	if err := pinEnvelopeConstants(schema, kind); err != nil {
		return jsonschema.NamedSchema{}, err
	}
	return jsonschema.NamedSchema{
		Kind:        string(kind),
		FileName:    string(kind) + ".json",
		Description: payload.Description,
		Schema:      schema,
	}, nil
}
