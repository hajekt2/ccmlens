package pub

import (
	"strconv"
	"strings"
	"unicode"
)

// This file rebuilds Exstream Design source from a compiled block. It is the
// fallback for artifacts the package stores no typed source for, which is the
// normal case for rules built with the condition editor.

// sourceBlock is a compiled control structure that is still open, so the right
// Design terminator can be written when it closes.
type sourceBlock string

const (
	sourceIf     sourceBlock = "if"
	sourceFor    sourceBlock = "for"
	sourceSelect sourceBlock = "select"
)

// reconstructDesignSource removes the compiled form's JavaScript scaffolding and
// renders the supported statements using Exstream Design-like syntax. It does
// not attempt to recreate comments, function signatures, or lost type metadata.
func reconstructDesignSource(artifact CodeArtifact) string {
	body := unwrapCodeBody(artifact.ResolvedText)
	body = rewriteReturnWrappers(body)
	body = rewriteByRefParameters(body)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	var out []string
	var blocks []sourceBlock
	indent := 0
	inCaseBody := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || line == "{" {
			continue
		}
		next := nextSourceLine(lines, i+1)

		if line == "}" {
			if inCaseBody {
				indent--
				inCaseBody = false
				if next == "break;" || next == "}" {
					continue
				}
			}
			if next == "break;" {
				continue
			}
			if next == "else" {
				continue
			}
			if len(blocks) == 0 {
				continue
			}
			indent--
			block := blocks[len(blocks)-1]
			blocks = blocks[:len(blocks)-1]
			switch block {
			case sourceIf:
				// A rule's else clause calls setInclude with a count of zero,
				// which is the default and writes nothing, so the ELSE it opened
				// has no body. Design source omits it rather than writing an
				// empty branch.
				if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "ELSE" {
					out = out[:len(out)-1]
				}
				out = appendSourceLine(out, indent, "ENDIF")
			case sourceFor:
				out = appendSourceLine(out, indent, "NEXT")
			case sourceSelect:
				out = appendSourceLine(out, indent, "END SELECT")
			}
			continue
		}
		if line == "else" {
			indent--
			out = appendSourceLine(out, indent, "ELSE")
			indent++
			continue
		}
		if line == "break;" || line == "return VALUE;" {
			continue
		}
		if strings.HasPrefix(line, "var VALUE = ") {
			continue
		}
		if artifact.Kind == "rule" && strings.HasPrefix(line, "var numIncludes = ") {
			continue
		}
		// A rule includes its component by calling setInclude with a count. A
		// positive literal is the statement Design source writes as INCLUDE; a
		// zero is the default and writes nothing. A count held in a variable was
		// assigned above, where the INCLUDE has already been written, so the call
		// itself adds nothing.
		if artifact.Kind == "rule" && strings.HasPrefix(line, "UserLogic.setInclude(") {
			if count, err := strconv.Atoi(includeCount(line)); err == nil && count > 0 {
				out = appendSourceLine(out, indent, "INCLUDE")
			}
			continue
		}
		if artifact.Kind == "rule" && (line == "numIncludes = 1;" || line == "numIncludes += 1;") {
			out = appendSourceLine(out, indent, "INCLUDE")
			continue
		}

		if condition, ok := wrappedStatement(line, "if"); ok {
			out = appendSourceLine(out, indent, "IF "+rewriteSourceExpression(condition)+" THEN")
			blocks = append(blocks, sourceIf)
			indent++
			continue
		}
		if expression, ok := wrappedStatement(line, "switch"); ok {
			out = appendSourceLine(out, indent, "SELECT CASE "+rewriteSourceExpression(expression))
			blocks = append(blocks, sourceSelect)
			indent++
			continue
		}
		if strings.HasPrefix(line, "case ") {
			if inCaseBody {
				indent--
				inCaseBody = false
			}
			values := []string{strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "case ")), ":")}
			for j := i + 1; j < len(lines); j++ {
				candidate := strings.TrimSpace(lines[j])
				if candidate == "" {
					continue
				}
				if !strings.HasPrefix(candidate, "case ") {
					break
				}
				values = append(values, strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(candidate, "case ")), ":"))
				i = j
			}
			out = appendSourceLine(out, indent, "CASE "+strings.Join(values, ", "))
			indent++
			inCaseBody = true
			continue
		}
		if line == "default:" {
			if inCaseBody {
				indent--
			}
			out = appendSourceLine(out, indent, "CASE ELSE")
			indent++
			inCaseBody = true
			continue
		}
		if loop, ok := sourceForLoop(line); ok {
			out = appendSourceLine(out, indent, loop)
			blocks = append(blocks, sourceFor)
			indent++
			continue
		}
		if declaration, ok := sourceDeclaration(line); ok {
			out = appendSourceLine(out, indent, declaration)
			continue
		}

		statement := strings.TrimSuffix(line, ";")
		if strings.HasPrefix(statement, "return ") {
			statement = "RETURN " + strings.TrimSpace(strings.TrimPrefix(statement, "return "))
		}
		out = appendSourceLine(out, indent, rewriteSourceExpression(statement))
	}
	return strings.TrimSpace(strings.Join(combineSourceDeclarations(out), "\n"))
}

func rewriteByRefParameters(body string) string {
	lines := strings.Split(body, "\n")
	aliases := map[string]string{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "var ") || !strings.HasSuffix(trimmed, ".value;") {
			continue
		}
		parts := strings.SplitN(strings.TrimSuffix(strings.TrimPrefix(trimmed, "var "), ";"), " = ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[1], "__argByRef_") {
			continue
		}
		aliases[strings.TrimSuffix(parts[1], ".value")] = parts[0]
	}
	if len(aliases) == 0 {
		return body
	}
	var rewritten []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		skip := false
		for alias, local := range aliases {
			if trimmed == "var "+local+" = "+alias+".value;" || trimmed == alias+".value = "+local+";" {
				skip = true
				break
			}
			line = strings.ReplaceAll(line, alias+".value", local)
		}
		if !skip {
			rewritten = append(rewritten, line)
		}
	}
	return strings.Join(rewritten, "\n")
}

func unwrapCodeBody(text string) string {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "};")
	if start < 0 || end <= start {
		return text
	}
	return text[start+1 : end]
}

func rewriteReturnWrappers(text string) string {
	const marker = "(function() {"
	for {
		rewritten := false
		searchEnd := len(text)
		for searchEnd > 0 {
			start := strings.LastIndex(text[:searchEnd], marker)
			if start < 0 {
				break
			}
			brace := start + len(marker) - 1
			end := matchingDelimiter(text, brace, '{', '}')
			if end >= 0 && strings.HasPrefix(text[end+1:], ")()") {
				if expression, ok := sourceReturnWrapper(text[brace+1 : end]); ok {
					text = text[:start] + expression + text[end+4:]
					rewritten = true
					break
				}
			}
			searchEnd = start
		}
		if !rewritten {
			return text
		}
	}
}

func sourceReturnWrapper(body string) (string, bool) {
	statements := splitDelimited(body, ';')
	byRef := map[string]string{}
	expression := ""
	for _, statement := range statements {
		statement = strings.TrimSpace(statement)
		if statement == "" || statement == "return _return" || strings.HasPrefix(statement, "UserLogic.setValue(") || strings.HasPrefix(statement, "UserLogic.setValueAt(") {
			continue
		}
		if strings.HasPrefix(statement, "var __argByRef_") {
			declaration := strings.TrimPrefix(statement, "var ")
			parts := strings.SplitN(declaration, " = { value: ", 2)
			if len(parts) != 2 || !strings.HasSuffix(parts[1], " }") {
				return "", false
			}
			byRef[parts[0]] = strings.TrimSuffix(parts[1], " }")
			continue
		}
		if strings.HasPrefix(statement, "var _return = ") {
			expression = strings.TrimPrefix(statement, "var _return = ")
			continue
		}
		return "", false
	}
	if expression == "" {
		return "", false
	}
	for alias, value := range byRef {
		expression = strings.ReplaceAll(expression, alias, value)
	}
	return expression, true
}

// wrappedStatement matches a compiled control statement and returns its
// condition. The stored keyword appears both with and without a space before
// the parenthesis - `if (x)` in a formula, `if(x)` in a generated rule - so both
// are accepted. Requiring the space would leave generated rules untranslated,
// which would print the raw JavaScript condition and drop the body with it.
func wrappedStatement(line, keyword string) (string, bool) {
	rest := strings.TrimPrefix(line, keyword)
	if rest == line {
		return "", false
	}
	rest = strings.TrimLeft(rest, " ")
	if !strings.HasPrefix(rest, "(") || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	return strings.TrimSpace(rest[1 : len(rest)-1]), true
}

// includeCount returns the last argument of a setInclude call, which is the
// number of times the component is included. A variable name rather than a
// literal means the count is computed above, and the INCLUDE has already been
// written where it was assigned.
func includeCount(line string) string {
	open := strings.Index(line, "(")
	close := strings.LastIndex(line, ")")
	if open < 0 || close < open {
		return ""
	}
	parts := splitCallArguments(line[open+1 : close])
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

func sourceForLoop(line string) (string, bool) {
	inside, ok := wrappedStatement(line, "for")
	if !ok {
		return "", false
	}
	parts := splitTopLevel(inside)
	if len(parts) != 3 {
		return "", false
	}
	start := strings.SplitN(parts[0], "=", 2)
	if len(start) != 2 {
		return "", false
	}
	variable := strings.TrimSpace(start[0])
	condition := strings.TrimSpace(parts[1])
	operator := " <= "
	conditionParts := strings.SplitN(condition, operator, 2)
	if len(conditionParts) != 2 || strings.TrimSpace(conditionParts[0]) != variable || strings.TrimSpace(parts[2]) != variable+" += 1" {
		return "", false
	}
	return "FOR " + rewriteSourceExpression(variable) + " = " + rewriteSourceExpression(start[1]) + " TO " + rewriteSourceExpression(conditionParts[1]), true
}

func sourceDeclaration(line string) (string, bool) {
	if !strings.HasPrefix(line, "var ") || !strings.HasSuffix(line, ";") {
		return "", false
	}
	parts := strings.SplitN(strings.TrimSuffix(strings.TrimPrefix(line, "var "), ";"), " = ", 2)
	if len(parts) != 2 {
		return "", false
	}
	name := sourceIdentifier(parts[0])
	switch parts[1] {
	case "0":
		return "Integer " + name, true
	case "[]":
		return "String " + name, true
	default:
		return name + " = " + rewriteSourceExpression(parts[1]), true
	}
}

func rewriteSourceExpression(text string) string {
	text = rewriteUserLogicCalls(text)
	text = rewriteIdentifiers(text)
	text = rewriteOperators(text)
	text = rewriteStringLiterals(text)
	return strings.TrimSpace(text)
}

func rewriteUserLogicCalls(text string) string {
	const prefix = "UserLogic."
	for start := 0; start < len(text); {
		rel := strings.Index(text[start:], prefix)
		if rel < 0 {
			break
		}
		callStart := start + rel
		nameStart := callStart + len(prefix)
		nameEnd := nameStart
		for nameEnd < len(text) && (unicode.IsLetter(rune(text[nameEnd])) || unicode.IsDigit(rune(text[nameEnd]))) {
			nameEnd++
		}
		if nameEnd >= len(text) || text[nameEnd] != '(' {
			start = nameEnd
			continue
		}
		end := matchingDelimiter(text, nameEnd, '(', ')')
		if end < 0 {
			break
		}
		args := splitCallArguments(text[nameEnd+1 : end])
		for i := range args {
			args[i] = rewriteUserLogicCalls(strings.TrimSpace(args[i]))
		}
		replacement := sourceCall(text[nameStart:nameEnd], args)
		text = text[:callStart] + replacement + text[end+1:]
		start = callStart + len(replacement)
	}
	return text
}

func sourceCall(name string, args []string) string {
	switch name {
	case "getValue", "getValueWithType", "getVarByRef":
		if len(args) == 1 {
			// The argument names a variable, so it reads as a bare identifier.
			// Generated rules store it quoted and typed logic stores it bare;
			// both mean the same thing.
			return quotedName(args[0])
		}
	case "getValueAt":
		if len(args) == 2 {
			return args[0] + "(" + args[1] + ")"
		}
	case "setValue":
		if len(args) == 2 {
			return args[0] + " = " + args[1]
		}
	case "setValueAt":
		if len(args) == 3 {
			return args[0] + "(" + args[1] + ") = " + args[2]
		}
	case "callBuiltin":
		if len(args) >= 1 {
			builtin := quotedName(args[0])
			return builtinName(builtin) + "(" + strings.Join(args[1:], ", ") + ")"
		}
	case "callSubfunction":
		if len(args) >= 1 {
			function := quotedName(args[0])
			callArgs := args[1:]
			if len(callArgs) == 1 && callArgs[0] == "null" {
				callArgs = nil
			}
			return function + "(" + strings.Join(callArgs, ", ") + ")"
		}
	case "not":
		if len(args) == 1 {
			return "NOT " + args[0]
		}
	case "makeLiteralWithType":
		if len(args) == 2 {
			return args[0]
		}
	}
	return "UserLogic." + name + "(" + strings.Join(args, ", ") + ")"
}

func quotedName(value string) string {
	value = strings.TrimSpace(value)
	if decoded, err := strconv.Unquote(value); err == nil {
		return decoded
	}
	return strings.Trim(value, "'")
}

func builtinName(name string) string {
	special := map[string]string{
		"UCASE": "Ucase", "LCASE": "Lcase", "ISNULL": "IsNull",
		"ISEMPTY": "IsEmpty", "DATEADD": "DateAdd", "LABELCHAR": "LabelChar",
		"STRCONV": "StrConv",
	}
	if display, ok := special[name]; ok {
		return display
	}
	lower := strings.ToLower(name)
	if lower == "" {
		return name
	}
	return strings.ToUpper(lower[:1]) + lower[1:]
}

func rewriteIdentifiers(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] == '\'' || text[i] == '"' {
			end := quotedEnd(text, i)
			out.WriteString(text[i:end])
			i = end
			continue
		}
		if text[i] == '_' || unicode.IsLetter(rune(text[i])) {
			end := i + 1
			for end < len(text) && (text[end] == '_' || unicode.IsLetter(rune(text[end])) || unicode.IsDigit(rune(text[end]))) {
				end++
			}
			out.WriteString(sourceIdentifier(text[i:end]))
			i = end
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

func sourceIdentifier(name string) string {
	if strings.HasPrefix(name, "_") {
		return name[1:]
	}
	return name
}

func rewriteOperators(text string) string {
	text = strings.ReplaceAll(text, " != ", " <> ")
	text = strings.ReplaceAll(text, " == ", " = ")
	text = strings.ReplaceAll(text, " && ", " AND ")
	text = strings.ReplaceAll(text, " || ", " OR ")
	return rewriteConcatenationOperators(text)
}

func rewriteStringLiterals(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '"' {
			out.WriteByte(text[i])
			i++
			continue
		}
		end := quotedEnd(text, i)
		literal := text[i:end]
		decoded, err := strconv.Unquote(literal)
		if err != nil {
			out.WriteString(literal)
			i = end
			continue
		}
		if strings.Contains(decoded, "\"") && !strings.Contains(decoded, "'") {
			out.WriteByte('\'')
			out.WriteString(decoded)
			out.WriteByte('\'')
		} else if !strings.Contains(decoded, "\"") && !strings.ContainsAny(decoded, "\r\n\t") {
			out.WriteByte('"')
			out.WriteString(decoded)
			out.WriteByte('"')
		} else {
			out.WriteString(strconv.Quote(decoded))
		}
		i = end
	}
	return out.String()
}

func rewriteConcatenationOperators(text string) string {
	for {
		rewritten, changed := rewriteConcatenationPass(text)
		text = rewritten
		if !changed {
			return text
		}
	}
}

func rewriteConcatenationPass(text string) (string, bool) {
	var out strings.Builder
	changed := false
	for i := 0; i < len(text); {
		if text[i] == '\'' || text[i] == '"' {
			end := quotedEnd(text, i)
			out.WriteString(text[i:end])
			i = end
			continue
		}
		if strings.HasPrefix(text[i:], " + ") {
			left := i - 1
			for left >= 0 && text[left] == ' ' {
				left--
			}
			right := i + 3
			for right < len(text) && text[right] == ' ' {
				right++
			}
			if left >= 0 && (text[left] == '\'' || text[left] == '"') || right < len(text) && (text[right] == '\'' || text[right] == '"') || nearbyConcatenation(text, i) {
				out.WriteString(" & ")
				changed = true
			} else {
				out.WriteString(" + ")
			}
			i += 3
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String(), changed
}

func nearbyConcatenation(text string, plus int) bool {
	left := plus
	for left > 0 && !strings.ContainsRune(",;=<>()[]{}", rune(text[left-1])) {
		left--
	}
	right := plus + 3
	for right < len(text) && !strings.ContainsRune(",;=<>()[]{}", rune(text[right])) {
		right++
	}
	return strings.Contains(text[left:right], " & ")
}

func splitCallArguments(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return splitDelimited(text, ',')
}

func splitTopLevel(text string) []string {
	return splitDelimited(text, ';')
}

func splitDelimited(text string, delimiter byte) []string {
	var parts []string
	start, depth := 0, 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\'', '"':
			i = quotedEnd(text, i) - 1
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		default:
			if text[i] == delimiter && depth == 0 {
				parts = append(parts, strings.TrimSpace(text[start:i]))
				start = i + 1
			}
		}
	}
	return append(parts, strings.TrimSpace(text[start:]))
}

func matchingDelimiter(text string, start int, open, close byte) int {
	depth := 0
	for i := start; i < len(text); i++ {
		if text[i] == '\'' || text[i] == '"' {
			i = quotedEnd(text, i) - 1
			continue
		}
		if text[i] == open {
			depth++
		} else if text[i] == close {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func quotedEnd(text string, start int) int {
	quote := text[start]
	for i := start + 1; i < len(text); i++ {
		if text[i] == '\\' {
			i++
			continue
		}
		if text[i] == quote {
			return i + 1
		}
	}
	return len(text)
}

func nextSourceLine(lines []string, start int) string {
	for _, line := range lines[start:] {
		if trimmed := strings.TrimSpace(line); trimmed != "" && trimmed != "{" {
			return trimmed
		}
	}
	return ""
}

func appendSourceLine(lines []string, indent int, line string) []string {
	return append(lines, strings.Repeat("  ", max(indent, 0))+line)
}

func combineSourceDeclarations(lines []string) []string {
	combined := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		prefix := ""
		for _, candidate := range []string{"Integer ", "String "} {
			if strings.HasPrefix(trimmed, candidate) {
				prefix = candidate
				break
			}
		}
		if prefix != "" && len(combined) > 0 {
			previous := combined[len(combined)-1]
			previousTrimmed := strings.TrimSpace(previous)
			if strings.HasPrefix(previousTrimmed, prefix) && len(previous)-len(previousTrimmed) == len(line)-len(trimmed) {
				combined[len(combined)-1] = previous + ", " + strings.TrimPrefix(trimmed, prefix)
				continue
			}
		}
		combined = append(combined, line)
	}
	return combined
}
