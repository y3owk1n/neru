package domain

import "github.com/y3owk1n/neru/v2/internal/domain/action"

// Mode names as strings.
const (
	ModeNameIdle          = "idle"
	ModeNameHints         = "hints"
	ModeNameGrid          = "grid"
	ModeNameScroll        = "scroll"
	ModeNameRecursiveGrid = "recursive_grid"
	ModeNameBisect        = "bisect"
	ModeNameMonitorSelect = "monitor_select"
	ModeNameVim           = "vim"
	// ModeNameCustom is the command word that enters a user-declared mode, as
	// in "mode <name>". The CLI, IPC and binding steps all use it, with the
	// declared name as the first argument.
	ModeNameCustom = "mode"
)

// ModeString converts a Mode to its string representation.
func ModeString(mode Mode) string {
	switch mode {
	case ModeIdle:
		return ModeNameIdle
	case ModeHints:
		return ModeNameHints
	case ModeGrid:
		return ModeNameGrid
	case ModeScroll:
		return ModeNameScroll
	case ModeRecursiveGrid:
		return ModeNameRecursiveGrid
	case ModeBisect:
		return ModeNameBisect
	case ModeMonitorSelect:
		return ModeNameMonitorSelect
	case ModeCustom:
		return ModeNameCustom
	case ModeVim:
		return ModeNameVim
	default:
		return UnknownMode
	}
}

// ActionString converts an action.Type to its string representation.
func ActionString(actionType action.Type) string {
	return actionType.String()
}
