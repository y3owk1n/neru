package modes

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/app/components"
	componenthints "github.com/y3owk1n/neru/v2/internal/app/components/hints"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

func TestAdvanceCycles_CurrentStrategy(t *testing.T) {
	tests := []struct {
		name     string
		current  domain.Mode
		inUse    string
		wantNext string
	}{
		{"entering from idle keeps the first entry", domain.ModeIdle, "", domain.StrategyAXTree},
		{
			"open on the first entry steps to the second",
			domain.ModeHints,
			domain.StrategyAXTree,
			domain.StrategyVision,
		},
		{
			"open on the last entry wraps",
			domain.ModeHints,
			domain.StrategyVision,
			domain.StrategyAXTree,
		},
		{
			"open on a strategy outside the list starts it",
			domain.ModeHints,
			domain.StrategyContour,
			domain.StrategyAXTree,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			appState := state.NewAppState()
			appState.SetMode(testCase.current)

			hintContext := &componenthints.Context{}
			hintContext.SetActiveScan(testCase.inUse, domain.CaptureScopeWindow)

			handler := newHandlerWithState(handlerState{
				logger:   zap.NewNop(),
				appState: appState,
				hints:    &components.HintsComponent{Context: hintContext},
			})

			activation, err := modecmd.Parse(domain.ModeHints, []string{"--strategy=axtree,vision"})
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}

			handler.advanceCycles(&activation, NewHintsMode(&handler.handlerState))

			if got := *activation.Strategy; got != testCase.wantNext {
				t.Errorf("strategy = %q, want %q", got, testCase.wantNext)
			}
		})
	}
}

func TestCycleOnLastEntry_LastStrategy(t *testing.T) {
	const cycle = domain.StrategyAXTree + "," + domain.StrategyContour

	tests := []struct {
		name     string
		strategy string
		inUse    string
		wantExit bool
	}{
		{"open on the first entry advances", cycle, domain.StrategyAXTree, false},
		{"open on the last entry exits", cycle, domain.StrategyContour, true},
		{
			"open on a strategy outside the list advances",
			cycle,
			domain.StrategyVision,
			false,
		},
		{"a single strategy exits", domain.StrategyAXTree, domain.StrategyAXTree, true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			appState := state.NewAppState()
			appState.SetMode(domain.ModeHints)

			hintContext := &componenthints.Context{}
			hintContext.SetActiveScan(testCase.inUse, domain.CaptureScopeWindow)

			handler := newHandlerWithState(handlerState{
				logger:   zap.NewNop(),
				appState: appState,
				hints:    &components.HintsComponent{Context: hintContext},
			})

			activation, err := modecmd.Parse(
				domain.ModeHints,
				[]string{"--toggle", "--strategy=" + testCase.strategy},
			)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}

			if got := handler.cycleOnLastEntry(activation); got != testCase.wantExit {
				t.Errorf("cycleOnLastEntry = %v, want %v", got, testCase.wantExit)
			}
		})
	}
}
