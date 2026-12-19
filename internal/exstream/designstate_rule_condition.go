package exstream

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// A rule built with the condition editor stores no RULE_TEXT and no RULETEXT.
// Its logic lives in four columns of the same LIBRARYRULE row: CONDVAROI names
// the variable the condition reads, CONDBIT selects simple-condition mode,
// CONDVALUE is the value compared against, and DEFAULTINCLUDE says what the
// comparison decides. The supported simple condition uses equality. A package
// stores such a condition as a body of exactly one statement - by default,
// include the component when the comparison holds - and ccmlens-package
// reconstructs bodies in that form. This file renders the same body from the
// repository's columns, so condition-editor rules compare against their package
// instead of being declared unreadable on both sides.
//
// The rendering matches the package's reconstruction: no parentheses and a
// two-space INCLUDE indent. Value spelling follows the variable's type:
// booleans render as lowercase true/false whatever case the column stores,
// strings are quoted, numeric types render bare, and a value already stored
// quoted passes through verbatim. A default-include rule excludes when its
// condition holds, so that case renders EXCLUDE.

// ruleConditionEquals is the CONDBIT value that selects the supported simple
// equality condition. Bodyless LIBRARYRULE rows can carry CONDBIT 0 or 1; other
// values fail closed rather than being rendered as a guessed condition mode.
const ruleConditionEquals int64 = 1

// ruleConditionBody renders one stored condition as the source body the
// package's reconstruction produces for it. It returns the body, or a reason
// naming the one fact that stopped it; an empty reason means the body is the
// whole truth the row states.
func (p *designStateProjection) ruleConditionBody(condition RuleCondition) (string, string) {
	value := strings.TrimSpace(condition.Value)
	if condition.VariableOI == 0 && value == "" {
		// The row states neither a body nor a usable condition. There is no
		// logic in this row for either source to carry, so there is nothing to
		// publish and nothing to declare.
		return "", ""
	}
	if condition.Operator != ruleConditionEquals {
		// CONDBIT zero never accompanies a stated condition, so treating it as equality
		// would be a guess.
		return "", "this rule stores a condition whose CONDBIT code " + strconv.FormatInt(condition.Operator, 10) +
			" this build has no word for, so its logic was not rendered"
	}
	name := p.names[designstate.ObjectTypeVariable][condition.VariableOI]
	if name == "" {
		return "", "this rule conditions on variable OI " + strconv.FormatInt(condition.VariableOI, 10) +
			", which resolved to no named variable row this document read, so its condition was not rendered"
	}
	version, known := p.variableVersionByOI[condition.VariableOI]
	if !known {
		return "", "this rule conditions on variable OI " + strconv.FormatInt(condition.VariableOI, 10) +
			", whose row this document did not read, so the type that decides the literal's spelling is unknown"
	}
	settings, read := p.variableSettings[VariableVersion{OI: condition.VariableOI, Version: version}]
	if !read {
		return "", "this rule conditions on variable OI " + strconv.FormatInt(condition.VariableOI, 10) +
			", whose settings were not produced, so the type that decides the literal's spelling is unknown"
	}
	dataTypeCode := settings.Type.ElementDataTypeCode
	if dataTypeCode == "" {
		// The settings row came back without a type - a schema that predates
		// ELEMDATATYPE, or a row that states none. The type decides how the
		// compiler spells the literal, so quoting the value as text would be a
		// guess dressed up as a body.
		return "", "this rule conditions on variable " + name + ", whose element data type was not read, " +
			"so the compared value's spelling is unknown"
	}
	literal, ok := ruleConditionLiteral(dataTypeCode, value)
	if !ok {
		return "", "this rule conditions on variable " + name + ", whose condition this build cannot render: " +
			"element data type " + dataTypeCode + " with stored value " + strconv.Quote(value)
	}
	action := "INCLUDE"
	if condition.DefaultInclude != 0 {
		action = "EXCLUDE"
	}
	return "IF " + name + " = " + literal + " THEN\n  " + action + "\nENDIF", ""
}

// ruleConditionLiteral spells the stored condition value the way a package
// stores the literal for a variable of this element data type. The
// codes are payload.VariableDataTypes positions. It reports false for a type it
// has no evidence for, rather than falling back to one spelling or another.
func ruleConditionLiteral(dataTypeCode, value string) (string, bool) {
	switch dataTypeCode {
	case "2": // boolean
		switch strings.ToLower(value) {
		case "true":
			return "true", true
		case "false":
			return "false", true
		default:
			return "", false
		}
	case "1", "3", "5": // integer, float, currency
		return value, true
	case "0", "4", "7": // string, date, tagged text
		if len(value) >= 2 && strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
			// A value already stored quoted is a stored literal, as the WIP
			// date conditions storing "" show; quoting it again would change it.
			return value, true
		}
		return strconv.Quote(value), true
	default: // placeholder, unknown, none, and anything outside the table
		return "", false
	}
}
