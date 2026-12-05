package modes

import (
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain"
	"github.com/y3owk1n/neru/internal/domain/action"
	"github.com/y3owk1n/neru/internal/domain/event"
	"github.com/y3owk1n/neru/internal/domain/geometry"
	"github.com/y3owk1n/neru/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
	"github.com/y3owk1n/neru/internal/domain/screentext"
	"github.com/y3owk1n/neru/internal/domain/state"
	"github.com/y3owk1n/neru/internal/ports"
)

// executeActionAtPoint executes a pending action at the given point and exits the mode.
// When repeat is true and reActivateFunc is provided, the mode is re-activated
// instead of exiting after performing the action.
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

	// Published before the mode re-arms or exits, so a selection always
	// reaches subscribers ahead of the mode_exit it ends with.
	var selection event.Event
	if !chainFailed {
		selection = h.publishSelect(point, strings.Join(performed, ","))
	}

	if repeat && reActivateFunc != nil && !chainFailed {
		// Wait for the target app to finish processing the click before
		// re-activating (which may move the cursor for grid/recursive-grid).
		// This mirrors the settle delay in handleCursorRestoration and
		// prevents slow apps (Electron, web views) from missing clicks.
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

	// Capture the mode's --on-exit action before exitMode clears the
	// context. It only runs when the action chain was fulfilled and the mode
	// idled through this action path, never on manual escape or a switch.
	onExit := h.currentModeOnExit()

	h.exitMode()

	if !chainFailed {
		h.runOnExit(onExit, selection.Env())
	}
}

// performActionChain performs each action of a comma-separated chain at point,
// holding the modifiers modifierStr names plus the sticky ones, and returns the
// actions performed and whether the chain stopped on a failure. The last result
// is false, with nothing performed, when modifierStr does not parse.
//
// A chain such as left_click,left_click is a double-click, through the native
// click-counting layer.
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

		// Add a small delay between actions so the OS has time to process
		// each click before the next one arrives. This is required for the
		// native click-counting to correctly detect multi-click sequences.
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

		// Track whether any action was a click (not a move-mouse action)
		// so handleCursorRestoration can insert a settling delay.
		if trimmed != "move_mouse" &&
			trimmed != "move_mouse_relative" {
			actionPerformed = true
		}
	}

	// Signal that a click was just performed so handleCursorRestoration
	// can insert a settling delay before moving the cursor.
	if actionPerformed {
		h.cursorState.MarkActionPerformed()
	}

	return performed, chainFailed, true
}

// currentModeOnExit returns the --on-exit steps configured for the currently
// active action mode, or nil when none are set or the mode has no context.
//
// A mode that reports no exit steps at all (scroll, the monitor picker, idle)
// takes no pending --action either, so there is nothing here it could have been
// asked to run and its silence is the same nothing as an empty list.
func (h *handlerState) currentModeOnExit() []string {
	reporter, ok := activeModeExtension[exitStepReporter](h)
	if !ok {
		return nil
	}

	return reporter.ExitSteps()
}

// runOnExit dispatches the mode's --on-exit steps after the pending action was
// fulfilled. They reuse the hotkey action grammar ("action ...", "exec ...",
// mode names) and run asynchronously, because a step may route back through
// IPC into ActivateMode, which acquires h.mu, and the executeActionAtPoint
// caller holds it. Their exec steps get env, the selection's variables.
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

	// No pending action, so re-activate the mode if requested.
	if shouldReActivate && reActivateFunc != nil {
		h.logger.Debug("Re-activating mode after cursor movement")
		reActivateFunc()
	}
}

// publishSelect reports that the mode's target moved to point, and the action
// it ran there, empty when it ran none, and returns the event it published.
// Caller must hold h.mu.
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

// trackSelection runs input, a step the user took, and reports the mode's
// selection when the step set it and nothing during the step reported it
// already. A step that lands on the point already held still counts, such as
// zooming into the center cell. Only the entry points that carry user input
// call it, so opening, refreshing or moving a mode to another display never
// reports a selection. Caller must hold h.mu.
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

// handleHintsLabelKey types key into the label. modifiers is the select_with
// modifier set the key was typed with, in comparison form, or empty for a key
// typed bare. Only the key that completes a label reads it, so the modifiers
// held on that key decide what the selection runs.
func (h *handlerState) handleHintsLabelKey(key, modifiers string) {
	if h.selectWithPending() {
		h.logger.Debug("Label key dropped while a select_with entry runs")

		return
	}

	// Route hint-specific keys via domain hints router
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

	// A key that matched nothing clears the label without leaving hints, so a
	// scan held for the typing can run now.
	if hintKeyResult.ExactHint() == nil {
		h.resumeAutoRefreshIfIdle()

		return
	}

	// The router processed the input. On an exact match, perform the action.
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
			pendingAction == nil, // re-activate on repeat, or when no action (existing behavior)
		func() {
			// A finished selection supersedes any scheduled refresh, since
			// the re-activation scans now.
			h.autoRefresh.stopAll()
			h.reactivateHintSession(session, pendingAction, pendingModifier, repeat)
		},
	)
}

// reactivateHintSession opens hints again for the session that just selected.
// With repeat, the fresh context takes the session's action, modifier and
// flags back so later selections continue the cycle, but only when the
// re-activation succeeded and the mode is still hints.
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

	// screentext.Key turns a shifted key into the character it types, as
	// Shift+4 into $.
	char, ok := screentext.Key(key)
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

	// When HideOnEmptySearch is active and the query is empty, hide all hints.
	// This lets the user see nothing until they type a search query.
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

	// A hint carries a matched prefix only when the label typed after the
	// search text kept it, so a single match by text alone still waits for
	// Return.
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

	// The label input starts empty once the search closes, so redraw the hints
	// left on screen without the label prefix the search highlighted.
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
		// When a pending action is configured and more than one hint matches
		// the search query, just close the search overlay without executing
		// the action. This lets the user type the exact hint label to select
		// an element instead of blindly acting on the first match.
		if ctx.PendingAction() != nil && visibleHints.Count() > 1 {
			h.cycleHintIndex = -1
			// The label still to type holds auto-refresh, so the filtered set
			// stays put.
			h.hintLabelSelectionPending = true

			return
		}

		// Return selects the match within its own keystroke. A deferred
		// selection acted on whatever hints were up when it ran, which after a
		// quick label or a re-arm was a different set.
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

	// Every hint is back on screen, so a label owed after an earlier search
	// confirm is no longer owed.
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

	// Where the input sits is resolved from configuration by the overlay. The
	// handler says what is in it and which screen it is on, and nothing else.
	err := h.overlayPort.DrawHintSearch(ports.HintSearch{
		Screen:      h.screenBounds,
		Query:       ctx.SearchQuery(),
		ResultCount: resultCount,
	})
	if err != nil {
		if derrors.IsNotSupported(err) {
			// Either the backend draws no search input or it could not place
			// the configured anchor. Both mean nothing is on screen, and the
			// overlay says which it was.
			h.logger.Debug("Hint search input not drawn")

			return
		}

		h.logger.Error("Failed to draw hint search input", zap.Error(err))
	}
}

// hideHintSearchInput takes the search input off the screen, leaving the hint
// labels behind it where they are.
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

		// Convert from window-local coordinates to absolute screen coordinates.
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

// shiftPrefix is how the Linux and Windows taps name a key typed with Shift
// held, after keyvocab.NormalizeKeyForComparison.
const shiftPrefix = "shift+"
