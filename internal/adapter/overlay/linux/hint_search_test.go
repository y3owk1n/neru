//go:build linux && cgo

package linux

import (
	"image"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/config"
)

// recordingManager builds a Manager over a live recording surface, X11 style.
// Both backends share every drawing method, so the choice doesn't change what's
// painted.
func recordingManager() (*Manager, *recordingSurface) {
	surface := &recordingSurface{scale: 1}
	overlay := &x11Overlay{}
	overlay.srf = surface

	return &Manager{backend: linuxOverlayBackendX11, x11: overlay}, surface
}

// fixedTheme is a ThemeProvider that always reports the same mode.
type fixedTheme bool

func (t fixedTheme) IsDarkMode() bool { return bool(t) }

// searchStyle resolves a hint search style like the overlay's StyleResolver, so
// these tests read back the colors a theme picks.
func searchStyle(dark bool) hints.SearchInputStyle {
	cfg := config.DefaultConfig()
	cfg.Hints.SearchInputUI.BackgroundColor = config.Color{Light: "#112233", Dark: "#445566"}
	cfg.Hints.SearchInputUI.TextColor = config.Color{Light: "#010203", Dark: "#040506"}
	cfg.Hints.SearchInputUI.BorderColor = config.Color{Light: "#0A0B0C", Dark: "#0D0E0F"}

	return hints.BuildSearchInputStyle(cfg.Hints, fixedTheme(dark))
}

func TestLinuxOverlayManager_SearchScreen(t *testing.T) {
	t.Parallel()

	manager, surface := recordingManager()
	manager.SetActiveScreen(image.Rect(1920, 0, 3840, 1080))

	err := manager.DrawHintSearchInput(
		"sav", 3,
		hints.NewSearchInputFrame(image.Pt(10, 20), 300),
		searchStyle(false),
	)
	if err != nil {
		t.Fatalf("DrawHintSearchInput() error = %v", err)
	}

	if len(surface.rects) != 1 {
		t.Fatalf("painted %d shapes, want exactly the badge", len(surface.rects))
	}

	painted := surface.rects[0]
	if painted.bounds.Min != image.Pt(1930, 20) {
		t.Errorf(
			"badge origin = %v, want %v: the frame is screen-local and belongs on the active monitor",
			painted.bounds.Min,
			image.Pt(1930, 20),
		)
	}

	if painted.bounds.Dx() != 300 {
		t.Errorf("badge width = %d, want the configured 300", painted.bounds.Dx())
	}

	if !painted.rounded {
		t.Error("the badge was drawn with the sharp-cornered primitive, " +
			"so its configured radius reaches nothing")
	}

	// This backend resolves no theme, so the colors come from the resolved Style.
	if painted.fill != 0xFF112233 {
		t.Errorf("badge fill = %#08x, want the light background the style carries", painted.fill)
	}

	if painted.border != 0xFF0A0B0C {
		t.Errorf("badge border = %#08x, want the light border the style carries", painted.border)
	}

	if !surface.paintedText("/ sav  3") {
		t.Errorf("painted %v, want the query and its match count", surface.paintedStrings())
	}

	if surface.clears != 0 {
		t.Error("the badge cleared the surface; it is painted over the hints, not instead of them")
	}

	if surface.flushes == 0 {
		t.Error("the badge was never flushed, so it reaches the display on somebody else's tick")
	}
}

func TestLinuxOverlayManager_HideSearch(t *testing.T) {
	t.Parallel()

	t.Run("with hints on the surface", func(t *testing.T) {
		t.Parallel()

		manager, surface := recordingManager()

		drawErr := manager.DrawHintsWithStyle(
			[]*hints.Hint{hints.NewHint("aa", image.Pt(100, 100), image.Pt(20, 10), "")},
			hints.StyleMode{},
		)
		if drawErr != nil {
			t.Fatalf("DrawHintsWithStyle() error = %v", drawErr)
		}

		searchErr := manager.DrawHintSearchInput(
			"sav", 3,
			hints.NewSearchInputFrame(image.Pt(10, 20), 300),
			searchStyle(false),
		)
		if searchErr != nil {
			t.Fatalf("DrawHintSearchInput() error = %v", searchErr)
		}

		before := surface.clears
		surface.texts = nil

		manager.HideHintSearchInput()

		if surface.clears == before {
			t.Error("hiding the badge left it on the surface; the hints were never repainted")
		}

		if surface.paintedText("/ sav  3") {
			t.Error("the repaint put the badge back on the surface")
		}

		if !surface.paintedText("aa") {
			t.Error("the repaint dropped the hint label the badge was painted over")
		}
	})

	t.Run("with nothing under it", func(t *testing.T) {
		t.Parallel()

		manager, surface := recordingManager()

		searchErr := manager.DrawHintSearchInput(
			"sav", 3,
			hints.NewSearchInputFrame(image.Pt(10, 20), 300),
			searchStyle(false),
		)
		if searchErr != nil {
			t.Fatalf("DrawHintSearchInput() error = %v", searchErr)
		}

		painted := surface.rects[0].bounds

		manager.HideHintSearchInput()

		if len(surface.clearedRects) != 1 || surface.clearedRects[0] != painted {
			t.Errorf("erased %v, want exactly the badge rectangle %v",
				surface.clearedRects, painted)
		}
	})

	t.Run("with no badge drawn", func(t *testing.T) {
		t.Parallel()

		manager, surface := recordingManager()

		manager.HideHintSearchInput()

		if len(surface.clearedRects) != 0 || surface.clears != 0 {
			t.Error("hiding a badge that was never drawn touched the surface")
		}
	})
}

// silentSurface is a live overlaySurface that records nothing. recordingSurface
// would need a lock for the race test, and that lock would hide the race.
type silentSurface struct{}

func (s *silentSurface) alive() bool                      { return true }
func (s *silentSurface) surfaceScale() float64            { return 1 }
func (s *silentSurface) ensureBuffers()                   {}
func (s *silentSurface) beginFrame() bool                 { return true }
func (s *silentSurface) surfaceClear()                    {}
func (s *silentSurface) clearFrame()                      {}
func (s *silentSurface) surfaceClearRect(image.Rectangle) {}
func (s *silentSurface) surfaceFlush()                    {}
func (s *silentSurface) surfaceHide()                     {}
func (s *silentSurface) showIndicator()                   {}
func (s *silentSurface) finishIndicator()                 {}
func (s *silentSurface) syncBeforeAnimation()             {}

func (s *silentSurface) rectPrim(image.Rectangle, uint32, uint32, float64) {}

func (s *silentSurface) roundedRectPrim(image.Rectangle, float64, uint32, uint32, float64) {}

func (s *silentSurface) mouseActionPrim(badge.MouseActionFrame) {}

func (s *silentSurface) hintBadgePrim(
	image.Rectangle, float64, int, badge.HintArrow, uint32, uint32, float64,
) {
}

func (s *silentSurface) textPrim(_, _, _ string, _, _, _ float64, _, _ uint32, _ bool) {}

func (s *silentSurface) badgePrim(int, image.Point, badgeLook) badgeOutcome {
	return badgeShown
}

func (s *silentSurface) hideBadgePrim(int) {}

// Run `go test -race ./internal/adapter/overlay/linux/` on Linux.
func TestLinuxOverlayManager_SearchRace(t *testing.T) {
	t.Parallel()

	overlay := &x11Overlay{}
	overlay.srf = &silentSurface{}
	manager := &Manager{backend: linuxOverlayBackendX11, x11: overlay}

	drawn := []*hints.Hint{hints.NewHint("aa", image.Pt(100, 100), image.Pt(20, 10), "")}
	frame := hints.NewSearchInputFrame(image.Pt(10, 20), 300)
	style := searchStyle(false)

	// At 200 rounds an unlocked write usually escaped the detector.
	const rounds = 5000

	var (
		group    sync.WaitGroup
		refusals atomic.Int64
	)

	group.Add(2)

	go func() {
		defer group.Done()

		for range rounds {
			if manager.DrawHintsWithStyle(drawn, hints.StyleMode{}) != nil {
				refusals.Add(1)
			}
		}
	}()

	go func() {
		defer group.Done()

		for range rounds {
			if manager.DrawHintSearchInput("sav", 3, frame, style) != nil {
				refusals.Add(1)
			}

			manager.HideHintSearchInput()
		}
	}()

	group.Wait()

	if got := refusals.Load(); got != 0 {
		t.Errorf("%d of %d draws were refused against a live surface", got, rounds*2)
	}

	// Both loops end on a call that forgets the badge, so nothing should be
	// recorded on screen. A non-empty rectangle means a write escaped the lock.
	manager.renderMu.Lock()
	defer manager.renderMu.Unlock()

	if !manager.searchBadgeRect.Empty() {
		t.Errorf("searchBadgeRect = %v after every badge was hidden, want the empty rectangle",
			manager.searchBadgeRect)
	}
}

func TestLinuxOverlayManager_SearchTheme(t *testing.T) {
	t.Parallel()

	manager, surface := recordingManager()

	err := manager.DrawHintSearchInput(
		"s", 1,
		hints.NewSearchInputFrame(image.Pt(0, 0), 100),
		searchStyle(true),
	)
	if err != nil {
		t.Fatalf("DrawHintSearchInput() error = %v", err)
	}

	if len(surface.rects) != 1 {
		t.Fatalf("painted %d shapes, want exactly the badge", len(surface.rects))
	}

	if got := surface.rects[0].fill; got != 0xFF445566 {
		t.Errorf("badge fill = %#08x, want the dark background the style carries", got)
	}

	if got := surface.rects[0].border; got != 0xFF0D0E0F {
		t.Errorf("badge border = %#08x, want the dark border the style carries", got)
	}
}
