package manager

import (
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/modeindicator"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/stickyindicator"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/virtualpointer"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Components are the render components a manager draws through. A nil entry
// is disabled or has no surface. The manager keeps them and hands the set back
// for the few app layer callers that still use one directly. Goes away with
// the frame port (#1210, #1211).
type Components struct {
	Hints           *hints.Overlay
	Grid            *grid.Overlay
	RecursiveGrid   *recursivegrid.Overlay
	Bisect          *recursivegrid.Overlay
	ModeIndicator   *modeindicator.Overlay
	StickyModifiers *stickyindicator.Overlay
	VirtualPointer  *virtualpointer.Overlay
}

// ComponentSpec is what building the components needs from the backend: the
// surface they attach to, and whether there is one.
type ComponentSpec struct {
	// Config is the configuration the components are built from.
	Config *config.Config
	// Theme is the appearance the indicators resolve their colors against.
	Theme config.ThemeProvider
	// Logger may be nil.
	Logger *zap.Logger
	// Window is the native surface the mode overlays draw into. Indicators
	// have their own windows and ignore it.
	Window unsafe.Pointer
	// Headless means there is no surface, so nothing gets built.
	Headless bool
}

// BuildComponents constructs the render components from spec and keeps them.
// A failed constructor is logged and left nil, so only that mode loses its
// overlay. The virtual pointer is the exception. Its failure fails startup.
func (b *Base) BuildComponents(spec ComponentSpec) (Components, error) {
	// A backend with no display server is a typed nil, and Base sits at
	// offset zero, so the receiver can be nil.
	if b == nil {
		return Components{}, nil
	}

	logger := spec.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	cfg := spec.Config
	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	if spec.Headless {
		logger.Debug("Overlay is headless; building no render components")

		return Components{}, nil
	}

	built := Components{
		// Built even when the mode is disabled, so enabling it on reload
		// works without a restart.
		Grid:          grid.NewOverlayWithWindow(cfg.Grid, logger, spec.Window),
		RecursiveGrid: recursivegrid.NewOverlayWithWindow(cfg.RecursiveGrid, logger, spec.Window),
		// Bisect has separate config and transition state, so it gets a
		// second instance.
		Bisect: recursivegrid.NewOverlayWithWindow(cfg.Bisect.RenderConfig(), logger, spec.Window),
	}

	// Only hints skip building their overlay when disabled.
	if cfg.Hints.Enabled {
		hintOverlay, err := hints.NewOverlayWithWindow(cfg.Hints, logger, spec.Window)
		if err != nil {
			logger.Warn("Failed to build the hints overlay; hints will not draw", zap.Error(err))
		} else {
			built.Hints = hintOverlay
		}
	}

	modeIndicator, err := modeindicator.NewOverlay(
		cfg.ModeIndicator,
		cfg.CustomModeIndicators(),
		spec.Theme,
		logger,
	)
	if err != nil {
		logger.Warn("Failed to build the mode indicator overlay", zap.Error(err))
	} else {
		built.ModeIndicator = modeIndicator
	}

	sticky, err := stickyindicator.NewOverlay(cfg.StickyModifiers.UI, spec.Theme, logger)
	if err != nil {
		logger.Warn("Failed to build the sticky modifiers indicator overlay", zap.Error(err))
	} else {
		built.StickyModifiers = sticky
	}

	pointer, err := virtualpointer.NewOverlay(cfg.VirtualPointer, spec.Theme, logger)
	if err != nil {
		// Keep the partial set so Destroy releases the indicators' native
		// windows. The caller gets nothing, since it can't draw with it.
		b.useComponents(built)

		return Components{}, derrors.Wrap(
			err,
			derrors.CodeOverlayFailed,
			"failed to create virtual pointer overlay",
		)
	}

	built.VirtualPointer = pointer

	b.useComponents(built)

	return built, nil
}

// useComponents stores the built set. Base can't call into the type embedding
// it, so a backend that adds behavior to a setter (darwin's screen share
// visibility) applies it in its own BuildComponents.
func (b *Base) useComponents(built Components) {
	b.UseHintOverlay(built.Hints)
	b.UseGridOverlay(built.Grid)
	b.UseRecursiveGridOverlay(built.RecursiveGrid)
	b.UseBisectOverlay(built.Bisect)
	b.UseModeIndicatorOverlay(built.ModeIndicator)
	b.UseStickyModifiersOverlay(built.StickyModifiers)
	b.UseVirtualPointerOverlay(built.VirtualPointer)
}

// ConfigureComponents hands a new config to the render components, which
// rebuild their native caches on the next draw. pointer arrives resolved:
// themed, with family, char and size settled. Disabled overlays are skipped.
func (b *Base) ConfigureComponents(cfg *config.Config, pointer PointerAppearance) {
	// Called directly through the contract, so guard the nil receiver here.
	if b == nil || cfg == nil {
		return
	}

	// Swap in the settled pointer values so defaulting stays in the style
	// resolver (#1305, #1337).
	pointerCfg := cfg.VirtualPointer
	pointerCfg.UI.FontFamily = pointer.FontFamily
	pointerCfg.UI.Char = pointer.Char
	pointerCfg.UI.FontSize = pointer.FontSize

	if overlay := b.hintOverlay; overlay != nil && cfg.Hints.Enabled {
		overlay.SetConfig(cfg.Hints)
	}

	if overlay := b.gridOverlay; overlay != nil && cfg.Grid.Enabled {
		overlay.SetConfig(cfg.Grid)
		overlay.SetVirtualPointerConfig(pointerCfg.UI, pointer.FillColor)
	}

	if overlay := b.recursiveGridOverlay; overlay != nil && cfg.RecursiveGrid.Enabled {
		overlay.SetConfig(cfg.RecursiveGrid)
		overlay.SetVirtualPointerConfig(pointerCfg.UI, pointer.FillColor)
	}

	if overlay := b.bisectOverlay; overlay != nil && cfg.Bisect.Enabled {
		overlay.SetConfig(cfg.Bisect.RenderConfig())
		overlay.SetVirtualPointerConfig(pointerCfg.UI, pointer.FillColor)
	}

	if overlay := b.modeIndicatorOverlay; overlay != nil {
		overlay.SetConfig(cfg.ModeIndicator, cfg.CustomModeIndicators())
	}

	if overlay := b.stickyModifiersOverlay; overlay != nil {
		overlay.SetConfig(cfg.StickyModifiers.UI)
	}

	if overlay := b.virtualPointerOverlay; overlay != nil {
		overlay.SetConfig(pointerCfg)
	}
}
