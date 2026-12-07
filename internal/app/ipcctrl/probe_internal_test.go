package ipcctrl

import (
	"slices"
	"testing"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/domain"
)

// probeCommand builds a probe request as the CLI sends it. The action names
// the probe and the args carry only the element collection flags.
func probeCommand(args ...string) ipc.Command {
	return ipc.Command{Action: domain.CommandQueryHints, Args: args}
}

func TestExtractProbeOptions_CollectFlags(t *testing.T) {
	handler := &ModesHandler{}

	opts, resp := handler.extractProbeOptions(probeCommand(
		"--role=AXButton,AXLink",
		"--text=OK",
		"--strategy=vision",
		"--label-direction=reverse",
		"--split-word",
	))
	if resp != nil {
		t.Fatalf("probe request was refused: %s", resp.Message)
	}

	if !slices.Equal(opts.FilterRoles, []string{"AXButton", "AXLink"}) {
		t.Errorf("FilterRoles = %v, want the two roles given", opts.FilterRoles)
	}

	if !slices.Equal(opts.FilterTextContains, []string{"OK"}) {
		t.Errorf("FilterTextContains = %v, want [OK]", opts.FilterTextContains)
	}

	if opts.Strategy != domain.StrategyVision {
		t.Errorf("Strategy = %q, want %q", opts.Strategy, domain.StrategyVision)
	}

	if opts.LabelDirection != domain.LabelDirectionReverse {
		t.Errorf("LabelDirection = %q, want %q", opts.LabelDirection, domain.LabelDirectionReverse)
	}

	if !opts.SplitWord {
		t.Error("SplitWord did not take effect")
	}
}

func TestExtractProbeOptions_ActivateFlags(t *testing.T) {
	handler := &ModesHandler{}

	for _, arg := range []string{
		"--action=left_click",
		"--repeat",
		flagToggle,
		"--on-exit=scroll",
		"--search",
		"--cursor-selection-mode=hold",
		leftClick,
	} {
		t.Run(arg, func(t *testing.T) {
			_, resp := handler.extractProbeOptions(probeCommand(arg))
			if resp == nil {
				t.Errorf("%s was accepted by a probe request; it describes an activation", arg)
			}
		})
	}
}

func TestExtractProbeOptions_MissingValue(t *testing.T) {
	handler := &ModesHandler{}

	for _, arg := range []string{"--role", "--text", "--strategy", "--label-direction"} {
		t.Run(arg, func(t *testing.T) {
			_, resp := handler.extractProbeOptions(probeCommand(arg))
			if resp == nil {
				t.Errorf("%s with no value was accepted", arg)
			}
		})
	}
}

func TestExtractProbeOptions_InvalidValue(t *testing.T) {
	handler := &ModesHandler{}

	for _, arg := range []string{"--strategy=telepathy", "--label-direction=sideways"} {
		t.Run(arg, func(t *testing.T) {
			_, resp := handler.extractProbeOptions(probeCommand(arg))
			if resp == nil {
				t.Fatalf("%s was accepted", arg)
			}

			if resp.Code != ipc.CodeInvalidInput {
				t.Errorf("code = %s, want %s", resp.Code, ipc.CodeInvalidInput)
			}
		})
	}
}
