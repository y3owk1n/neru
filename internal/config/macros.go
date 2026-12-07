package config

import (
	"regexp"
	"strconv"
	"strings"
)

// MacroCommand is the step keyword that invokes a named macro:
// "macro <name> [args...]".
const MacroCommand = "macro"

// macroNamePattern limits [macros] keys to identifier characters, so a call
// splits on spaces into name and arguments.
var macroNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)

// IsValidMacroName reports whether name may be used as a macro name.
func IsValidMacroName(name string) bool {
	return macroNamePattern.MatchString(name)
}

// MacroArity returns the highest positional placeholder in a macro body, or
// 0 when it has none.
func MacroArity(steps []string) int {
	arity := 0

	for _, step := range steps {
		eachPlaceholder(step, func(index int, _, _ int) {
			if index > arity {
				arity = index
			}
		})
	}

	return arity
}

// ExpandMacroSteps substitutes positional arguments into a macro body. `$1` is
// the first argument and `$$` a literal dollar. A missing argument expands to
// nothing (validation refuses it first).
//
// Substitution is textual and runs before splitting, so quote placeholders
// that may hold spaces (`exec say "$1"`), like in a shell.
func ExpandMacroSteps(steps, args []string) []string {
	expanded := make([]string, 0, len(steps))

	for _, step := range steps {
		expanded = append(expanded, expandMacroStep(step, args))
	}

	return expanded
}

// expandMacroStep substitutes the placeholders in one step.
func expandMacroStep(step string, args []string) string {
	var expanded strings.Builder

	last := 0

	eachPlaceholder(step, func(index, start, end int) {
		expanded.WriteString(step[last:start])

		if index == 0 {
			// The escape for a literal dollar sign.
			expanded.WriteString("$")
		} else if index <= len(args) {
			expanded.WriteString(args[index-1])
		}

		last = end
	})

	expanded.WriteString(step[last:])

	return expanded.String()
}

// eachPlaceholder calls visit for every `$N` and `$$` in step, with the
// 1-based index (0 for `$$`) and byte range. Arity and expansion share it.
func eachPlaceholder(step string, visit func(index, start, end int)) {
	for pos := 0; pos < len(step); pos++ {
		if step[pos] != '$' {
			continue
		}

		if pos+1 < len(step) && step[pos+1] == '$' {
			visit(0, pos, pos+2) //nolint:mnd // the escape is two bytes.

			pos++

			continue
		}

		digits := pos + 1
		for digits < len(step) && step[digits] >= '0' && step[digits] <= '9' {
			digits++
		}

		if digits == pos+1 {
			// A lone dollar sign is ordinary text.
			continue
		}

		index, convErr := strconv.Atoi(step[pos+1 : digits])
		if convErr != nil || index == 0 {
			// Out of int range, or "$0", which names no argument.
			continue
		}

		visit(index, pos, digits)

		pos = digits - 1
	}
}

// ParseMacroCall splits a step into macro name and arguments. The bool is
// false when the step isn't a macro call.
func ParseMacroCall(step string) (string, []string, bool) {
	trimmed := strings.TrimSpace(step)

	// Hot path on every key press. A prefix check skips tokenizing non-macros.
	if !strings.HasPrefix(trimmed, MacroCommand) {
		return "", nil, false
	}

	fields := SplitStepArgs(trimmed)
	if len(fields) == 0 || fields[0] != MacroCommand {
		return "", nil, false
	}

	if len(fields) == 1 {
		return "", nil, true
	}

	return fields[1], fields[2:], true
}

// SplitStepArgs splits one action step into arguments, honoring single and
// double quotes. An unclosed quote runs to the end of the step.
//
// The daemon and config validation both tokenize with it.
func SplitStepArgs(input string) []string {
	var args []string

	var current strings.Builder

	inSingleQuote := false
	inDoubleQuote := false

	for _, char := range input {
		switch char {
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			} else {
				current.WriteRune(char)
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			} else {
				current.WriteRune(char)
			}
		case ' ':
			if inSingleQuote || inDoubleQuote {
				current.WriteRune(char)
			} else if current.Len() > 0 {
				args = append(args, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(char)
		}
	}

	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}
