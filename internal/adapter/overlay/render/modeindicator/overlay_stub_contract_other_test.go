//go:build !darwin

package modeindicator_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/modeindicator"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// ResolveLabelText in the same file is real, so this stub is easy to miss. See
// "Stubs are loud" in `internal/adapter/platform/AGENTS.md`.
func TestOverlay_DrawModeIndicatorOffDarwin(t *testing.T) {
	t.Parallel()

	overlay, err := modeindicator.NewOverlay(config.DefaultConfig().ModeIndicator, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewOverlay returned error: %v", err)
	}

	// "hints" resolves a label and "bogus" doesn't, so the refusal can't be
	// the empty-label early return in ResolveLabelText.
	for _, mode := range []string{"hints", "bogus"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			drawErr := overlay.DrawModeIndicator(mode)
			if drawErr == nil {
				t.Fatalf(
					"DrawModeIndicator(%q) returned nil off darwin; this overlay has no "+
						"surface, so a caller would read success from a badge never painted",
					mode,
				)
			}

			if !derrors.IsNotSupported(drawErr) {
				t.Errorf("DrawModeIndicator(%q) returned %v (code %q), want CodeNotSupported",
					mode, drawErr, derrors.GetCode(drawErr))
			}
		})
	}
}

// The indicator is redrawn on a poll, so a later success would look like the
// badge arrived.
func TestOverlay_DrawModeIndicatorStable(t *testing.T) {
	t.Parallel()

	overlay, err := modeindicator.NewOverlay(config.DefaultConfig().ModeIndicator, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewOverlay returned error: %v", err)
	}

	for i := range 3 {
		drawErr := overlay.DrawModeIndicator("hints")
		if !derrors.IsNotSupported(drawErr) {
			t.Fatalf("DrawModeIndicator call %d returned %v, want CodeNotSupported every time",
				i+1, drawErr)
		}
	}
}
