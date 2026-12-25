//go:build !darwin

package manager_test

// Asserted off macOS only. There the indicators and virtual pointer each open
// a native window, which a unit test shouldn't allocate. The wiring is shared.

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestBase_BuildFromConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		hints      bool
		grid       bool
		recursive  bool
		wantHints  bool
		wantGrid   bool
		wantRecurs bool
	}{
		{
			name: "every mode enabled", hints: true, grid: true, recursive: true,
			wantHints: true, wantGrid: true, wantRecurs: true,
		},
		{
			name: "every mode disabled", hints: false, grid: false, recursive: false,
			wantHints: false, wantGrid: true, wantRecurs: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.DefaultConfig()
			cfg.Hints.Enabled = testCase.hints
			cfg.Grid.Enabled = testCase.grid
			cfg.RecursiveGrid.Enabled = testCase.recursive

			base := manager.NewBase(nil)

			built, err := base.BuildComponents(manager.ComponentSpec{
				Config: cfg,
				Theme:  lightTheme{},
				Logger: zap.NewNop(),
			})
			if err != nil {
				t.Fatalf("BuildComponents() error = %v, want nil", err)
			}

			if (built.Hints != nil) != testCase.wantHints {
				t.Errorf(
					"hints overlay built = %t, want %t",
					built.Hints != nil,
					testCase.wantHints,
				)
			}

			if (built.Grid != nil) != testCase.wantGrid {
				t.Errorf("grid overlay built = %t, want %t", built.Grid != nil, testCase.wantGrid)
			}

			if (built.RecursiveGrid != nil) != testCase.wantRecurs {
				t.Errorf(
					"recursive-grid overlay built = %t, want %t",
					built.RecursiveGrid != nil,
					testCase.wantRecurs,
				)
			}

			if built.ModeIndicator == nil {
				t.Error("no mode indicator overlay was built")
			}

			if built.StickyModifiers == nil {
				t.Error("no sticky modifiers indicator overlay was built")
			}

			if built.VirtualPointer == nil {
				t.Error("no virtual pointer overlay was built")
			}
		})
	}
}

func TestBase_BuildRegisters(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	built, err := base.BuildComponents(manager.ComponentSpec{
		Config: config.DefaultConfig(),
		Theme:  lightTheme{},
		Logger: zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("BuildComponents() error = %v, want nil", err)
	}

	if base.ModeIndicatorOverlay() != built.ModeIndicator {
		t.Error("the mode indicator it built is not the one it kept")
	}

	if base.GridOverlay() != built.Grid {
		t.Error("the grid overlay it built is not the one it kept")
	}

	if base.VirtualPointerOverlay() != built.VirtualPointer {
		t.Error("the virtual pointer it built is not the one it kept")
	}

	// Through the port, like every caller.
	base.ShowIndicator(ports.ModeIndicator)
	base.HideIndicator(ports.ModeIndicator)
}
