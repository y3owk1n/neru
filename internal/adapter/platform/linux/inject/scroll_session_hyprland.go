//go:build linux

package inject

import (
	"math"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// hyprlandScrollSession injects an animated modified scroll on Hyprland as
// uinput notches, with the modifier held on the virtual keyboard. Hyprland
// drops virtual pointer scrolls while a virtual keyboard modifier is down
// (#1474). Granularity is one notch.
type hyprlandScrollSession struct {
	pressed action.Modifiers
	restore func()
}

// newHyprlandScrollSession presses the modifiers and holds them for the whole
// animation.
func newHyprlandScrollSession(modifiers action.Modifiers) (scrollanim.Session, error) {
	err := waylandScrollBackendAvailable()
	if err != nil {
		return nil, err
	}

	restore := liftPhysicalModifiers()

	pressed, err := pressWaylandModifiers(modifiers)
	if err != nil {
		restore()

		return nil, err
	}

	waitForWaylandModifierPress()

	return &hyprlandScrollSession{pressed: pressed, restore: restore}, nil
}

func (s *hyprlandScrollSession) Granularity() float64 { return scrollPixelsPerNotch }

func (s *hyprlandScrollSession) Inject(deltaX, deltaY float64) error {
	err := s.notchAxis(uinputScrollAxisVertical, deltaY)
	if err != nil {
		return err
	}

	return s.notchAxis(uinputScrollAxisHorizontal, deltaX)
}

// Close releases only what this session pressed.
func (s *hyprlandScrollSession) Close() {
	defer s.restore()

	if s.pressed == 0 {
		return
	}

	waitForScrollDelivery()

	_ = releaseWaylandModifiers(s.pressed)
}

// notchAxis emits one chunk as wheel notches. Chunks are whole notches, so
// rounding only absorbs float error.
func (s *hyprlandScrollSession) notchAxis(axis int, delta float64) error {
	notches := int(math.Round(math.Abs(delta) / scrollPixelsPerNotch))
	if notches == 0 {
		return nil
	}

	value := 1
	if delta < 0 {
		value = -1
	}

	batch := make([]int, notches)
	for i := range batch {
		batch[i] = value
	}

	return uinputScrollBatch(axis, batch)
}
