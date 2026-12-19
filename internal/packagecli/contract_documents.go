package packagecli

import (
	"github.com/hajekt2/ccmlens/internal/designstate"
	pubformat "github.com/hajekt2/ccmlens/internal/pub"
	"github.com/hajekt2/ccmlens/internal/statediff"
)

func contractDocuments() ([]contractDocument, error) {
	packaged, err := pubformat.Schemas()
	if err != nil {
		return nil, err
	}
	documents := make([]contractDocument, 0, len(packaged)+2)
	for _, document := range packaged {
		documents = append(documents, contractDocument{document.Kind,
			"schemas/package-cli/" + document.FileName, document.Description, document.Schema})
	}
	state, err := designstate.Schema()
	if err != nil {
		return nil, err
	}
	documents = append(documents, contractDocument{state.Kind,
		"schemas/design-state/" + state.FileName, state.Description, state.Schema})
	// The diff this CLI emits when a side is a design state. It is listed here
	// for the reason the design state is: a consumer enumerating the contract has
	// to find every document this binary can write, whichever CLI owns the shape.
	diff, err := statediff.Schema()
	if err != nil {
		return nil, err
	}
	return append(documents, contractDocument{diff.Kind,
		"schemas/design-state-diff/" + diff.FileName, diff.Description, diff.Schema}), nil
}
