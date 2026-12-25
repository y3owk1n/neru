//go:build linux && cgo

package linux

import (
	"image"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/badge"
	gridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	hintscomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	recursivegridcomponent "github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// closedSurface is an overlaySurface whose native handle is gone. alive returns
// false and each primitive fails the test. Destroy leaves a backend in this state.
type closedSurface struct{ t *testing.T }

func (s *closedSurface) alive() bool { return false }

func (s *closedSurface) touched(primitive string) {
	s.t.Helper()
	s.t.Errorf(
		"a delegate called %s on a backend whose native handle is closed; "+
			"that is a nil dereference inside cgo, not a no-op",
		primitive,
	)
}

func (s *closedSurface) surfaceScale() float64 { s.touched("surfaceScale"); return 1 }
func (s *closedSurface) ensureBuffers()        { s.touched("ensureBuffers") }
func (s *closedSurface) beginFrame() bool      { s.touched("beginFrame"); return false }
func (s *closedSurface) surfaceClear()         { s.touched("surfaceClear") }
func (s *closedSurface) clearFrame()           { s.touched("clearFrame") }
func (s *closedSurface) surfaceFlush()         { s.touched("surfaceFlush") }
func (s *closedSurface) surfaceHide()          { s.touched("surfaceHide") }
func (s *closedSurface) showIndicator()        { s.touched("showIndicator") }
func (s *closedSurface) finishIndicator()      { s.touched("finishIndicator") }
func (s *closedSurface) syncBeforeAnimation()  { s.touched("syncBeforeAnimation") }

func (s *closedSurface) surfaceClearRect(image.Rectangle) { s.touched("surfaceClearRect") }

func (s *closedSurface) rectPrim(image.Rectangle, uint32, uint32, float64) {
	s.touched("rectPrim")
}

func (s *closedSurface) roundedRectPrim(image.Rectangle, float64, uint32, uint32, float64) {
	s.touched("roundedRectPrim")
}

func (s *closedSurface) mouseActionPrim(badge.MouseActionFrame) { s.touched("mouseActionPrim") }

func (s *closedSurface) hintBadgePrim(
	image.Rectangle, float64, int, badge.HintArrow, uint32, uint32, float64,
) {
	s.touched("hintBadgePrim")
}

func (s *closedSurface) textPrim(_, _, _ string, _, _, _ float64, _, _ uint32, _ bool) {
	s.touched("textPrim")
}

func (s *closedSurface) badgePrim(int, image.Point, badgeLook) badgeOutcome {
	s.touched("badgePrim")

	return badgeNotShown
}

func (s *closedSurface) hideBadgePrim(int) { s.touched("hideBadgePrim") }

// movedDelegate is one of the eighteen methods both backends share, called with
// arguments that would draw. A delegate can't pass by returning early on empty
// input.
type movedDelegate struct {
	name string
	call func(*sharedOverlay)
}

// drawMonitorSelectName exists because two other test files name the same
// method and goconst counts the literal.
const drawMonitorSelectName = "DrawMonitorSelect"

func movedDelegates() []movedDelegate {
	bounds := image.Rect(0, 0, 800, 600)
	dims := domain.GridDimensions{Rows: 2, Cols: 2}
	cell := domainGrid.NewGrid("abc", bounds, zap.NewNop()).AllCells()[0]

	return []movedDelegate{
		{"Hide", func(o *sharedOverlay) { o.Hide() }},
		{"Clear", func(o *sharedOverlay) { o.Clear() }},
		{"UpdateGridMatches", func(o *sharedOverlay) { o.UpdateGridMatches("ab") }},
		{
			"ShowSubgrid",
			func(o *sharedOverlay) { o.ShowSubgrid(cell, gridcomponent.Style{}, noGridPointer) },
		},
		{"SetHideUnmatched", func(o *sharedOverlay) { o.SetHideUnmatched(true) }},
		{"DrawGrid", func(o *sharedOverlay) {
			o.DrawGrid(domainGrid.NewGrid("abc", bounds, zap.NewNop()), "a", gridcomponent.Style{})
		}},
		{"DrawRecursiveGridWithSubKeyPreview", func(o *sharedOverlay) {
			o.DrawRecursiveGridWithSubKeyPreview(
				bounds, 0, "ab", dims, "cd", dims,
				recursivegridcomponent.Style{},
				recursivegridcomponent.VirtualPointerState{},
				false, 50,
			)
		}},
		{"DrawBadge", func(o *sharedOverlay) {
			o.DrawBadge(0, 10, 10, "HINTS", overlayColors{}, overlayBadgeStyle{fontSize: 14})
		}},
		{"HideBadge", func(o *sharedOverlay) { o.HideBadge(0) }},
		{"Flush", func(o *sharedOverlay) { o.Flush() }},
		{drawMonitorSelectName, func(o *sharedOverlay) {
			o.DrawMonitorSelect(
				[]manager.MonitorSelectTarget{{Label: "A", Bounds: bounds}},
				manager.MonitorSelectStyle{},
			)
		}},
		{"DrawHints", func(o *sharedOverlay) {
			o.DrawHints(
				[]*hintscomponent.Hint{
					hintscomponent.NewHint("aa", image.Pt(10, 10), image.Pt(20, 10), ""),
				},
				hintscomponent.StyleMode{},
				badge.HintOnTarget,
			)
		}},
		{"DrawMouseActionIndicator", func(o *sharedOverlay) {
			o.DrawMouseActionIndicator(image.Pt(10, 10), ports.MouseActionIndicatorStyle{})
		}},
		{"DrawHintSearchInput", func(o *sharedOverlay) {
			o.DrawHintSearchInput(
				"/ sav  3",
				hintscomponent.NewSearchInputFrame(image.Pt(10, 20), 300),
				hintscomponent.SearchInputStyle{},
			)
		}},
		{"HideHintSearchInput", func(o *sharedOverlay) {
			o.HideHintSearchInput(image.Rect(10, 20, 310, 60))
		}},
		{
			"setActiveScreen",
			func(o *sharedOverlay) { o.setActiveScreen(image.Rect(1920, 0, 3840, 1080)) },
		},
		{"SetGridPointer", func(o *sharedOverlay) {
			o.SetGridPointer(recursivegridcomponent.VirtualPointerState{
				Visible: true, Position: image.Pt(40, 60), Size: 12, Char: "●",
			})
		}},
		{"forgetGridPointer", func(o *sharedOverlay) { o.forgetGridPointer() }},
	}
}

// A torn down or never wired backend must return without calling C (ADR 0010).
func TestSharedOverlay_MovedNoHandle(t *testing.T) {
	t.Parallel()

	states := map[string]func(*testing.T) *sharedOverlay{
		"no surface wired": func(*testing.T) *sharedOverlay {
			return &sharedOverlay{}
		},
		"handle closed": func(t *testing.T) *sharedOverlay {
			t.Helper()

			return &sharedOverlay{srf: &closedSurface{t: t}}
		},
		"x11 handle closed": func(*testing.T) *sharedOverlay {
			overlay := &x11Overlay{}
			overlay.srf = overlay

			return &overlay.sharedOverlay
		},
		"wlroots handle closed": func(*testing.T) *sharedOverlay {
			overlay := &wlrootsOverlay{}
			overlay.srf = overlay

			return &overlay.sharedOverlay
		},
	}

	for stateName, newState := range states {
		t.Run(stateName, func(t *testing.T) {
			t.Parallel()

			for _, delegate := range movedDelegates() {
				t.Run(delegate.name, func(t *testing.T) {
					t.Parallel()

					defer func() {
						if recovered := recover(); recovered != nil {
							t.Fatalf("%s panicked with no live handle: %v",
								delegate.name, recovered)
						}
					}()

					delegate.call(newState(t))
				})
			}
		})
	}
}

// Promoted delegates can't check a nil receiver, so manager.go nil-checks the
// backend at each dispatch site (ADR 0010).
func TestBackends_NilReceiver(t *testing.T) {
	t.Parallel()

	tests := map[string]func(){
		"x11 Show":        func() { var overlay *x11Overlay; overlay.Show() },
		"wlroots Destroy": func() { var overlay *wlrootsOverlay; overlay.Destroy() },
		"x11 Healthy":     func() { var overlay *x11Overlay; _ = overlay.Healthy() },
	}

	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recovered := recover(); recovered != nil {
					t.Errorf("calling %s on a nil backend panicked: %v", name, recovered)
				}
			}()

			call()
		})
	}
}

func TestSharedOverlay_StateOnlyNoHandle(t *testing.T) {
	t.Parallel()

	overlay := &sharedOverlay{srf: &closedSurface{t: t}}

	overlay.SetHideUnmatched(true)
	overlay.setActiveScreen(image.Rect(1920, 0, 3840, 1080))

	if !overlay.hideUnmatched {
		t.Error("SetHideUnmatched did not record; it guards a surface it never touches")
	}

	if want := image.Pt(1920, 0); overlay.originOffset != want {
		t.Errorf("originOffset = %v, want %v", overlay.originOffset, want)
	}
}
