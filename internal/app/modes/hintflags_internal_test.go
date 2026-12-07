package modes

import (
	"testing"

	"github.com/y3owk1n/neru/internal/app/components/hints"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// The flag values these cases repeat.
const (
	stepScroll      = "scroll"
	dirReverse      = "reverse"
	strategyVision  = "vision"
	strategyAXTree  = "axtree"
	actionLeftClick = "left_click"
)

// populatedContext returns a context with every flag set, so a case can tell
// kept from reset.
func populatedContext() *hints.Context {
	action := actionLeftClick
	modifier := keyPartCmd

	ctx := &hints.Context{}
	ctx.SetPendingAction(&action)
	ctx.SetPendingModifier(&modifier)
	ctx.SetOnExit([]string{stepScroll})
	ctx.SetCursorFollowSelection(true)
	ctx.SetFilterRoles([]string{"AXButton"})
	ctx.SetFilterTextContains([]string{"OK"})
	ctx.SetStartWithSearch(true)
	ctx.SetHideOnEmptySearch(true)
	ctx.SetExitOnUnmatched(true)
	ctx.SetStrategyOverride(strategyVision)
	ctx.SetLabelDirectionOverride(dirReverse)
	ctx.SetSplitWord(true)

	return ctx
}

func TestApplyHintFlags_RefreshUnset(t *testing.T) {
	ctx := populatedContext()

	applyHintFlags(ctx, modecmd.Activation{}, true)

	if ctx.PendingAction() == nil || *ctx.PendingAction() != actionLeftClick {
		t.Errorf(
			"PendingAction = %v, want the action the mode was activated with",
			ctx.PendingAction(),
		)
	}

	if ctx.PendingModifier() == nil || *ctx.PendingModifier() != keyPartCmd {
		t.Errorf("PendingModifier = %v, want it kept", ctx.PendingModifier())
	}

	if !ctx.CursorFollowSelection() {
		t.Error("CursorFollowSelection was reset; want it kept across a refresh")
	}

	if ctx.StrategyOverride() != strategyVision {
		t.Errorf("StrategyOverride = %q, want it kept", ctx.StrategyOverride())
	}

	if ctx.LabelDirectionOverride() != dirReverse {
		t.Errorf("LabelDirectionOverride = %q, want it kept", ctx.LabelDirectionOverride())
	}

	if !ctx.SplitWord() {
		t.Error("SplitWord was reset; want it kept across a refresh")
	}

	if !ctx.StartWithSearch() {
		t.Error("StartWithSearch was reset; want it kept across a refresh")
	}

	if !ctx.HideOnEmptySearch() {
		t.Error("HideOnEmptySearch was reset; want it kept across a refresh")
	}

	if !ctx.ExitOnUnmatched() {
		t.Error("ExitOnUnmatched was reset; want it kept across a refresh")
	}

	if len(ctx.FilterRoles()) != 1 {
		t.Errorf("FilterRoles = %v, want them kept", ctx.FilterRoles())
	}

	if len(ctx.FilterTextContains()) != 1 {
		t.Errorf("FilterTextContains = %v, want them kept", ctx.FilterTextContains())
	}

	if len(ctx.OnExit()) != 1 {
		t.Errorf("OnExit = %v, want it kept", ctx.OnExit())
	}
}

func TestApplyHintFlags_RefreshGiven(t *testing.T) {
	ctx := populatedContext()

	action := "right_click"
	splitWord := false
	strategy := strategyAXTree

	applyHintFlags(ctx, modecmd.Activation{
		Action:    &action,
		SplitWord: &splitWord,
		Strategy:  &strategy,
	}, true)

	if ctx.PendingAction() == nil || *ctx.PendingAction() != "right_click" {
		t.Errorf("PendingAction = %v, want the flag that was given", ctx.PendingAction())
	}

	if ctx.SplitWord() {
		t.Error("SplitWord = true, want the false it was given rather than the old true")
	}

	if ctx.StrategyOverride() != strategyAXTree {
		t.Errorf("StrategyOverride = %q, want the flag that was given", ctx.StrategyOverride())
	}

	// Everything else stays as it was.
	if ctx.LabelDirectionOverride() != dirReverse {
		t.Errorf("LabelDirectionOverride = %q, want it kept", ctx.LabelDirectionOverride())
	}
}

func TestApplyHintFlags_RefreshEmptyOnExit(t *testing.T) {
	absent := populatedContext()

	applyHintFlags(absent, modecmd.Activation{}, true)

	if len(absent.OnExit()) != 1 {
		t.Errorf("OnExit = %v, want an absent --on-exit to keep the stored steps", absent.OnExit())
	}

	given := populatedContext()

	applyHintFlags(given, modecmd.Activation{OnExit: []string{}}, true)

	if len(given.OnExit()) != 0 {
		t.Errorf(
			"OnExit = %v, want a given-but-empty --on-exit to clear the stored steps",
			given.OnExit(),
		)
	}
}

func TestApplyHintFlags_FreshUnset(t *testing.T) {
	ctx := populatedContext()
	ctx.SetRepeat(true)

	applyHintFlags(ctx, modecmd.Activation{}, false)

	if ctx.PendingAction() != nil {
		t.Errorf("PendingAction = %v, want it cleared", ctx.PendingAction())
	}

	if ctx.PendingModifier() != nil {
		t.Errorf("PendingModifier = %v, want it cleared", ctx.PendingModifier())
	}

	if ctx.StrategyOverride() != "" {
		t.Errorf("StrategyOverride = %q, want it cleared", ctx.StrategyOverride())
	}

	if ctx.LabelDirectionOverride() != "" {
		t.Errorf("LabelDirectionOverride = %q, want it cleared", ctx.LabelDirectionOverride())
	}

	if ctx.SplitWord() {
		t.Error("SplitWord = true, want it cleared")
	}

	if ctx.StartWithSearch() {
		t.Error("StartWithSearch = true, want it cleared")
	}

	if ctx.HideOnEmptySearch() {
		t.Error("HideOnEmptySearch = true, want it cleared")
	}

	if ctx.ExitOnUnmatched() {
		t.Error("ExitOnUnmatched = true, want it cleared")
	}

	if ctx.Repeat() {
		t.Error("Repeat = true, want a fresh activation to start without it")
	}

	if ctx.FilterRoles() != nil {
		t.Errorf("FilterRoles = %v, want them cleared", ctx.FilterRoles())
	}

	if ctx.FilterTextContains() != nil {
		t.Errorf("FilterTextContains = %v, want them cleared", ctx.FilterTextContains())
	}

	if ctx.OnExit() != nil {
		t.Errorf("OnExit = %v, want it cleared", ctx.OnExit())
	}
}

func TestApplyHintFlags_FreshGiven(t *testing.T) {
	ctx := &hints.Context{}

	action := "double_click"
	search := true
	exitOnUnmatched := true
	labelDirection := dirReverse

	applyHintFlags(ctx, modecmd.Activation{
		Action:          &action,
		Search:          &search,
		ExitOnUnmatched: &exitOnUnmatched,
		LabelDirection:  &labelDirection,
		FilterRoles:     []string{"AXLink"},
	}, false)

	if ctx.PendingAction() == nil || *ctx.PendingAction() != "double_click" {
		t.Errorf("PendingAction = %v, want the flag that was given", ctx.PendingAction())
	}

	if !ctx.StartWithSearch() {
		t.Error("StartWithSearch = false, want the flag that was given")
	}

	if !ctx.ExitOnUnmatched() {
		t.Error("ExitOnUnmatched = false, want the flag that was given")
	}

	if ctx.LabelDirectionOverride() != dirReverse {
		t.Errorf(
			"LabelDirectionOverride = %q, want the flag that was given",
			ctx.LabelDirectionOverride(),
		)
	}

	if len(ctx.FilterRoles()) != 1 || ctx.FilterRoles()[0] != "AXLink" {
		t.Errorf("FilterRoles = %v, want the flag that was given", ctx.FilterRoles())
	}
}
