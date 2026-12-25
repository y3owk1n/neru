package manager_test

import (
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	renderhints "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// testPointer is an arbitrary resolved pointer appearance.
var testPointer = manager.PointerAppearance{
	FillColor:  "#ffffff",
	FontFamily: "Test Sans",
	Char:       "x",
	FontSize:   9,
}

// lightTheme is a fixed appearance, so building a component needs no system.
type lightTheme struct{}

func (lightTheme) IsDarkMode() bool { return false }

func TestBase_BuildHeadless(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	built, err := base.BuildComponents(manager.ComponentSpec{
		Config:   config.DefaultConfig(),
		Theme:    lightTheme{},
		Logger:   zap.NewNop(),
		Headless: true,
	})
	if err != nil {
		t.Fatalf("BuildComponents() error = %v, want nil", err)
	}

	if built != (manager.Components{}) {
		t.Errorf("BuildComponents() = %+v, want nothing built for a headless manager", built)
	}

	// Nothing was registered either, so indicator calls still find no surface.
	for _, indicator := range []ports.Indicator{
		ports.ModeIndicator,
		ports.StickyModifiersIndicator,
		ports.VirtualPointerIndicator,
	} {
		base.ShowIndicator(indicator)
	}
}

func TestBase_ConfigureSkipsDisabled(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Hints.Enabled = true
	cfg.Hints.UI.FontSize = 11

	// Built directly. The hints overlay shares the manager's window and needs
	// no surface.
	hintOverlay, err := renderhints.NewOverlayWithWindow(cfg.Hints, zap.NewNop(), nil)
	if err != nil {
		t.Fatalf("NewOverlayWithWindow() error = %v", err)
	}

	base := manager.NewBase(nil)
	base.UseHintOverlay(hintOverlay)

	enabled := config.DefaultConfig()
	enabled.Hints.Enabled = true
	enabled.Hints.UI.FontSize = 33

	base.ConfigureComponents(enabled, testPointer)

	if got := hintOverlay.Config().UI.FontSize; got != 33 {
		t.Fatalf("hints overlay font size after an enabled reload = %d, want 33", got)
	}

	disabled := config.DefaultConfig()
	disabled.Hints.Enabled = false
	disabled.Hints.UI.FontSize = 44

	base.ConfigureComponents(disabled, testPointer)

	if got := hintOverlay.Config().UI.FontSize; got != 33 {
		t.Errorf("a disabled hints overlay was reconfigured: font size = %d, want 33", got)
	}
}

func TestBase_ConfigureNoComponents(t *testing.T) {
	t.Parallel()

	base := manager.NewBase(nil)

	base.ConfigureComponents(config.DefaultConfig(), testPointer)
	base.ConfigureComponents(nil, manager.PointerAppearance{})

	if got := base.GridOverlay(); got != nil {
		t.Errorf("GridOverlay() = %v, want nil: a notification registered a component", got)
	}

	if got := base.ModeIndicatorOverlay(); got != nil {
		t.Errorf(
			"ModeIndicatorOverlay() = %v, want nil: a notification registered a component",
			got,
		)
	}
}
