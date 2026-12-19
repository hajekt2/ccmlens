package statediff

import (
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Turning the two judgements into a command-line surface.
//
// Compare refuses a zero Lineage or Population because both change the answer
// and nothing in either document settles them. That refusal is only worth
// anything if the CLIs do not quietly fill them in, so the parsing lives here,
// once, and both CLIs use it: a value the operator did not state is an error
// carrying the whole explanation, not a default.
//
// The one thing that may be derived is derived from something defensible and
// says so. See SuggestJudgements.

// LineageFlagUsage and PopulationFlagUsage describe the two judgements for the
// flags both CLIs register, so the two surfaces cannot drift into describing the
// same judgement differently. When each flag is required differs between the
// commands, so each command's own help states that once and neither flag
// description repeats it.
const (
	LineageFlagUsage = "same-lineage when both documents come from one repository lineage" +
		" (a database and the packages built from it), unrelated-lineage when they do not"
	PopulationFlagUsage = "same-population when both documents describe the same set of objects," +
		" intersecting-populations when an object only one side holds may simply be outside the other's scope"
)

// ParseLineage reads the operator's lineage judgement.
func ParseLineage(value string) (Lineage, error) {
	switch Lineage(strings.ToLower(strings.TrimSpace(value))) {
	case SameLineage:
		return SameLineage, nil
	case UnrelatedLineage:
		return UnrelatedLineage, nil
	case "":
		return "", fmt.Errorf("--lineage is required (%s or %s). "+
			"An oi names the same object in both documents only within one repository lineage - a database and "+
			"the packages built from it - and nothing in either document settles that, so this tool will not "+
			"assume it: pairing two unrelated repositories by oi would compare a variable with a page",
			SameLineage, UnrelatedLineage)
	default:
		return "", fmt.Errorf("unsupported --lineage %q; expected %s or %s", value, SameLineage, UnrelatedLineage)
	}
}

// ParsePopulation reads the operator's population judgement.
func ParsePopulation(value string) (Population, error) {
	switch Population(strings.ToLower(strings.TrimSpace(value))) {
	case SamePopulation:
		return SamePopulation, nil
	case IntersectingPopulations:
		return IntersectingPopulations, nil
	case "":
		return "", fmt.Errorf("--population is required (%s or %s). "+
			"Whether an object only one side holds was removed or was merely never in the other document's "+
			"scope is a fact about which two documents you chose, not about the design: a repository "+
			"application closure against a package inventory legitimately differ, and reporting that as "+
			"hundreds of removals would be a confident wrong answer",
			SamePopulation, IntersectingPopulations)
	default:
		return "", fmt.Errorf("unsupported --population %q; expected %s or %s",
			value, SamePopulation, IntersectingPopulations)
	}
}

// Suggestion is a defensible guess at the two judgements, with the evidence for
// it, for a CLI to put in front of an operator who stated neither.
//
// It is never applied. It is what the error message says next, so the operator
// is told what the documents look like rather than only that a flag is missing.
// The distinction matters: a suggestion the tool acted on would be a default
// wearing a different name.
type Suggestion struct {
	Lineage    Lineage
	Population Population
	Reason     string
}

// SuggestJudgements reads the two documents' source blocks and says what they
// look like.
//
// The source blocks are its whole evidence, which is why it takes them and not
// the documents: a CLI can refuse an unstated judgement on exactly the evidence
// it would have used after projecting a repository, without projecting one.
//
// Only two shapes are legible from the documents themselves:
//
//  1. A repository document and a package document. The package was probably
//     built from that repository, and the populations are probably different: a
//     package carries functions, rules, queues, styles, locales and paper types
//     that were never in an application closure. Probably is the operative word,
//     and it is why this is a suggestion. Two package documents are probably two
//     builds of one application, which hold the same population.
//  2. Two repository documents naming one profile. That is one database read
//     twice, so it is one lineage and one population.
//
// Everything else - two repository documents from different profiles above all -
// is unknowable from the documents, and no suggestion is made.
func SuggestJudgements(left, right designstate.Source) (Suggestion, bool) {
	switch {
	case left.Type == designstate.SourceRepository && right.Type == designstate.SourceRepository:
		if left.Profile == "" || left.Profile != right.Profile {
			return Suggestion{}, false
		}
		return Suggestion{
			Lineage: SameLineage, Population: SamePopulation,
			Reason: fmt.Sprintf("both documents were read from repository profile %q, so object ids mean the "+
				"same thing and both describe the same application closure", left.Profile),
		}, true
	case left.Type == designstate.SourceRepository || right.Type == designstate.SourceRepository:
		return Suggestion{
			Lineage: SameLineage, Population: IntersectingPopulations,
			Reason: "one document is a repository state and the other a package: if the package was built from " +
				"that repository the object ids match, and a package always carries support objects an " +
				"application closure never held",
		}, true
	default:
		return Suggestion{
			Lineage: SameLineage, Population: SamePopulation,
			Reason: "both documents are packages: if they were built from one repository the object ids match, " +
				"and two builds of one application normally hold the same population",
		}, true
	}
}

// DescribeSuggestion renders a suggestion as the sentence a CLI appends to the
// missing-flag error.
func DescribeSuggestion(suggestion Suggestion) string {
	return fmt.Sprintf("these two documents look like --lineage %s --population %s (%s), but state it yourself: "+
		"this tool will not decide it for you", suggestion.Lineage, suggestion.Population, suggestion.Reason)
}
