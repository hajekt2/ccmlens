package cli

import (
	"bytes"
	"encoding/json"
	"io"
)

func typedInputFailure(code, path string, property int, offset int64) error {
	return &typedInputError{Code: code, Path: path, Property: property, Offset: offset}
}

type typedProperty struct {
	raw      json.RawMessage
	property int
	offset   int64
}

// typedObject keeps exact spelling, duplicates and input order observable.
// JSON's case-insensitive struct matching alone is not a strict input boundary.
func typedObject(raw []byte, path string, base int64, names []string) (map[string]typedProperty, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, typedInputFailure("invalid_input", path, 0, base)
	}
	result := make(map[string]typedProperty, len(names))
	ordinal := 0
	for d.More() {
		ordinal++
		token, err = d.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, typedInputFailure("invalid_input", path, ordinal, base+d.InputOffset())
		}
		known := false
		for _, candidate := range names {
			known = known || name == candidate
		}
		if !known {
			return nil, typedInputFailure("unknown_input_field", path, ordinal, base+d.InputOffset())
		}
		if _, exists := result[name]; exists {
			return nil, typedInputFailure("duplicate_input_field", path, ordinal, base+d.InputOffset())
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, typedInputFailure("invalid_input", path+"."+name, ordinal, base+d.InputOffset())
		}
		result[name] = typedProperty{raw: value, property: ordinal, offset: base + d.InputOffset() - int64(len(value))}
	}
	if _, err := d.Token(); err != nil {
		return nil, typedInputFailure("invalid_input", path, ordinal, base+d.InputOffset())
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, typedInputFailure("invalid_input", path, 0, base+d.InputOffset())
	}
	return result, nil
}
