package designmodel

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// CodeNameTarget and CodeScopeFolder retain the exact selected identity/scope.
// Their names are not trimmed.
type CodeNameTarget struct {
	Name   string
	Folder int64
}
type CodeScopeFolder struct {
	Name   string
	Parent int64
}

// ExplicitCodeName chooses a compiled reference name: use a bare name in the
// same scope or for a unique identity; otherwise walk owner ancestry until the
// target scope, retaining nearer duplicate shadows.
func ExplicitCodeName(target CodeNameTarget, matches []CodeNameTarget, owner int64, folders map[int64]CodeScopeFolder) (string, error) {
	if target.Name == "" {
		return "", nil
	}
	if target.Folder == owner || len(matches) < 2 {
		return target.Name, nil
	}
	shadowed := false
	seen := map[int64]bool{}
	for scope := owner; ; {
		if seen[scope] {
			return "", fmt.Errorf("name fixup: cyclic owner scope ancestry at %d", scope)
		}
		seen[scope] = true
		foundTarget := false
		for _, match := range matches {
			if match.Folder == scope {
				if target.Folder == scope {
					foundTarget = true
				} else {
					shadowed = true
				}
			}
		}
		if foundTarget && !shadowed {
			return target.Name, nil
		}
		if foundTarget || scope == 0 {
			break
		}
		folder, ok := folders[scope]
		if !ok {
			return "", fmt.Errorf("name fixup: missing owner scope folder %d", scope)
		}
		scope = folder.Parent
	}
	prefix := "_Exstream"
	if target.Folder < 0 {
		return "", fmt.Errorf("name fixup: unsupported target scope %d", target.Folder)
	}
	if target.Folder > 0 {
		var err error
		prefix, err = CodeScopePath(target.Folder, folders)
		if err != nil {
			return "", err
		}
	}
	separator := "."
	if unicode.IsDigit(rune(utf16.Encode([]rune(target.Name))[0])) {
		separator = ". "
	}
	return prefix + separator + target.Name, nil
}

// CodeScopePath returns the folder path for a code scope, without truncation. A
// truncated path does not identify a folder, so it is refused.
func CodeScopePath(scope int64, folders map[int64]CodeScopeFolder) (string, error) {
	var names []string
	remaining := 9999
	seen := map[int64]bool{}
	for scope != 0 {
		if seen[scope] {
			return "", fmt.Errorf("name fixup: cyclic target scope ancestry at %d", scope)
		}
		seen[scope] = true
		folder, ok := folders[scope]
		if !ok || folder.Name == "" {
			return "", fmt.Errorf("name fixup: missing target scope folder %d", scope)
		}
		name := QuoteCodeScopeFolder(folder.Name)
		rawLength := len(utf16.Encode([]rune(folder.Name)))
		if len(names) > 0 && remaining < rawLength+5 {
			return "", fmt.Errorf("name fixup: target scope path exceeds the qualified-name length")
		}
		if len(names) == 0 {
			remaining -= len(utf16.Encode([]rune(name)))
		} else {
			remaining -= rawLength
		}
		names = append(names, name)
		scope = folder.Parent
	}
	for a, b := 0, len(names)-1; a < b; a, b = a+1, b-1 {
		names[a], names[b] = names[b], names[a]
	}
	return strings.Join(names, "."), nil
}

// QuoteCodeScopeFolder quotes folder names when they need it. Only folder names
// are quoted; object NAME stays verbatim.
func QuoteCodeScopeFolder(name string) string {
	name = strings.TrimSpace(name)
	quoted := name == ""
	for i, unit := range utf16.Encode([]rune(name)) {
		r := rune(unit)
		if strings.ContainsRune("!&()*+,-/<> =\\\\.", r) || unicode.IsSpace(r) || r == 0xa0 || (i == 0 && unicode.IsDigit(r)) {
			quoted = true
			break
		}
	}
	if quoted {
		return "\"" + name + "\""
	}
	return name
}
