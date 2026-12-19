package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Input is bounded before decoding. Reuse the duplicate-name walker, but never
// expose its diagnostics (or JSON decoder diagnostics) containing private input.
func readCatalogRowsJSON(path string, limit int64, result any) error {
	fail := fmt.Errorf("invalid, oversized or unreadable catalog row request file")
	entry, err := os.Lstat(path)
	if err != nil || !entry.Mode().IsRegular() {
		return fail
	}
	f, err := os.Open(path)
	if err != nil {
		return fail
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return fail
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit || (!utf8.Valid(raw) || !catalogRowsValidEscapes(raw)) {
		return fail
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if err := rejectDuplicateInputNames(d); err != nil {
		return fail
	}
	if _, err := d.Token(); err != io.EOF {
		return fail
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(result); err != nil {
		return fail
	}
	if err := catalogRowsInputNames(raw, reflect.TypeOf(result).Elem()); err != nil {
		return fail
	}
	return nil
}

// encoding/json also accepts case-insensitive aliases. Require exact names.
func catalogRowsInputNames(raw []byte, t reflect.Type) error {
	if t.Kind() == reflect.Pointer {
		return catalogRowsInputNames(raw, t.Elem())
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if t == reflect.TypeFor[catalogRowsCalendar]() {
			return fmt.Errorf("calendar requires seven explicit JSON integers")
		}
		return nil
	}
	switch t.Kind() {
	case reflect.Struct:
		names := []string{}
		fields := map[string]reflect.Type{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name != "-" {
				names = append(names, name)
				fields[name] = f.Type
			}
		}
		properties, err := typedObject(raw, "$", 0, names)
		if err != nil {
			return err
		}
		if t == reflect.TypeFor[catalogRowsCalendar]() {
			if len(properties) != len(fields) {
				return fmt.Errorf("calendar requires seven explicit JSON integers")
			}
			for _, p := range properties {
				if bytes.Equal(bytes.TrimSpace(p.raw), []byte("null")) {
					return fmt.Errorf("calendar requires seven explicit JSON integers")
				}
			}
		}
		for name, p := range properties {
			if err := catalogRowsInputNames(p.raw, fields[name]); err != nil {
				return err
			}
		}
	case reflect.Slice:
		var elements []json.RawMessage
		if err := json.Unmarshal(raw, &elements); err != nil {
			return err
		}
		for _, element := range elements {
			if err := catalogRowsInputNames(element, t.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

// encoding/json replaces unpaired UTF-16 escapes with U+FFFD. Refuse rather
// than silently changing the requested stored text key. Paired escapes are valid.
func catalogRowsValidEscapes(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+5 > len(raw) {
			return false
		}
		n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if n < 0xd800 || n > 0xdfff {
			continue
		}
		if n > 0xdbff || i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}
