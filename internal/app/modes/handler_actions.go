package modes

import (
	"context"
	"image"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/bisect"
)

// ResetCurrentMode clears the active mode's accumulated input without exiting
// it. A mode with no input to clear says so in the debug log.
func (h *Handler) ResetCurrentMode() {
	h.mu.Lock()
	defer h.mu.Unlock()

	editor, ok := activeModeEffect[inputEditor](&h.handlerState, extensionInputEditing)
	if !ok {
		return
	}

	h.trackSelection(editor.ResetInput)
}

// BackspaceCurrentMode takes back the active mode's most recent unit of input
// without exiting it. A mode with no input to take back says so in the debug
// log.
func (h *Handler) BackspaceCurrentMode() {
	h.mu.Lock()
	defer h.mu.Unlock()

	editor, ok := activeModeEffect[inputEditor](&h.handlerState, extensionInputEditing)
	if !ok {
		return
	}

	h.trackSelection(editor.Backspace)
}

// MoveCellCurrentMode slides the active mode's selection count cells in dir
// without changing layer. Grid moves an open subgrid, recursive grid slides the
// region at the current depth and may cross into the next parent. Other modes
// and moves off screen are ignored.
func (h *Handler) MoveCellCurrentMode(dir domain.Direction, count int) {
	h.mu.Lock()
	defer h.mu.Unlock()

	navigator, ok := activeModeExtension[cellNavigator](&h.handlerState)
	if !ok {
		return
	}

	h.trackSelection(func() { navigator.MoveCell(dir, count) })
}

// BisectCurrentMode keeps the half or quadrant of the active mode's region
// that cut names, count times over as one press. A mode that does not bisect
// says so in the debug log.
func (h *Handler) BisectCurrentMode(cut bisect.Cut, count int) {
	h.mu.Lock()
	defer h.mu.Unlock()

	cutter, ok := activeModeEffect[bisector](&h.handlerState, extensionBisecting)
	if !ok {
		return
	}

	h.trackSelection(func() { cutter.Bisect(cut, count) })
}

// StartHintSearch activates text filtering for hints mode. confirmOnLabel
// turns on --confirm-on-label for this search alone.
func (h *Handler) StartHintSearch(confirmOnLabel bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.startHintSearch(confirmOnLabel)
}

// CycleHint selects the next or previous visible hint. executeAction runs the
// pending action on it (search confirm). Without it only the cursor moves
// (cycle_hint IPC).
func (h *Handler) CycleHint(ctx context.Context, backward bool, executeAction bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.cycleHint(ctx, backward, executeAction)
}

// RefreshHints rescans the open hints session with its activation flags. It
// skips ActivateMode, which would advance a strategy cycle or exit on --toggle.
// Supplied targets are refused since there is nothing to rescan.
func (h *Handler) RefreshHints() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.appState.CurrentMode() != domain.ModeHints {
		return derrors.New(derrors.CodeInvalidInput, "refresh_hints requires hints mode")
	}

	if h.hints == nil || h.hints.Context == nil {
		return derrors.New(derrors.CodeActionFailed, "hints component not available")
	}

	if h.hints.Context.TargetsSupplied() {
		return derrors.New(
			derrors.CodeInvalidInput,
			"refresh_hints cannot rescan supplied targets",
		)
	}

	h.activationRefusal = nil
	h.refreshHintSession()

	// A refresh that can't draw exits the mode and tells the caller why.
	if h.appState.CurrentMode() != domain.ModeHints {
		if h.activationRefusal != nil {
			return h.activationRefusal
		}

		return derrors.New(
			derrors.CodeActionFailed,
			"refresh_hints found no hints, hints mode exited",
		)
	}

	return nil
}

// SessionAction runs the hints session's --action (with --modifier and sticky
// modifiers) at the cursor and leaves the mode open, for select_with. No
// --action means nothing runs. A copy_text session returns the selected hint's
// text and true, and the caller writes the clipboard off h.mu.
//
// The cursor is read before locking because on Wayland it can wait on the
// compositor.
func (h *Handler) SessionAction(ctx context.Context) (string, bool, error) {
	point, cursorErr := h.actionService.CursorPositionForAction(ctx)

	hint, copyText, err := h.lockedSessionAction(point, cursorErr)
	if err != nil || !copyText {
		return "", false, err
	}

	text, err := h.textToCopy(ctx, hint)

	return text, true, err
}

// lockedSessionAction runs sessionAction under h.mu.
func (h *Handler) lockedSessionAction(point image.Point, cursorErr error) (hintCopy, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.sessionAction(point, cursorErr)
}

// sessionAction is the body of SessionAction. For copy_text it returns the
// selected hint, read under h.mu. Caller must hold h.mu.
func (h *handlerState) sessionAction(point image.Point, cursorErr error) (hintCopy, bool, error) {
	if h.appState.CurrentMode() != domain.ModeHints {
		return hintCopy{}, false, derrors.New(
			derrors.CodeInvalidInput,
			"session_action requires hints mode",
		)
	}

	if h.hints == nil || h.hints.Context == nil {
		return hintCopy{}, false, derrors.New(
			derrors.CodeActionFailed,
			"hints component not available",
		)
	}

	pending := h.hints.Context.PendingAction()
	if pending == nil {
		return hintCopy{}, false, nil
	}

	if isCopyTextAction(pending) {
		return h.selectedHintCopy(), true, nil
	}

	if cursorErr != nil {
		return hintCopy{}, false, derrors.Wrap(
			cursorErr,
			derrors.CodeActionFailed,
			"failed to read the cursor position",
		)
	}

	_, failed, parsed := h.performActionChain(*pending, h.hints.Context.PendingModifier(), point)
	if !parsed || failed {
		return hintCopy{}, false, derrors.New(
			derrors.CodeActionFailed,
			"the session's action failed",
		)
	}

	return hintCopy{}, false, nil
}

// cycleHint is the body of CycleHint. Caller must hold h.mu.
func (h *handlerState) cycleHint(ctx context.Context, backward bool, executeAction bool) error {
	if h.appState.CurrentMode() != domain.ModeHints {
		return derrors.New(derrors.CodeInvalidInput, "cycle_hint requires hints mode")
	}

	if h.hints == nil || h.hints.Context == nil {
		return derrors.New(derrors.CodeActionFailed, "hints component not available")
	}

	// A selection's steps are still running on these hints.
	if h.selectWithPending() {
		return derrors.New(derrors.CodeInvalidInput, "a selection is still running")
	}

	manager := h.hints.Context.Manager()
	if manager == nil {
		return derrors.New(derrors.CodeActionFailed, "hints manager not available")
	}

	filteredHints := manager.FilteredHints()
	if len(filteredHints) == 0 {
		filteredHints = h.hints.Context.Hints().All()
	}

	if len(filteredHints) == 0 {
		return derrors.New(derrors.CodeActionFailed, "no hints available")
	}

	if h.cycleHintIndex >= len(filteredHints) {
		h.cycleHintIndex = len(filteredHints) - 1
	}

	switch {
	case h.cycleHintIndex < 0:
		h.cycleHintIndex = 0
		if backward {
			h.cycleHintIndex = len(filteredHints) - 1
		}
	default:
		if backward {
			if h.cycleHintIndex > 0 {
				h.cycleHintIndex--
			} else {
				h.cycleHintIndex = len(filteredHints) - 1
			}
		} else {
			if h.cycleHintIndex < len(filteredHints)-1 {
				h.cycleHintIndex++
			} else {
				h.cycleHintIndex = 0
			}
		}
	}

	selectedHint := filteredHints[h.cycleHintIndex]

	center := selectedHint.Element().Center()

	moveErr := h.actionService.MoveCursorToPoint(ctx, center)
	if moveErr != nil {
		return derrors.Wrap(
			moveErr,
			derrors.CodeActionFailed,
			"failed to move cursor during cycle_hint",
		)
	}

	h.rememberSelectedHint(selectedHint.Element())

	pendingAction := h.hints.Context.PendingAction()

	if executeAction && isCopyTextAction(pendingAction) {
		h.copyTextSelection(center)

		return nil
	}

	pendingModifier := h.hints.Context.PendingModifier()
	if pendingAction != nil && executeAction {
		repeat := h.hints.Context.Repeat()
		session := h.hintSessionActivation()

		h.executeActionAtPoint(pendingAction, pendingModifier, center, repeat, func() {
			h.activateHintModeInternal(session)

			// With repeat, restore the session so later cycles keep running the action.
			if repeat && h.appState.CurrentMode() == domain.ModeHints &&
				h.hints != nil && h.hints.Context != nil {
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
		})

		return nil
	}

	h.publishSelect(center, "")

	return nil
}

func (h *handlerState) startHintSearch(confirmOnLabel bool) error {
	if h.appState.CurrentMode() != domain.ModeHints {
		return derrors.New(derrors.CodeInvalidInput, "search_hints requires hints mode")
	}

	if h.hints == nil || h.hints.Context == nil {
		return derrors.New(derrors.CodeActionFailed, "hints component not available")
	}

	if h.hints.Context.SourceHints() == nil {
		return derrors.New(derrors.CodeActionFailed, "hints not available")
	}

	h.hints.Context.SetSearchQuery("")
	h.hints.Context.SetSearchActive(true)
	h.hints.Context.SetSearchConfirmOnLabel(confirmOnLabel)

	if h.hints.Context.HideOnEmptySearch() {
		// Hide everything until the user types.
		setHintsErr := h.hints.Context.ClearVisibleHints()
		if setHintsErr != nil {
			return setHintsErr
		}
	} else {
		setHintsErr := h.hints.Context.SetVisibleHints(
			h.hints.Context.SourceHints(),
		)
		if setHintsErr != nil {
			return setHintsErr
		}
	}

	h.cycleHintIndex = -1
	h.drawHintSearchInput()

	return nil
}
