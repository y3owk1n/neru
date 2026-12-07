package ipcctrl

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/domain/action"
)

// Flag sets shared by several actions. Each action declares the flags it
// accepts and rejectUnsupportedFlags refuses the rest before dispatch.
var (
	// clickFlags are for the three click actions, which split into press and
	// release.
	clickFlags = []string{flagModifier, flagSelection, flagBare, flagState, flagToggle}
	// heldButtonFlags are for press, release and toggle actions, which already
	// name a phase.
	heldButtonFlags = []string{flagModifier, flagSelection, flagBare}
	// pagedScrollFlags are for scroll actions whose amount comes from config.
	pagedScrollFlags = []string{flagModifier, flagSelection, flagBare}
	// steppedScrollFlags add --steps for the directional scrolls.
	steppedScrollFlags = []string{flagModifier, flagSteps, flagSelection, flagBare}
)

// actionFlagSupport maps an action name to the flags it accepts.
//
// feed and sleep are absent since they take raw arguments before flag parsing.
var actionFlagSupport = map[string][]string{
	string(action.NameLeftClick):   clickFlags,
	string(action.NameRightClick):  clickFlags,
	string(action.NameMiddleClick): clickFlags,

	string(action.NameLeftMouseDown):     heldButtonFlags,
	string(action.NameLeftMouseUp):       heldButtonFlags,
	string(action.NameRightMouseDown):    heldButtonFlags,
	string(action.NameRightMouseUp):      heldButtonFlags,
	string(action.NameMiddleMouseDown):   heldButtonFlags,
	string(action.NameMiddleMouseUp):     heldButtonFlags,
	string(action.NameLeftMouseToggle):   heldButtonFlags,
	string(action.NameRightMouseToggle):  heldButtonFlags,
	string(action.NameMiddleMouseToggle): heldButtonFlags,
	// Deprecated left button names are still accepted.
	string(action.NameMouseDown): heldButtonFlags, //nolint:staticcheck // still accepted
	string(action.NameMouseUp):   heldButtonFlags, //nolint:staticcheck // still accepted

	string(action.NameMoveMouse): {
		flagX, flagY, flagCenter, flagWindow, flagSelection, flagBare,
	},
	string(action.NameMoveMouseRelative): {flagDX, flagDY},
	string(action.NameMoveMonitor):       {flagPrevious, flagName},
	string(action.NameMoveCell):          {flagDirection, flagCount},
	string(action.NameBisect):            {flagDirection, flagCount},

	// Bare scroll is only reachable from a hotkey string or raw IPC.
	string(action.NameScroll):      {},
	string(action.NameScrollUp):    steppedScrollFlags,
	string(action.NameScrollDown):  steppedScrollFlags,
	string(action.NameScrollLeft):  steppedScrollFlags,
	string(action.NameScrollRight): steppedScrollFlags,
	string(action.NameGoTop):       pagedScrollFlags,
	string(action.NameGoBottom):    pagedScrollFlags,
	string(action.NamePageUp):      pagedScrollFlags,
	string(action.NamePageDown):    pagedScrollFlags,

	string(action.NameCycleHint):       {flagBackward},
	string(action.NameWaitForModeExit): {flagBail},

	string(action.NameReset):         {},
	string(action.NameBackspace):     {},
	string(action.NameSearchHints):   {flagConfirmOnLabel},
	string(action.NameRefreshHints):  {},
	string(action.NameSessionAction): {},
	string(action.NameCopyText):      {},
	string(action.NameSnap): {
		flagStrategy, flagRole, flagText, flagDirection, flagBare,
	},
	string(action.NameSaveCursorPos):    {flagSlot},
	string(action.NameRestoreCursorPos): {flagSlot},
	string(action.NameHideCursor):       {},
	string(action.NameShowCursor):       {},
}

// flagRejectionMessage overrides the generated message where prose reads
// better than a list of action names.
var flagRejectionMessage = map[string]string{
	flagState:  msgStateOnlyOnClicks,
	flagToggle: msgStateOnlyOnClicks,
	flagModifier: "--modifier is only supported with click, mouse button, " +
		"and scroll actions",
	flagSelection: "--selection is only supported with move_mouse, scroll, and mouse button actions",
	flagBare: "--bare is only supported with move_mouse, scroll, mouse button, " +
		"and snap actions",
}

// rejectUnsupportedFlags refuses any flag the action doesn't accept. Unknown
// names pass so the dispatcher can report the name.
func rejectUnsupportedFlags(actionName string, parsed parsedActionArgs) *ipc.Response {
	allowed, known := allowedFlagsFor(actionName)
	if !known {
		return nil
	}

	for _, flag := range parsed.presentFlags() {
		if slices.Contains(allowed, flag) {
			continue
		}

		return &ipc.Response{
			Success: false,
			Message: unsupportedFlagMessage(actionName, flag),
			Code:    ipc.CodeInvalidInput,
		}
	}

	return nil
}

// allowedFlagsFor returns the flags an action accepts. For a chain it's the
// intersection over its actions. The bool is false if any name is unknown.
func allowedFlagsFor(actionName string) ([]string, bool) {
	if !strings.Contains(actionName, ",") {
		allowed, known := actionFlagSupport[actionName]

		return allowed, known
	}

	var allowed []string

	for index, name := range strings.Split(actionName, ",") {
		flags, known := actionFlagSupport[strings.TrimSpace(name)]
		if !known {
			return nil, false
		}

		// Clone first. Table slices are shared between actions.
		if index == 0 {
			allowed = slices.Clone(flags)

			continue
		}

		allowed = slices.DeleteFunc(allowed, func(flag string) bool {
			return !slices.Contains(flags, flag)
		})
	}

	return allowed, true
}

// unsupportedFlagMessage explains a refused flag and lists the actions that
// accept it.
func unsupportedFlagMessage(actionName, flag string) string {
	if message, ok := flagRejectionMessage[flag]; ok {
		return message
	}

	audience := actionsAcceptingFlag(flag)
	if len(audience) == 0 {
		return fmt.Sprintf("%s is not supported by %s", flag, actionName)
	}

	return fmt.Sprintf(
		"%s is only supported with %s",
		flag,
		strings.Join(audience, ", "),
	)
}

// actionsAcceptingFlag lists, in stable order, the actions that accept flag.
func actionsAcceptingFlag(flag string) []string {
	var names []string

	for name, flags := range actionFlagSupport {
		if slices.Contains(flags, flag) {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// presentFlags returns the flags the caller supplied, in stable order.
func (p *parsedActionArgs) presentFlags() []string {
	return slices.Sorted(maps.Keys(p.present))
}

// markPresent records that flag appeared in the argument list.
func (p *parsedActionArgs) markPresent(flag string) {
	if p.present == nil {
		p.present = make(map[string]bool, 1)
	}

	p.present[flag] = true
}
