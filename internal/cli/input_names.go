package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

var inputFieldNames = []string{
	"schema_version", "kind", "version",
}

func canonicalInputField(name string) (string, bool) {
	for _, canonical := range inputFieldNames {
		if strings.EqualFold(name, canonical) {
			return canonical, true
		}
	}
	return "", false
}

func rejectDuplicateInputNames(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			token, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := token.(string)
			if !ok || seen[name] {
				return fmt.Errorf("duplicate or invalid input field %q", token)
			}
			if canonical, known := canonicalInputField(name); known && canonical != name {
				return fmt.Errorf("non-canonical input field %q; use %q", name, canonical)
			}
			seen[name] = true
			if err := rejectDuplicateInputNames(d); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := rejectDuplicateInputNames(d); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected input delimiter")
	}
	_, err = d.Token()
	return err
}
