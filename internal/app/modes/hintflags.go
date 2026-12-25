package modes

import (
	"github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// applyHintFlags writes an activation's flags into the hint context. A fresh
// activation and a refresh treat an absent flag differently.
func applyHintFlags(ctx *hints.Context, activation modecmd.Activation, isRefresh bool) {
	// Targets aren't inherited, so a refresh without them scans. In-session
	// re-activations pass the session's targets.
	ctx.SetTargets(activation.Targets)

	if isRefresh {
		applyHintFlagOverrides(ctx, activation)

		return
	}

	applyHintFlagsFresh(ctx, activation)
}

// applyHintFlagOverrides writes only the flags a refresh set. Unset flags keep
// the session's values, since a refresh may have none (a space change
// re-entering hints).
func applyHintFlagOverrides(ctx *hints.Context, activation modecmd.Activation) {
	if activation.Action != nil {
		ctx.SetPendingAction(activation.Action)
	}

	if activation.OnExit != nil {
		ctx.SetOnExit(activation.OnExit)
	}

	if activation.Modifier != nil {
		ctx.SetPendingModifier(activation.Modifier)
	}

	if activation.CursorFollowSelection != nil {
		ctx.SetCursorFollowSelection(*activation.CursorFollowSelection)
	}

	if activation.FilterRoles != nil {
		ctx.SetFilterRoles(activation.FilterRoles)
	}

	if activation.FilterTextContains != nil {
		ctx.SetFilterTextContains(activation.FilterTextContains)
	}

	if activation.Search != nil {
		ctx.SetStartWithSearch(*activation.Search)
	}

	if activation.HideOnEmptySearch != nil {
		ctx.SetHideOnEmptySearch(*activation.HideOnEmptySearch)
	}

	if activation.ConfirmOnLabel != nil {
		ctx.SetConfirmOnLabel(*activation.ConfirmOnLabel)
	}

	if activation.ExitOnUnmatched != nil {
		ctx.SetExitOnUnmatched(*activation.ExitOnUnmatched)
	}

	if activation.Strategy != nil {
		ctx.SetStrategyOverride(*activation.Strategy)
	}

	if activation.CaptureScope != nil {
		ctx.SetCaptureScopeOverride(*activation.CaptureScope)
	}

	if activation.LabelDirection != nil {
		ctx.SetLabelDirectionOverride(*activation.LabelDirection)
	}

	if activation.SplitWord != nil {
		ctx.SetSplitWord(*activation.SplitWord)
	}
}

// applyHintFlagsFresh writes every field, so an omitted flag gets its default
// and not the value from the last activation.
func applyHintFlagsFresh(ctx *hints.Context, activation modecmd.Activation) {
	ctx.SetPendingAction(activation.Action)
	ctx.SetOnExit(activation.OnExit)
	ctx.SetPendingModifier(activation.Modifier)
	ctx.SetRepeat(false)
	ctx.SetCursorFollowSelection(
		resolveCursorFollowSelection(activation.CursorFollowSelection),
	)
	ctx.SetFilterRoles(activation.FilterRoles)
	ctx.SetFilterTextContains(activation.FilterTextContains)
	ctx.SetStartWithSearch(activation.Search != nil && *activation.Search)
	ctx.SetHideOnEmptySearch(activation.HideOnEmptySearch != nil && *activation.HideOnEmptySearch)
	ctx.SetConfirmOnLabel(activation.ConfirmOnLabel != nil && *activation.ConfirmOnLabel)
	ctx.SetExitOnUnmatched(activation.ExitOnUnmatched != nil && *activation.ExitOnUnmatched)
	ctx.SetStrategyOverride(derefOr(activation.Strategy, ""))
	ctx.SetCaptureScopeOverride(derefOr(activation.CaptureScope, ""))
	ctx.SetLabelDirectionOverride(derefOr(activation.LabelDirection, ""))
	ctx.SetSplitWord(derefOr(activation.SplitWord, false))
}

// hintSessionActivation rebuilds the open session's activation flags for a
// re-activation. OnExit, action and modifier stay nil so a refresh keeps the
// context's. Caller holds h.mu and h.hints.Context is non-nil.
func (h *handlerState) hintSessionActivation() modecmd.Activation {
	ctx := h.hints.Context
	cursorFollowSelection := ctx.CursorFollowSelection()
	startWithSearch := ctx.StartWithSearch()
	confirmOnLabel := ctx.ConfirmOnLabel()
	exitOnUnmatched := ctx.ExitOnUnmatched()
	strategy := ctx.StrategyOverride()
	captureScope := ctx.CaptureScopeOverride()
	labelDirection := ctx.LabelDirectionOverride()
	splitWord := ctx.SplitWord()

	return modecmd.Activation{
		Mode:                  domain.ModeHints,
		CursorFollowSelection: &cursorFollowSelection,
		FilterRoles:           ctx.FilterRoles(),
		FilterTextContains:    ctx.FilterTextContains(),
		Search:                &startWithSearch,
		ConfirmOnLabel:        &confirmOnLabel,
		ExitOnUnmatched:       &exitOnUnmatched,
		Strategy:              &strategy,
		CaptureScope:          &captureScope,
		LabelDirection:        &labelDirection,
		SplitWord:             &splitWord,
		Targets:               ctx.Targets(),
	}
}

// derefOr returns *value, or fallback when the flag is absent.
func derefOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}

	return *value
}

// hintOverrides are the settings that decide how a hint scan runs.
type hintOverrides struct {
	filterRoles        []string
	filterTextContains []string
	strategy           string
	captureScope       string
	labelDirection     string
	splitWord          bool
}

// resolveHintOverrides reads the overrides from the context applyHintFlags
// just wrote, so a refresh sees the session's flags. Falls back to the
// activation when there is no context.
func (h *handlerState) resolveHintOverrides(activation modecmd.Activation) hintOverrides {
	if h.hints != nil && h.hints.Context != nil {
		return hintOverrides{
			filterRoles:        h.hints.Context.FilterRoles(),
			filterTextContains: h.hints.Context.FilterTextContains(),
			strategy:           h.hints.Context.StrategyOverride(),
			captureScope:       h.hints.Context.CaptureScopeOverride(),
			labelDirection:     h.hints.Context.LabelDirectionOverride(),
			splitWord:          h.hints.Context.SplitWord(),
		}
	}

	return hintOverrides{
		filterRoles:        activation.FilterRoles,
		filterTextContains: activation.FilterTextContains,
		strategy:           derefOr(activation.Strategy, ""),
		captureScope:       derefOr(activation.CaptureScope, ""),
		labelDirection:     derefOr(activation.LabelDirection, ""),
		splitWord:          derefOr(activation.SplitWord, false),
	}
}

// abandonHintActivation gives up on an activation. A refresh also exits, or
// stale labels stay on screen.
func (h *handlerState) abandonHintActivation(isRefresh bool) {
	if isRefresh {
		h.exitMode()
	}
}
