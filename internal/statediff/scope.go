package statediff

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// ScopeMismatchError refuses a comparison across two different parts of a
// design.
//
// A document that carries a scope states only the documents it names, so an
// object outside that scope is absent for a reason that has nothing to do with
// the design. Comparing such a document with one over a different scope - or with
// a whole-application document - reports every object of the wider side as
// removed and every object of the narrower side as added, all of them false.
// The judgement cannot be defaulted. Nothing in either document says whether the
// caller meant to compare two scoped exports or to compare one scope against the
// whole design, and the two questions have different answers, so the engine
// refuses and names both scopes. Two documents of the same scope compare
// normally: an export restricted the same way twice is the same population.
type ScopeMismatchError struct {
	// Left and Right are the two documents' scopes, nil for a whole-application
	// document.
	Left  *designstate.DocumentScope
	Right *designstate.DocumentScope
}

func (e ScopeMismatchError) Error() string {
	return "scope: the two documents describe different parts of a design, so each side's objects outside the " +
		"other's scope would read as removed and their fields as not comparable. " +
		"left " + scopeSentence(e.Left) + "; right " + scopeSentence(e.Right) + ". " +
		"Export both sides over the same documents (app state --document) and compare those two documents, " +
		"or compare two whole-application documents"
}

// scopeSentence names one side's scope as a reader would state it.
func scopeSentence(scope *designstate.DocumentScope) string {
	if scope == nil {
		return "is the whole application"
	}
	names := make([]string, 0, len(scope.Documents))
	for _, document := range scope.Documents {
		if document.Name != "" {
			names = append(names, document.Name)
			continue
		}
		names = append(names, "oi "+itoa(document.OI))
	}
	return "is scoped to " + strings.Join(names, ", ")
}

// itoa prints a scope's oi without pulling a formatting dependency into a
// document that has no other number to print.
func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}
