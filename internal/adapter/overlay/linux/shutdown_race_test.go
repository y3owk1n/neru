//go:build linux

package linux

import (
	"image"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/manager"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/grid"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/hints"
	"github.com/y3owk1n/neru/v2/internal/adapter/overlay/render/recursivegrid"
	"github.com/y3owk1n/neru/v2/internal/domain"
	domainGrid "github.com/y3owk1n/neru/v2/internal/domain/grid"
)

const (
	// concurrentDestroyRounds is how many fresh Managers each case races. A race
	// only reports when the goroutines overlap, so one round isn't enough.
	concurrentDestroyRounds = 200

	raceScreenWidth  = 800
	raceScreenHeight = 600
	raceGridSide     = 2

	racePointerFontSize = 20
)

// attachedBackend builds a Manager with one backend attached. The overlay is a
// zero value. Backend methods return early on a nil native handle, so no
// display server is needed.
type attachedBackend struct {
	name   string
	attach func() *Manager
}

func attachedBackends() []attachedBackend {
	return []attachedBackend{
		{
			name: "x11",
			attach: func() *Manager {
				return &Manager{backend: linuxOverlayBackendX11, x11: &x11Overlay{}}
			},
		},
		{
			name: "wlroots",
			attach: func() *Manager {
				return &Manager{
					backend: linuxOverlayBackendWaylandWlroots,
					wlroots: &wlrootsOverlay{},
				}
			},
		},
	}
}

// cancelingCall is one exported Manager entry point that stops a running
// animation before taking renderMu, named so a failure says which one raced.
type cancelingCall struct {
	name string
	call func(*Manager)
}

func cancelingCalls() []cancelingCall {
	return []cancelingCall{
		{name: "Hide", call: func(mgr *Manager) { mgr.Hide() }},
		{name: "Clear", call: func(mgr *Manager) { mgr.Clear() }},
		{
			name: "DrawHintsWithStyle",
			call: func(mgr *Manager) {
				_ = mgr.DrawHintsWithStyle(nil, hints.StyleMode{})
			},
		},
		{
			name: "DrawRecursiveGrid",
			call: func(mgr *Manager) {
				dims := domain.GridDimensions{Rows: raceGridSide, Cols: raceGridSide}
				_ = mgr.DrawRecursiveGrid(
					image.Rect(0, 0, raceScreenWidth, raceScreenHeight),
					0,
					"ab", dims,
					"cd", dims,
					recursivegrid.Style{},
					recursivegrid.VirtualPointerState{},
				)
			},
		},
		{
			name: "DrawBisect",
			call: func(mgr *Manager) {
				_ = mgr.DrawBisect(
					image.Rect(0, 0, raceScreenWidth, raceScreenHeight),
					0, "yubn",
					recursivegrid.Style{},
					recursivegrid.VirtualPointerState{},
				)
			},
		},
		{
			name: "DrawMonitorSelect",
			call: func(mgr *Manager) {
				_ = mgr.DrawMonitorSelect(nil, manager.MonitorSelectStyle{})
			},
		},
		{
			name: "ShowSubgrid",
			call: func(mgr *Manager) {
				mgr.ShowSubgrid(firstGridCell(), grid.Style{}, recursivegrid.VirtualPointerState{})
			},
		},
	}
}

// firstGridCell is one cell of a grid the size of this package's fake screen,
// for opening a subgrid. It lives here because this file builds with and
// without cgo.
func firstGridCell() *domainGrid.Cell {
	return domainGrid.NewGrid(
		"ab",
		image.Rect(0, 0, raceScreenWidth, raceScreenHeight),
		zap.NewNop(),
	).AllCells()[0]
}

// gridPointerCalls are the two entry points for grid mode's pointer (#1463).
// They cancel no animation, so they get a separate table. Each must read the
// backend pointer and dispatch inside renderMu (ADR 0010).
func gridPointerCalls() []cancelingCall {
	return []cancelingCall{
		{
			name: "DrawGridPointer",
			call: func(mgr *Manager) {
				mgr.DrawGridPointer(
					manager.ModeGrid,
					image.Pt(raceScreenWidth/2, raceScreenHeight/2),
					manager.PointerAppearance{
						FillColor:  "#123456",
						FontFamily: "Test Sans",
						Char:       "✛",
						FontSize:   racePointerFontSize,
					},
				)
			},
		},
		{
			name: "HideGridPointer",
			call: func(mgr *Manager) { mgr.HideGridPointer(manager.ModeGrid) },
		},
	}
}

// Run with -race. Without it only the rare nil dereference fails. See
// Manager.cancelBackendAnimation.
func TestManager_DestroyCancelRace(t *testing.T) {
	t.Parallel()

	for _, backend := range attachedBackends() {
		for _, entry := range append(cancelingCalls(), gridPointerCalls()...) {
			t.Run(backend.name+"/"+entry.name, func(t *testing.T) {
				t.Parallel()

				for range concurrentDestroyRounds {
					mgr := backend.attach()

					raceAgainstDestroy(mgr, entry.call)

					if !mgr.Headless() {
						t.Fatalf(
							"%s left a backend attached after Destroy returned; "+
								"the overlay would go on drawing into a torn-down surface",
							entry.name,
						)
					}
				}
			})
		}
	}
}

// raceAgainstDestroy releases one Manager call and Destroy together on two
// goroutines and returns once both have finished.
func raceAgainstDestroy(mgr *Manager, call func(*Manager)) {
	var released sync.WaitGroup

	released.Add(1)

	var finished sync.WaitGroup

	finished.Go(func() {
		released.Wait()
		call(mgr)
	})

	finished.Go(func() {
		released.Wait()
		mgr.Destroy()
	})

	released.Done()
	finished.Wait()
}
