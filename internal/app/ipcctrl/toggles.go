package ipcctrl

import (
	"fmt"
	"strings"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
)

// toggleStateFlag sets a toggle to a given state, so scripts don't have to
// guess the current one. Values match "neru status --json".
const toggleStateFlag = "--state"

// The values toggleStateFlag accepts.
const (
	toggleStateOn     = "on"
	toggleStateOff    = "off"
	toggleStateToggle = "toggle"
)

// parseToggleState reads the optional --state flag (--state=on or --state on).
// Nil means flip, with no flag or with --state toggle. The explicit form lets a
// macro pass "toggle-scroll-invert --state $1" through.
func parseToggleState(command string, args []string) (*bool, *ipc.Response) {
	var desired *bool

	for idx := 0; idx < len(args); idx++ {
		arg := strings.TrimSpace(args[idx])
		if arg == "" {
			continue
		}

		name, value, hasInlineValue := strings.Cut(arg, "=")
		if name != toggleStateFlag {
			return nil, unknownToggleArgResponse(command, arg)
		}

		if !hasInlineValue {
			// The next argument is the value only if it isn't a flag.
			if idx+1 >= len(args) || strings.HasPrefix(args[idx+1], "--") {
				return nil, toggleStateValueResponse(command)
			}

			idx++
			value = strings.TrimSpace(args[idx])
		}

		parsed, ok := parseToggleStateValue(value)
		if !ok {
			return nil, toggleStateValueResponse(command)
		}

		desired = parsed
	}

	return desired, nil
}

// parseToggleStateValue resolves one --state value. Nil with ok true means
// "toggle".
func parseToggleStateValue(value string) (*bool, bool) {
	switch value {
	case toggleStateOn:
		on := true

		return &on, true
	case toggleStateOff:
		off := false

		return &off, true
	case toggleStateToggle:
		return nil, true
	default:
		return nil, false
	}
}

// applyToggleState sets the requested state, or flips when none was given.
// toggle is its own callback since the state types flip atomically.
func applyToggleState(desired *bool, toggle func() bool, set func(bool)) bool {
	if desired == nil {
		return toggle()
	}

	set(*desired)

	return *desired
}

// applyToggleStateWithResult is applyToggleState for state that may not
// exist. The callbacks' found flag passes through.
func applyToggleStateWithResult(
	desired *bool,
	toggle func() (bool, bool),
	set func(bool) (bool, bool),
) (bool, bool) {
	if desired == nil {
		return toggle()
	}

	return set(*desired)
}

// toggleStateValueResponse reports a --state that named no valid state.
func toggleStateValueResponse(command string) *ipc.Response {
	return &ipc.Response{
		Success: false,
		Message: fmt.Sprintf(
			"%s --state requires %s, %s, or %s",
			command,
			toggleStateOn,
			toggleStateOff,
			toggleStateToggle,
		),
		Code: ipc.CodeInvalidInput,
	}
}

// unknownToggleArgResponse reports an argument a toggle command does not take.
func unknownToggleArgResponse(command, arg string) *ipc.Response {
	return &ipc.Response{
		Success: false,
		Message: fmt.Sprintf(
			"%s does not accept %q (only %s %s|%s|%s)",
			command,
			arg,
			toggleStateFlag,
			toggleStateOn,
			toggleStateOff,
			toggleStateToggle,
		),
		Code: ipc.CodeInvalidInput,
	}
}
