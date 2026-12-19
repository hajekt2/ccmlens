package cli

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/hajekt2/ccmlens/internal/output"
)

// Payload binds a kind to the Go type whose serialization defines it.
type Payload struct {
	Kind        output.Kind
	Type        reflect.Type
	Description string
}

// payloads is the single registry of payload kinds. The schemas published
// under schemas/design-cli and the schemas the contract command serves both
// come from it, so each kind a command writes has one registered shape.

// Payloads returns the registry in kind order. It is exported so the schema
// generator and the contract command read the same list the CLI writes from.
func Payloads() []Payload {
	sorted := append([]Payload(nil), payloads...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Kind < sorted[j].Kind })
	return sorted
}

// PayloadFor returns the registered payload for a kind.
func PayloadFor(kind output.Kind) (Payload, error) {
	for _, payload := range payloads {
		if payload.Kind == kind {
			return payload, nil
		}
	}
	return Payload{}, fmt.Errorf("unknown payload kind %q", kind)
}
