package statediff

import (
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// indexSharedVariables records only names that identify one variable on each
// side and the same OI in the declared repository lineage. A dotted source token
// may be a library-qualified variable reference, but its last segment is not
// enough to prove that unless the two documents independently resolve it to the
// same object.
func (e *engine) indexSharedVariables() {
	e.sharedVariables = map[string]int64{}
	if e.options.Lineage != SameLineage {
		return
	}
	left := uniqueVariables(e.left)
	right := uniqueVariables(e.right)
	for name, oi := range left {
		if oi > 0 && right[name] == oi {
			e.sharedVariables[name] = oi
		}
	}
}

// indexVariableTypes records the element data type each document states for a
// variable name, which is what decides how the compiler spells a literal. A name
// the rows of one document disagree about stays unusable, because nothing is
// established for it then.
func (e *engine) indexVariableTypes() {
	e.variableTypesLeft = variableElementDataTypes(e.left)
	e.variableTypesRight = variableElementDataTypes(e.right)
}

func variableElementDataTypes(state designstate.DesignState) map[string]string {
	types := map[string]string{}
	conflicted := map[string]bool{}
	for _, object := range state.Objects {
		identity := object.Identity
		if identity.ObjectType != designstate.ObjectTypeVariable || identity.Name == "" {
			continue
		}
		dataType := variableElementDataType(object)
		if previous, exists := types[identity.Name]; exists {
			if previous != dataType {
				conflicted[identity.Name] = true
			}
			continue
		}
		types[identity.Name] = dataType
	}
	for name := range conflicted {
		types[name] = ""
	}
	return types
}

// variableElementDataType is the element data type word one variable states, or
// empty where its settings or that member are not stated.
func variableElementDataType(object designstate.Object) string {
	settings := object.VariableSettings
	if settings == nil || settings.Type == nil || settings.Type.DataType == nil {
		return ""
	}
	return *settings.Type.DataType
}

func uniqueVariables(state designstate.DesignState) map[string]int64 {
	variables := map[string]int64{}
	for _, object := range state.Objects {
		identity := object.Identity
		if identity.ObjectType != designstate.ObjectTypeVariable || identity.Name == "" || identity.OI == 0 {
			continue
		}
		if previous, exists := variables[identity.Name]; exists && previous != identity.OI {
			variables[identity.Name] = -1
			continue
		}
		variables[identity.Name] = identity.OI
	}
	return variables
}

// codeTextsEquivalent reports whether the two bodies state the same code. Byte
// equality settles it for every authored body. Two further readings are allowed,
// each of them for a pair of bodies the two sources write differently without
// stating anything different: a reconstructed condition-editor rule whose
// compared literal is spelled two ways, and a qualified variable name on one
// side against the bare name on the other.
func (e *engine) codeTextsEquivalent(left, right designstate.Object) bool {
	if left.Code == nil || right.Code == nil {
		return left.Code == nil && right.Code == nil
	}
	if left.Code.Text == right.Code.Text {
		return true
	}
	if left.Code.Origin == designstate.CodeReconstructed && right.Code.Origin == designstate.CodeReconstructed &&
		e.reconstructedConditionValuesEqual(left.Code.Text, right.Code.Text) {
		return true
	}
	if len(e.sharedVariables) == 0 {
		return false
	}
	return normalizeQualifiedVariables(left.Code.Text, e.sharedVariables) ==
		normalizeQualifiedVariables(right.Code.Text, e.sharedVariables)
}

// normalizeQualifiedVariables removes a dotted library/folder prefix only from
// code tokens whose final segment is a shared, uniquely resolved variable. Text
// inside string literals and line comments is copied verbatim.
func normalizeQualifiedVariables(code string, shared map[string]int64) string {
	var out strings.Builder
	out.Grow(len(code))
	for at := 0; at < len(code); {
		switch {
		case code[at] == '/' && at+1 < len(code) && code[at+1] == '/':
			end := strings.IndexByte(code[at:], '\n')
			if end < 0 {
				out.WriteString(code[at:])
				return out.String()
			}
			out.WriteString(code[at : at+end+1])
			at += end + 1
		case code[at] == '\'' || code[at] == '"':
			quote := code[at]
			start := at
			at++
			for at < len(code) {
				if code[at] == quote {
					at++
					if at < len(code) && code[at] == quote {
						at++
						continue
					}
					break
				}
				at++
			}
			out.WriteString(code[start:at])
		case codeIdentifierStart(code[at]):
			start := at
			at = codeIdentifierEnd(code, at)
			segments := 1
			for at < len(code) && code[at] == '.' && at+1 < len(code) && codeIdentifierStart(code[at+1]) {
				segments++
				at = codeIdentifierEnd(code, at+1)
			}
			token := code[start:at]
			if segments > 1 {
				last := token[strings.LastIndexByte(token, '.')+1:]
				if shared[last] > 0 {
					out.WriteString(last)
					continue
				}
			}
			out.WriteString(token)
		default:
			out.WriteByte(code[at])
			at++
		}
	}
	return out.String()
}

// reconstructedCondition is the one statement a rule built with the condition
// editor compiles to, as each reconstructor writes it: an IF over one variable
// compared with one literal, one action, and ENDIF.
type reconstructedCondition struct {
	variable string
	value    string
	action   string
}

// currencyElementDataType is the element data type word whose compiled literal
// spelling this comparison reads: payload.VariableDataTypes position 5.
const currencyElementDataType = "currency"

// parseReconstructedCondition reads exactly that shape and refuses every other
// body, so a body of another shape keeps the comparison it had.
func parseReconstructedCondition(body string) (reconstructedCondition, bool) {
	if !strings.HasPrefix(body, "IF ") || !strings.HasSuffix(body, "\nENDIF") {
		return reconstructedCondition{}, false
	}
	lines := strings.Split(strings.TrimSuffix(body, "\nENDIF"), "\n")
	if len(lines) != 2 {
		return reconstructedCondition{}, false
	}
	head, ok := strings.CutSuffix(lines[0], " THEN")
	if !ok {
		return reconstructedCondition{}, false
	}
	variable, value, ok := strings.Cut(strings.TrimPrefix(head, "IF "), " = ")
	if !ok || !codeIdentifier(variable) {
		return reconstructedCondition{}, false
	}
	condition := reconstructedCondition{variable: variable, value: value}
	switch lines[1] {
	case "  INCLUDE":
		condition.action = "INCLUDE"
	case "  EXCLUDE":
		condition.action = "EXCLUDE"
	default:
		return reconstructedCondition{}, false
	}
	return condition, true
}

// reconstructedConditionValuesEqual reports whether two reconstructed bodies are
// one condition stated twice. Both must be the simple condition shape, with the
// variable, the operator and the action written identically, and both documents
// must state the currency element data type for that variable; the one
// difference read here is the spelling of the compared numeric literal.
//
// Why currency only: the repository row stores CONDVALUE as typed, while the
// compiled form stores a currency literal with six decimals, so a currency
// condition's stored 0 is 0.000000 in the package. This comparison reads that
// spelling for currency only, so a variable either document does not state, or
// states as anything but currency, falls through to the comparison that reads
// the two bodies as different.
//
// The tokens are then compared as exact decimals and never as floats, so two
// spellings of one value agree while a rounded or different number, a quoted
// string, a boolean and any other shape stay different.
func (e *engine) reconstructedConditionValuesEqual(left, right string) bool {
	leftCondition, ok := parseReconstructedCondition(left)
	if !ok {
		return false
	}
	rightCondition, ok := parseReconstructedCondition(right)
	if !ok {
		return false
	}
	if leftCondition.variable != rightCondition.variable || leftCondition.action != rightCondition.action {
		return false
	}
	// payload.VariableDataTypes position 5 is currency, the word both documents
	// publish for it; an empty word is a type one of them did not state.
	if e.variableTypesLeft[leftCondition.variable] != currencyElementDataType ||
		e.variableTypesRight[leftCondition.variable] != currencyElementDataType {
		return false
	}
	leftNegative, leftInteger, leftFraction, ok := exactDecimal(leftCondition.value)
	if !ok {
		return false
	}
	rightNegative, rightInteger, rightFraction, ok := exactDecimal(rightCondition.value)
	if !ok {
		return false
	}
	return leftNegative == rightNegative && leftInteger == rightInteger && leftFraction == rightFraction
}

// exactDecimal splits one plain decimal token into its sign and its digits with
// every spelling-only zero removed: leading zeros of the integer part and
// trailing zeros of the fraction part. It refuses any other token - an exponent,
// a leading plus, a missing part, a non-digit - because only a plain decimal is
// a value both renderers can write more than one way.
func exactDecimal(token string) (negative bool, integer, fraction string, ok bool) {
	if negative = strings.HasPrefix(token, "-"); negative {
		token = token[1:]
	}
	integer, fraction = token, ""
	if at := strings.IndexByte(token, '.'); at >= 0 {
		integer, fraction = token[:at], token[at+1:]
		if fraction == "" {
			return false, "", "", false
		}
	}
	if integer == "" || !decimalDigits(integer) || !decimalDigits(fraction) {
		return false, "", "", false
	}
	integer = strings.TrimLeft(integer, "0")
	fraction = strings.TrimRight(fraction, "0")
	if integer == "" {
		integer = "0"
		if fraction == "" {
			// A negative zero is the same value as zero.
			negative = false
		}
	}
	return negative, integer, fraction, true
}

func decimalDigits(value string) bool {
	for at := 0; at < len(value); at++ {
		if value[at] < '0' || value[at] > '9' {
			return false
		}
	}
	return true
}

// codeIdentifier reports whether the token is one identifier and nothing else.
func codeIdentifier(token string) bool {
	return token != "" && codeIdentifierStart(token[0]) && codeIdentifierEnd(token, 0) == len(token)
}

func codeIdentifierStart(value byte) bool {
	return value == '_' || value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z'
}

func codeIdentifierEnd(code string, at int) int {
	at++
	for at < len(code) {
		value := code[at]
		if !codeIdentifierStart(value) && (value < '0' || value > '9') {
			break
		}
		at++
	}
	return at
}
