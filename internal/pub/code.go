package pub

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Artifact kinds. They match the collection names stored in a body's own header,
// so the header can be checked against the kind and local id it was read for.
const (
	formulaKind  = "formula"
	functionKind = "function"
	ruleKind     = "rule"
)

// codeRecords holds the object records the compiled bodies are read from, one map
// per owning class. A local id absent from a map did not resolve and reports no
// code rather than an approximation.
type codeRecords struct {
	variables map[uint32]variableRecord
	functions map[uint32]functionRecord
	rules     map[uint32]ruleRecord
}

func readCodeRecords(data []byte, catalog *packageCatalog) codeRecords {
	return codeRecords{
		variables: readVariableRecords(data, catalog),
		functions: readFunctionRecords(data, catalog),
		rules:     readRuleRecords(data, catalog),
	}
}

func resolveCodeText(text string, variableNames, functionNames, ruleNames map[uint32]string) string {
	// Formula is singular in the package source; function and rule collections are plural.
	text = replaceNamedHeader(text, regexp.MustCompile(`_formula\['formula([0-9]+)'\]`), variableNames, "formula", "_formula['", "']")
	text = replaceNamedHeader(text, regexp.MustCompile(`_functions\['function([0-9]+)'\]`), functionNames, "function", "_functions['", "']")
	text = replaceNamedHeader(text, regexp.MustCompile(`_rules\['rule([0-9]+)'\]`), ruleNames, "rule", "_rules['", "']")
	text = replaceNamedHeader(text, regexp.MustCompile(`callSubfunction\('function([0-9]+)'`), functionNames, "function", "callSubfunction('", "'")
	text = replaceNamedHeader(text, regexp.MustCompile(`setInclude\('rule([0-9]+)'`), ruleNames, "rule", "setInclude('", "'")
	variableCall := regexp.MustCompile(`UserLogic\.(getValue|getValueWithType|getValueAt|getVarByRef|setValue|setValueAt)\(([0-9]+)`)
	text = variableCall.ReplaceAllStringFunc(text, func(match string) string {
		parts := variableCall.FindStringSubmatch(match)
		id64, _ := strconv.ParseUint(parts[2], 10, 32)
		name, ok := variableNames[uint32(id64)]
		if !ok {
			name = parts[2]
		}
		return "UserLogic." + parts[1] + "(" + name
	})
	return text
}

func replaceNamedHeader(text string, pattern *regexp.Regexp, names map[uint32]string, fallback, prefix, suffix string) string {
	return pattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := pattern.FindStringSubmatch(match)
		id64, _ := strconv.ParseUint(parts[1], 10, 32)
		name, ok := names[uint32(id64)]
		if !ok {
			name = fallback + parts[1]
		}
		return prefix + name + suffix
	})
}

// codeArtifact turns a body read from an object record into an artifact.
//
// A stored body ends with a line break after the closing brace. It is dropped so
// the reported body ends at the brace.
// The body's own header names the collection and local id it belongs to, so a body
// read from the wrong record is rejected rather than reported.
func codeArtifact(kind string, localID uint32, body string, offset int) (CodeArtifact, bool) {
	if body == "" {
		return CodeArtifact{}, false
	}
	symbol := fmt.Sprintf("%s%d", kind, localID)
	if !strings.HasPrefix(body, "_"+kind+"s['"+symbol+"']") && !strings.HasPrefix(body, "_"+kind+"['"+symbol+"']") {
		return CodeArtifact{}, false
	}
	text := strings.TrimRight(body, "\r\n")
	return CodeArtifact{
		Kind: kind, Symbol: symbol, Offset: offset, Text: text, ResolvedText: text,
	}, true
}

func attachCodeArtifacts(objects []PackageObject, records codeRecords) {
	variableNames, functionNames, ruleNames := map[uint32]string{}, map[uint32]string{}, map[uint32]string{}
	for _, object := range objects {
		if object.LocalID == nil {
			continue
		}
		switch object.ObjectType {
		case "Variable":
			variableNames[*object.LocalID] = object.Name
		case "Function":
			functionNames[*object.LocalID] = object.Name
		case "Rule":
			ruleNames[*object.LocalID] = object.Name
		}
	}
	for i := range objects {
		object := &objects[i]
		if object.LocalID == nil {
			continue
		}
		localID := *object.LocalID
		var artifact CodeArtifact
		var ok bool
		switch object.ObjectType {
		case "Variable":
			record := records.variables[localID]
			artifact, ok = codeArtifact(formulaKind, localID, record.formula, record.formulaOffset)
		case "Function":
			record := records.functions[localID]
			object.Arguments = record.arguments
			object.ArgumentDetails = record.argumentDetails
			artifact, ok = codeArtifact(functionKind, localID, record.body, record.bodyOffset)
		case "Rule":
			record := records.rules[localID]
			artifact, ok = codeArtifact(ruleKind, localID, record.body, record.bodyOffset)
		}
		if !ok {
			continue
		}
		artifact.ResolvedText = resolveCodeText(artifact.Text, variableNames, functionNames, ruleNames)
		object.Code = &artifact
	}
}
