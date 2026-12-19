package jsonschema

// NamedSchema is one published contract document.
type NamedSchema struct {
	Kind        string
	FileName    string
	Description string
	Schema      *Schema
}
