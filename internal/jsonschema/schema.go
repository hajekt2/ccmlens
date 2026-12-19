// Package jsonschema generates JSON Schema 2020-12 documents from the Go types
// that produce this repository's JSON output, and validates JSON values against
// the subset of the vocabulary it emits.
//
// It exists because the JSON these CLIs write is an integration surface with
// thousands of fields. Prose can state the compatibility policy but cannot
// describe every shape, so each schema is generated from the types that
// produce the output.
//
// The generated schemas are deliberately open: a struct emits no
// "additionalProperties": false, because the compatibility policy in
// docs/json-contract.md permits additive fields in a minor release and requires
// consumers to ignore fields they do not recognize. A closed schema would make
// a conforming newer document fail validation against an older schema.
package jsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Vocabulary is the JSON Schema dialect every generated document declares.
const Vocabulary = "https://json-schema.org/draft/2020-12/schema"

// Schema is one schema or subschema. Only the keywords the generator emits are
// modelled; a keyword absent here is a keyword this package neither writes nor
// enforces, which keeps the validator and the generator describing the same
// language.
type Schema struct {
	Version     string  `json:"$schema,omitempty"`
	ID          string  `json:"$id,omitempty"`
	Ref         string  `json:"$ref,omitempty"`
	Title       string  `json:"title,omitempty"`
	Description string  `json:"description,omitempty"`
	Type        TypeSet `json:"type,omitempty"`
	Enum        []any   `json:"enum,omitempty"`
	Const       any     `json:"const,omitempty"`
	// AnyOf carries the nullable form of a reference. "$ref" alongside "type"
	// would mean both must hold, and a reference to an object can never also be
	// null, so a nullable reference has to be a choice between the two.
	AnyOf      []*Schema `json:"anyOf,omitempty"`
	Properties Defs      `json:"properties,omitempty"`
	Required   []string  `json:"required,omitempty"`
	Items      *Schema   `json:"items,omitempty"`
	// AdditionalProperties carries a *Schema for maps with a typed value. It is
	// left nil for structs, which stay open on purpose.
	AdditionalProperties *Schema `json:"additionalProperties,omitempty"`
	Defs                 Defs    `json:"$defs,omitempty"`
}

// Defs is a set of named subschemas. Go's encoding/json writes map keys in
// sorted order, so a generated document is byte-stable for a given set of
// types and compares byte for byte when regenerated.
type Defs map[string]*Schema

// TypeSet is the "type" keyword, which is a string or an array of strings. A
// single type marshals as a bare string so the output reads the way a
// hand-written schema would.
type TypeSet []string

func (t TypeSet) MarshalJSON() ([]byte, error) {
	if len(t) == 1 {
		return json.Marshal(t[0])
	}
	return json.Marshal([]string(t))
}

func (t *TypeSet) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var names []string
		if err := json.Unmarshal(trimmed, &names); err != nil {
			return err
		}
		*t = names
		return nil
	}
	var name string
	if err := json.Unmarshal(trimmed, &name); err != nil {
		return err
	}
	*t = TypeSet{name}
	return nil
}

// Encode renders a schema as the indented JSON that is committed to schemas/.
// It always ends with a newline so the files are well-formed text.
func Encode(schema *Schema) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(schema); err != nil {
		return nil, fmt.Errorf("encode schema: %w", err)
	}
	return out.Bytes(), nil
}
