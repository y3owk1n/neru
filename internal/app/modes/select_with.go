package modes

import (
	"context"
	"image"
	"strings"
	"time"

	"go.uber.org/zap"

	configpkg "github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/keyvocab"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

// routeSelectWithLabelKey types a hint character held with a select_with
// modifier into the label, ahead of the bindings, and reports whether it did.
// Validation refuses bindings for such chords. Other modified keys go to the
// bindings.
//
// Caller must hold h.mu.
func (h *handlerState) routeSelectWithLabelKey(key string) bool {
	if h.appState.CurrentMode() != domain.ModeHints ||
		h.hints == nil || h.hints.Context == nil || h.config == nil {
		return false
	}

	// Cheap checks first, so a bare label key returns before settleKeymaps.
	// For that key only handleHotkey (key_dispatch.go) calls it.
	normalized := keyvocab.NormalizeKeyForComparison(key)

	idx := strings.LastIndex(normalized, "+")
	if idx <= 0 || idx == len(normalized)-1 {
		return false
	}

	modifiers, base := normalized[:idx], normalized[idx+1:]
	if len(base) != 1 || !strings.Contains(strings.ToLower(h.config.Hints.HintCharacters), base) {
		return false
	}

	h.settleKeymaps()

	if _, ok := h.selectWith.Lookup(modifiers); !ok {
		return false
	}

	h.handleHintsLabelKey(base, modifiers)

	return true
}

// selectWithPlan holds what finishing a select_with selection needs from its
// session, captured before the steps run, since a step may leave the session.
type selectWithPlan struct {
	session         uint64
	activation      modecmd.Activation
	pendingAction   *string
	pendingModifier *string
	repeat          bool
	onExit          []string
	env             []string
	// actionName is reported as the exit action on completion. Empty for a
	// select_with entry.
	actionName string
	// settle means the selection may have clicked, so wait before a rescan.
	settle bool
	// failed ends the session as canceled with no --on-exit.
	failed bool
}

// selectWithEntry moves the cursor to the selected hint and runs entry's steps
// there in place of the session's --action.
//
// Caller must hold h.mu.
func (h *handlerState) selectWithEntry(point image.Point, entry configpkg.Binding) {
	h.logger.Debug("Hint selected with modifiers",
		zap.String("entry", entry.Key),
		zap.Int("step_count", len(entry.Steps)))

	if !copiesBeforeOtherSteps(entry.Steps, isCopyTextAction(h.hints.Context.PendingAction())) {
		h.selectedHintReadable = false
	}

	h.runSelectionSteps(point, entry.Key, entry.Steps)
}

// copyTextSelection copies the selected hint's text in a copy_text session.
// The screen read and clipboard write run on a goroutine off h.mu, since either
// can be slow. Under --repeat, label keys typed meanwhile are held for the
// reopened hints.
//
// Caller must hold h.mu.
func (h *handlerState) copyTextSelection(point image.Point) {
	plan := h.newSelectionPlan(point, string(action.NameCopyText))

	if h.clipboard == nil {
		plan.failed = true
		h.finishSelectWith(plan)

		return
	}

	h.selectWithInFlight = true
	h.selectWithSession = plan.session
	h.holdLabelKeys = plan.repeat
	h.heldLabelKeys = nil

	hint := h.selectedHintCopy()

	go func() {
		defer func() {
			if r := recover(); r != nil {
				h.logger.Error("Panic in copy_text", zap.Any("recover", r))
			}
		}()

		text, err := h.textToCopy(h.ctx, hint)
		// --repeat skips a hint with no text and stays open.
		plan.failed = err != nil && !plan.repeat

		if err == nil {
			err = h.clipboard.WriteText(h.ctx, text)
			plan.failed = err != nil
		}

		if err != nil {
			h.logger.Warn("Failed to copy the hint's text", zap.Error(err))
		}

		h.outer.finishSelectWithAfterSteps(plan)
	}()
}

// runSelectionSteps moves the cursor to the selected hint, runs steps there,
// then finishes the session as its --action would have. source labels the
// steps in logs and for modifier suppression.
//
// Steps run on a goroutine since a step may reach the handler through IPC.
// Finishing re-enters through outer, guarded by the session token. Until then
// label keys are dropped (selectWithPending), but bindings and Escape work.
//
// Caller must hold h.mu.
func (h *handlerState) runSelectionSteps(point image.Point, source string, steps []string) {
	plan := h.newSelectionPlan(point, "")

	if h.executeActionSequence == nil {
		h.finishSelectWith(plan)

		return
	}

	plan.settle = true
	h.selectWithInFlight = true
	h.selectWithSession = plan.session
	h.holdLabelKeys = false
	h.heldLabelKeys = nil

	steps = append([]string(nil), steps...)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				h.logger.Error("Panic in selection steps",
					zap.Any("recover", r),
					zap.String("source", source))
			}
		}()

		h.executeActionSequence(source, steps, plan.env)
		h.outer.finishSelectWithAfterSteps(plan)
	}()
}

// newSelectionPlan moves the cursor to the selected hint, publishes the
// selection, and captures the plan.
//
// Caller must hold h.mu.
func (h *handlerState) newSelectionPlan(point image.Point, actionName string) selectWithPlan {
	moveErr := h.actionService.MoveCursorToPoint(h.ctx, point)
	if moveErr != nil {
		h.logger.Error("Failed to move cursor", zap.Error(moveErr))
	}

	selection := h.publishSelect(point, actionName)

	return selectWithPlan{
		session:         h.modeSession,
		activation:      h.hintSessionActivation(),
		pendingAction:   h.hints.Context.PendingAction(),
		pendingModifier: h.hints.Context.PendingModifier(),
		repeat:          h.hints.Context.Repeat(),
		onExit:          h.currentModeOnExit(),
		env:             selection.Env(),
		actionName:      actionName,
	}
}

// finishSelectWithAfterSteps finishes a select_with selection once its steps
// have run.
func (h *Handler) finishSelectWithAfterSteps(plan selectWithPlan) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.ctx.Err() != nil {
		return
	}

	h.finishSelectWith(plan)
}

// selectWithPending reports whether a select_with selection made in the
// current session is still running its steps.
//
// Caller must hold h.mu.
func (h *handlerState) selectWithPending() bool {
	return h.selectWithInFlight && h.selectWithSession == h.modeSession
}

// holdingLabelKeys reports whether a --repeat copy made in the current session
// is still running.
//
// Caller must hold h.mu.
func (h *handlerState) holdingLabelKeys() bool {
	return h.holdLabelKeys && h.selectWithPending()
}

// finishSelectWith ends a select_with selection as the session's --action
// would. Hints reopen under --repeat or with no --action, otherwise they exit
// and run --on-exit.
//
// If a step left to idle (exactly one session change), --on-exit still runs.
// Entering another mode, or more than one change, runs nothing. An Escape
// during the steps counts as an idle step. A failed action cancels with no
// --on-exit.
//
// Caller must hold h.mu.
func (h *handlerState) finishSelectWith(plan selectWithPlan) {
	var held []labelKey

	// Clear only this selection's guard. A later session may have one running.
	if h.selectWithSession == plan.session {
		held = h.heldLabelKeys
		h.selectWithInFlight = false
		h.holdLabelKeys = false
		h.heldLabelKeys = nil
	}

	if h.modeSession != plan.session {
		if !plan.failed && h.modeSession == plan.session+1 &&
			h.appState.CurrentMode() == domain.ModeIdle {
			h.runOnExit(plan.onExit, plan.env)
		}

		return
	}

	if plan.failed {
		h.appState.SetModeExitReason(state.ModeExitReasonCancelled)
		h.exitMode()

		return
	}

	if plan.repeat || plan.pendingAction == nil {
		// Let the app handle the steps' clicks before the rescan.
		if plan.settle {
			time.Sleep(postActionSettleDelay)
		}

		h.reactivateHintSession(
			plan.activation,
			plan.pendingAction,
			plan.pendingModifier,
			plan.repeat,
		)
		h.typeHeldLabelKeys(held)

		return
	}

	h.appState.SetModeExitReason(state.ModeExitReasonCompleted)
	h.exitAction = plan.actionName
	h.exitMode()
	h.runOnExit(plan.onExit, plan.env)
}

// labelKey is one label key, the select_with modifiers held with it and the
// character it types.
type labelKey struct {
	key, modifiers, text string
}

// typeHeldLabelKeys types the keys held during a copy into the reopened hints.
// One that completes a label starts the next copy, which holds the rest. With
// --search they go to the search box.
//
// Caller must hold h.mu.
func (h *handlerState) typeHeldLabelKeys(keys []labelKey) {
	defer func() { h.typedText = "" }()

	for _, held := range keys {
		if h.appState.CurrentMode() != domain.ModeHints {
			return
		}

		h.typedText = held.text

		if h.hints.Context.SearchActive() {
			h.handleSearchInputKey(held.key)
		} else {
			h.handleHintsLabelKey(held.key, held.modifiers)
		}
	}
}

// selectWithChords returns every chord a select_with modifier set makes with a
// hint character, for the event tap to consume. Shift-only sets are skipped,
// since Shift chords never pass through.
//
// Caller must hold h.mu, with the keymaps settled.
func (h *handlerState) selectWithChords() []string {
	if h.selectWith.Len() == 0 || h.config == nil {
		return nil
	}

	hintCharacters := strings.ToLower(h.config.Hints.HintCharacters)
	chords := make([]string, 0, h.selectWith.Len()*len(hintCharacters))

	for _, modifiers := range h.selectWith.ModifierSets() {
		for _, char := range hintCharacters {
			chord := modifiers + "+" + string(char)
			if keyvocab.HasPassthroughModifier(chord) {
				chords = append(chords, chord)
			}
		}
	}

	return chords
}

// rememberSelectedHint records the hint the user just selected, for copy_text.
//
// Caller must hold h.mu.
func (h *handlerState) rememberSelectedHint(elem *element.Element) {
	h.hintSelected = true
	h.selectedHintText = elem.Text()
	h.selectedHintBounds = elem.Bounds()
	h.selectedHintReadable = elem.IsVisionOnly()
	h.selectedHintSession = h.modeSession
}

// copiesBeforeOtherSteps reports whether every copy_text step comes before any
// other step, so the screen is unchanged when the hint is read. With
// sessionCopies, session_action counts as copy_text.
func copiesBeforeOtherSteps(steps []string, sessionCopies bool) bool {
	otherRan := false

	for _, step := range steps {
		fields := strings.Fields(step)
		copies := len(fields) == 2 && fields[0] == domain.CommandAction &&
			(action.Name(fields[1]) == action.NameCopyText ||
				sessionCopies && action.Name(fields[1]) == action.NameSessionAction)

		if copies && otherRan {
			return false
		}

		otherRan = otherRan || !copies
	}

	return true
}

// hintCopy is the selected hint's state, read under h.mu.
type hintCopy struct {
	text     string
	bounds   image.Rectangle
	selected bool
	// readable means the hint came from a screen capture and its hints are
	// still open.
	readable bool
}

// hintToCopy reads the selected hint under h.mu.
func (h *Handler) hintToCopy() hintCopy {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.selectedHintCopy()
}

// selectedHintCopy reads the selected hint.
//
// Caller must hold h.mu.
func (h *handlerState) selectedHintCopy() hintCopy {
	return hintCopy{
		text:     h.selectedHintText,
		bounds:   h.selectedHintBounds,
		selected: h.hintSelected,
		readable: h.selectedHintReadable &&
			h.appState.CurrentMode() == domain.ModeHints &&
			h.modeSession == h.selectedHintSession,
	}
}

// textReadTimeout bounds copy_text's screen read of a hint with no text.
const textReadTimeout = 2 * time.Second

// HintTextToCopy returns the last selected hint's text, for copy_text. Errors
// when no hint was selected since a mode opened or the hint has no text.
//
// A contour or segment hint is only a shape, so its text is read off the
// screen while its hints are still open. Runs without h.mu.
func (h *Handler) HintTextToCopy(ctx context.Context) (string, error) {
	return h.textToCopy(ctx, h.hintToCopy())
}

// textToCopy is HintTextToCopy for a hint already read from the handler.
//
// Caller must not hold h.mu.
func (h *handlerState) textToCopy(ctx context.Context, hint hintCopy) (string, error) {
	if !hint.selected {
		return "", derrors.New(derrors.CodeInvalidInput, "copy_text needs a selected hint")
	}

	if hint.text != "" {
		return hint.text, nil
	}

	if hint.readable && h.hintService != nil {
		readCtx, cancel := context.WithTimeout(ctx, textReadTimeout)
		defer cancel()

		text, err := h.hintService.ReadText(readCtx, hint.bounds)
		if err != nil {
			return "", derrors.Wrap(
				err,
				derrors.CodeActionFailed,
				"failed to read the selected hint's text",
			)
		}

		if strings.TrimSpace(text) != "" {
			return text, nil
		}
	}

	return "", derrors.New(derrors.CodeActionFailed, "the selected hint has no text")
}

// isCopyTextAction reports whether a session's --action is copy_text.
func isCopyTextAction(pendingAction *string) bool {
	return pendingAction != nil &&
		action.Name(strings.TrimSpace(*pendingAction)) == action.NameCopyText
}
