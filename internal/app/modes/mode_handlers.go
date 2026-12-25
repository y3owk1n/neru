package modes

import (
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/domain/geometry"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/screentext"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// executeActionAtPoint runs the pending action at point and exits the mode, or
// re-activates it through reActivateFunc when repeat is set.
func (h *handlerState) executeActionAtPoint(
	actionStr *string,
	modifierStr *string,
	point image.Point,
	repeat bool,
	reActivateFunc func(),
) {
	if actionStr == nil {
		h.logger.Warn("Pending action is nil, ignoring")

		return
	}

	h.logger.Debug("Executing pending action",
		zap.String("action", *actionStr),
		zap.Bool("repeat", repeat))

	performed, chainFailed, ok := h.performActionChain(*actionStr, modifierStr, point)
	if !ok {
		return
	}

	// Publish before the mode re-arms or exits, so select precedes mode_exit.
	var selection event.Event
	if !chainFailed {
		selection = h.publishSelect(point, strings.Join(performed, ","))
	}

	if repeat && reActivateFunc != nil && !chainFailed {
		// Let the app handle the click before re-activation moves the cursor.
		if h.cursorState.WasActionPerformed() {
			time.Sleep(postActionSettleDelay)
		}

		h.logger.Debug("Re-activating mode after action (--repeat)")
		reActivateFunc()

		return
	}

	if chainFailed {
		h.appState.SetModeExitReason(state.ModeExitReasonCancelled)
	} else {
		h.appState.SetModeExitReason(state.ModeExitReasonCompleted)
		h.exitAction = strings.Join(performed, ",")
	}

	// Read --on-exit before exitMode clears the context. It runs only after a
	// successful chain, never on escape or a switch.
	onExit := h.currentModeOnExit()

	h.exitMode()

	if !chainFailed {
		h.runOnExit(onExit, selection.Env())
	}
}

// performActionChain runs each action of a comma separated chain at point with
// modifierStr's modifiers plus the sticky ones. It returns the actions
// performed and whether one failed. The last result is false when modifierStr
// doesn't parse. left_click,left_click makes a native double click.
func (h *handlerState) performActionChain(
	actionStr string,
	modifierStr *string,
	point image.Point,
) ([]string, bool, bool) {
	var modifiers action.Modifiers
	if modifierStr != nil {
		var err error

		modifiers, err = action.ParseModifiers(*modifierStr)
		if err != nil {
			h.logger.Error("Failed to parse pending modifier", zap.Error(err))

			return nil, false, false
		}

		if *modifierStr != "" && modifiers == 0 {
			h.logger.Error("Pending modifier was non-empty but parsed to no modifiers")

			return nil, false, false
		}
	}

	modifiers |= h.stickyModifiers()

	actions := strings.Split(actionStr, ",")
	performed := make([]string, 0, len(actions))
	actionPerformed := false
	chainFailed := false

	for actionIdx, a := range actions {
		trimmed := strings.TrimSpace(a)
		if trimmed == "" {
			continue
		}

		// The OS needs the gap to count multi clicks.
		if actionIdx > 0 {
			time.Sleep(postActionSettleDelay)
		}

		performErr := h.actionService.PerformActionAtPoint(h.ctx, trimmed, point, modifiers)
		if performErr != nil {
			h.logger.Error("Failed to perform pending action", zap.Error(performErr))

			chainFailed = true

			break
		}

		performed = append(performed, trimmed)

		// Any click (not a move) makes a --repeat wait before re-activating.
		if trimmed != "move_mouse" &&
			trimmed != "move_mouse_relative" {
			actionPerformed = true
		}
	}

	if actionPerformed {
		h.cursorState.MarkActionPerformed()
	}

	return performed, chainFailed, true
}

// currentModeOnExit returns the active mode's --on-exit steps, or nil. Modes
// without the extension (scroll, monitor picker, idle) take no --action.
func (h *handlerState) currentModeOnExit() []string {
	reporter, ok := activeModeExtension[exitStepReporter](h)
	if !ok {
		return nil
	}

	return reporter.ExitSteps()
}

// runOnExit runs the --on-exit steps (hotkey grammar) on a goroutine, since a
// step may call ActivateMode and the caller holds h.mu. exec steps get env,
// the selection's variables.
func (h *handlerState) runOnExit(onExit []string, env []string) {
	if len(onExit) == 0 || h.executeActionSequence == nil {
		return
	}

	steps := append([]string(nil), onExit...)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				h.logger.Error("Panic in on-exit handler",
					zap.Any("recover", r),
					zap.Int("steps", len(steps)))
			}
		}()

		h.executeActionSequence("on-exit", steps, env)
	}()
}

// moveCursorAndHandleAction moves the cursor to a point and executes any pending action.
func (h *handlerState) moveCursorAndHandleAction(
	point image.Point,
	pendingAction *string,
	pendingModifier *string,
	shouldReActivate bool,
	reActivateFunc func(),
) {
	ctx := h.ctx

	moveCursorErr := h.actionService.MoveCursorToPoint(ctx, point)
	if moveCursorErr != nil {
		h.logger.Error("Failed to move cursor", zap.Error(moveCursorErr))
	}

	if pendingAction != nil {
		h.executeActionAtPoint(
			pendingAction, pendingModifier, point, shouldReActivate, reActivateFunc,
		)

		return
	}

	h.publishSelect(point, "")

	// No action, so re-activate if asked.
	if shouldReActivate && reActivateFunc != nil {
		h.logger.Debug("Re-activating mode after cursor movement")
		reActivateFunc()
	}
}

// publishSelect publishes a select event for point and the action run there
// (empty for none) and returns it. Caller must hold h.mu.
func (h *handlerState) publishSelect(point image.Point, action string) event.Event {
	h.selectPublished = true

	selection := event.Event{
		Name:   event.Select,
		Mode:   h.CurrModeString(),
		Action: action,
		Point:  point,
	}
	h.events.Publish(selection)

	return selection
}

// trackSelection runs a user input step and publishes the mode's selection if
// the step set it (even to the same point) and nothing published already.
// Only user input entry points call it, so opening or refreshing a mode never
// publishes. Caller must hold h.mu.
func (h *handlerState) trackSelection(input func()) {
	tracker, tracks := activeModeExtension[selectionTracker](h)
	if !tracks {
		input()

		return
	}

	mode := h.CurrModeString()
	before := tracker.SelectionWrites()

	h.selectPublished = false

	input()

	if h.selectPublished || h.CurrModeString() != mode || tracker.SelectionWrites() == before {
		return
	}

	point, selected := tracker.SelectionPoint()
	if selected {
		h.publishSelect(point, "")
	}
}

// handleHintsModeKey handles key processing for hints mode.
func (h *handlerState) handleHintsModeKey(key string) {
	h.handleHintsLabelKey(key, "")
}

// handleHintsLabelKey types key into the label. modifiers is the held
// select_with set in comparison form, or empty. Only the key that completes
// the label uses it.
func (h *handlerState) handleHintsLabelKey(key, modifiers string) {
	if h.holdingLabelKeys() {
		h.heldLabelKeys = append(h.heldLabelKeys, labelKey{key, modifiers, h.typedText})

		return
	}

	if h.selectWithPending() {
		h.logger.Debug("Label key dropped while a select_with entry runs")

		return
	}

	if h.hints.Context.Router() == nil {
		h.logger.Debug("Hints router is nil, ignoring key press")

		return
	}

	hintKeyResult, routeErr := h.hints.Context.Router().RouteKey(key)
	if routeErr != nil {
		h.logger.Error("Hint key routing failed", zap.Error(routeErr))

		return
	}

	if hintKeyResult.Unmatched() {
		h.logger.Debug("Unmatched hint key, exiting hints mode")
		h.exitMode()

		return
	}

	// The label was cleared without leaving hints, so a held scan can run.
	if hintKeyResult.ExactHint() == nil {
		h.resumeAutoRefreshIfIdle()

		return
	}

	hint := hintKeyResult.ExactHint()
	center := hint.Element().Center()

	h.logger.Debug("Hint matched")

	h.rememberSelectedHint(hint.Element())

	if entry, ok := h.selectWith.Lookup(modifiers); modifiers != "" && ok {
		h.selectWithEntry(center, entry)

		return
	}

	if isCopyTextAction(h.hints.Context.PendingAction()) {
		h.copyTextSelection(center)

		return
	}

	pendingAction := h.hints.Context.PendingAction()
	pendingModifier := h.hints.Context.PendingModifier()
	repeat := h.hints.Context.Repeat()
	session := h.hintSessionActivation()

	h.moveCursorAndHandleAction(
		center,
		pendingAction,
		pendingModifier,
		repeat ||
			pendingAction == nil, // re-activate on repeat or with no action
		func() {
			// The re-activation scans now, so drop scheduled refreshes.
			h.autoRefresh.stopAll()
			h.reactivateHintSession(session, pendingAction, pendingModifier, repeat)
		},
	)
}

// reactivateHintSession reopens hints for the session that just selected.
// With repeat, and if hints reopened, it restores the session's action,
// modifier and flags.
func (h *handlerState) reactivateHintSession(
	session modecmd.Activation,
	pendingAction *string,
	pendingModifier *string,
	repeat bool,
) {
	h.activateHintModeInternal(session)

	if !repeat || h.appState.CurrentMode() != domain.ModeHints ||
		h.hints == nil || h.hints.Context == nil {
		return
	}

	h.hints.Context.SetPendingAction(pendingAction)
	h.hints.Context.SetPendingModifier(pendingModifier)
	h.hints.Context.SetRepeat(true)
	h.hints.Context.SetCursorFollowSelection(*session.CursorFollowSelection)
	h.hints.Context.SetFilterRoles(session.FilterRoles)
	h.hints.Context.SetFilterTextContains(session.FilterTextContains)
	h.hints.Context.SetStartWithSearch(*session.Search)
	h.hints.Context.SetConfirmOnLabel(*session.ConfirmOnLabel)
	h.hints.Context.SetExitOnUnmatched(*session.ExitOnUnmatched)
	h.hints.Context.SetStrategyOverride(*session.Strategy)
	h.hints.Context.SetCaptureScopeOverride(*session.CaptureScope)
	h.hints.Context.SetLabelDirectionOverride(*session.LabelDirection)
	h.hints.Context.SetSplitWord(*session.SplitWord)
}

// handleSearchInputKey routes all keys while hint text search is active.
func (h *handlerState) handleSearchInputKey(key string) {
	if h.hints == nil || h.hints.Context == nil {
		return
	}

	ctx := h.hints.Context

	// Shift held while typing capitals still edits, confirms and cancels.
	switch strings.TrimPrefix(keyvocab.NormalizeKeyForComparison(key), shiftPrefix) {
	case keyvocab.KeyNameEscape:
		h.cancelHintSearch()

		return
	case keyvocab.KeyNameReturn:
		h.confirmHintSearch()

		return
	case keyvocab.KeyNameDelete:
		query := ctx.SearchQuery()
		if query != "" {
			_, size := utf8.DecodeLastRuneInString(query)
			ctx.SetSearchQuery(query[:len(query)-size])
			h.applyHintSearchFilter()
		}

		return
	case keyvocab.KeyNameSpace:
		ctx.SetSearchQuery(ctx.SearchQuery() + " ")
		h.applyHintSearchFilter()

		return
	}

	// The typed character, else Shift+4 to $ on a US layout.
	char, ok := screentext.TypedKey(key, h.typedText)
	r, size := utf8.DecodeRuneInString(string(char))

	if !ok || size != len(char) || !unicode.IsPrint(r) {
		return
	}

	ctx.SetSearchQuery(ctx.SearchQuery() + string(char))
	h.applyHintSearchFilter()
}

func (h *handlerState) applyHintSearchFilter() {
	ctx := h.hints.Context

	sourceHints := ctx.SourceHints()
	if sourceHints == nil {
		return
	}

	// HideOnEmptySearch shows nothing until a query is typed.
	if ctx.HideOnEmptySearch() && ctx.SearchQuery() == "" {
		setHintsErr := ctx.ClearVisibleHints()
		if setHintsErr != nil {
			h.logger.Error("Failed to clear hints for empty search", zap.Error(setHintsErr))
		}

		h.drawHintSearchInput()
		h.cycleHintIndex = -1

		return
	}

	filteredHints := sourceHints.FilterBySearch(ctx.SearchQuery())

	setHintsErr := ctx.SetVisibleHints(filteredHints)
	if setHintsErr != nil {
		h.logger.Error("Failed to apply hint search filter", zap.Error(setHintsErr))
	}

	// Only a typed label sets a matched prefix, so a lone text match still
	// waits for Return.
	if ctx.SearchConfirmsOnLabel() && filteredHints.Count() == 1 &&
		filteredHints.All()[0].MatchedPrefix() != "" {
		h.confirmHintSearch()

		return
	}

	h.drawHintSearchInput()
	h.cycleHintIndex = -1
}

func (h *handlerState) confirmHintSearch() {
	if h.hints == nil || h.hints.Context == nil {
		return
	}

	ctx := h.hints.Context
	ctx.SetSearchActive(false)
	h.hideHintSearchInput()

	visibleHints := ctx.Hints()

	// Label input restarts empty, so drop the search's prefix highlights.
	if visibleHints != nil && visibleHints.Count() > 1 {
		if cleared := visibleHints.WithoutMatchedPrefixes(); cleared != visibleHints {
			setHintsErr := ctx.SetVisibleHints(cleared)
			if setHintsErr != nil {
				h.logger.Warn("Failed to clear search label highlights", zap.Error(setHintsErr))
			}

			visibleHints = ctx.Hints()
		}
	}

	if visibleHints != nil && visibleHints.Count() >= 1 {
		// With an action and several matches, close the search and let the
		// user type a label.
		if ctx.PendingAction() != nil && visibleHints.Count() > 1 {
			h.cycleHintIndex = -1
			// Hold auto refresh until the label is typed.
			h.hintLabelSelectionPending = true

			return
		}

		// Select within this keystroke, before the hint set can change.
		h.cycleHintIndex = -1

		err := h.cycleHint(h.ctx, false, true)
		if err != nil {
			h.logger.Warn("Failed to select the hint search match", zap.Error(err))
		}

		// Typing ended, so a refresh held during the query can run.
		h.autoRefresh.resumeHeld()

		return
	}

	h.cancelHintSearch()

	h.cycleHintIndex = -1
}

func (h *handlerState) cancelHintSearch() {
	if h.hints == nil || h.hints.Context == nil {
		return
	}

	ctx := h.hints.Context
	ctx.SetSearchQuery("")
	ctx.SetSearchActive(false)

	if sourceHints := ctx.SourceHints(); sourceHints != nil {
		setHintsErr := ctx.SetVisibleHints(sourceHints)
		if setHintsErr != nil {
			h.logger.Error("Failed to restore hints after search cancel", zap.Error(setHintsErr))
		}
	}

	h.hideHintSearchInput()
	h.cycleHintIndex = -1

	// All hints are back, so no label is owed.
	h.hintLabelSelectionPending = false

	// Typing ended, so a refresh held during the query can run.
	h.autoRefresh.resumeHeld()
}

func (h *handlerState) drawHintSearchInput() {
	if h.hints == nil || h.hints.Context == nil || h.overlayPort == nil {
		return
	}

	ctx := h.hints.Context

	resultCount := 0
	if ctx.Hints() != nil {
		resultCount = ctx.Hints().Count()
	}

	// The overlay places the input from config.
	err := h.overlayPort.DrawHintSearch(ports.HintSearch{
		Screen:      h.screenBounds,
		Query:       ctx.SearchQuery(),
		ResultCount: resultCount,
	})
	if err != nil {
		if derrors.IsNotSupported(err) {
			// No search input on this backend, or the anchor didn't fit. The
			// overlay logs which.
			h.logger.Debug("Hint search input not drawn")

			return
		}

		h.logger.Error("Failed to draw hint search input", zap.Error(err))
	}
}

// hideHintSearchInput hides the search input and leaves the labels.
func (h *handlerState) hideHintSearchInput() {
	if h.overlayPort == nil {
		return
	}

	h.overlayPort.HideHintSearch()
}

// handleGridModeKey handles key processing for grid mode.
func (h *handlerState) handleGridModeKey(key string) {
	if h.grid.Router == nil {
		h.logger.Debug("Grid router is nil, ignoring key press")

		return
	}

	gridKeyResult := h.grid.Router.RouteKey(key)

	if gridKeyResult.Complete() {
		targetPoint := gridKeyResult.TargetPoint()

		// Window local to global coordinates.
		absolutePoint := geometry.ConvertToAbsoluteCoordinates(targetPoint, h.screenBounds)
		h.grid.Context.SetSelectionPoint(absolutePoint)

		h.logger.Debug(
			"Grid move mouse",
			zap.Int("x", absolutePoint.X),
			zap.Int("y", absolutePoint.Y),
		)

		repeat := h.grid.Context.Repeat()
		pendingAction := h.grid.Context.PendingAction()
		pendingModifier := h.grid.Context.PendingModifier()
		cursorFollowSelection := h.grid.Context.CursorFollowSelection()
		captureScope := h.grid.Context.CaptureScope()
		noSubgrid := h.grid.Context.NoSubgrid()

		if pendingAction == nil && !repeat && !cursorFollowSelection {
			h.refreshGridVirtualPointer()

			return
		}

		h.moveCursorAndHandleAction(
			absolutePoint,
			pendingAction,
			pendingModifier,
			repeat, // Re-activate grid mode when --repeat is set
			func() {
				h.activateGridModeWithAction(modecmd.Activation{
					Mode:                  domain.ModeGrid,
					Action:                pendingAction,
					Modifier:              pendingModifier,
					Repeat:                &repeat,
					CursorFollowSelection: &cursorFollowSelection,
					CaptureScope:          &captureScope,
					NoSubgrid:             &noSubgrid,
					// OnExit stays nil to preserve the stored steps.
				})
			},
		)
	} else if targetPoint := gridKeyResult.TargetPoint(); !targetPoint.Eq(image.Point{}) {
		absolutePoint := geometry.ConvertToAbsoluteCoordinates(targetPoint, h.screenBounds)
		h.grid.Context.SetSelectionPoint(absolutePoint)

		if !h.grid.Context.CursorFollowSelection() {
			h.refreshGridVirtualPointer()

			return
		}

		moveCursorErr := h.actionService.MoveCursorToPoint(h.ctx, absolutePoint)
		if moveCursorErr != nil {
			h.logger.Error("Failed to move cursor", zap.Error(moveCursorErr))
		}
	}
}

// shiftPrefix is the Linux and Windows taps' Shift prefix after
// keyvocab.NormalizeKeyForComparison.
const shiftPrefix = "shift+"
