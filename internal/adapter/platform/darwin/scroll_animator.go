//go:build darwin

package darwin

/*
#include "accessibility.h"
*/
import "C"

import (
	"image"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// cgScrollSession posts each chunk at the cursor with the request's
// modifiers set on the event, so a plain scroll arriving mid-zoom finishes
// unmodified.
type cgScrollSession struct {
	// pos samples the cursor and post emits one chunk there. Injected so
	// tests can drive the schedule without cgo.
	pos       func() image.Point
	post      func(at image.Point, deltaX, deltaY int, modifiers action.Modifiers)
	modifiers action.Modifiers
}

// Granularity is one pixel. The animator splits whole pixels itself
// (scrollanim.NewWholePixels).
func (s cgScrollSession) Granularity() float64 { return 1 }

// Inject posts one chunk at the current cursor position.
func (s cgScrollSession) Inject(deltaX, deltaY float64) error {
	s.post(s.pos(), int(deltaX), int(deltaY), s.modifiers)

	return nil
}

// Close does nothing. Each event carries its own modifiers.
func (s cgScrollSession) Close() {}

// postScrollEvent posts one scroll chunk at point through CoreGraphics.
func postScrollEvent(at image.Point, deltaX, deltaY int, modifiers action.Modifiers) {
	cgPos := C.CGPoint{x: C.double(at.X), y: C.double(at.Y)}
	C.NeruScrollAtPoint(cgPos, C.int(deltaX), C.int(deltaY), modifiersToCGEventFlags(modifiers))
}

var scrollAnim = newScrollAnimator(CursorPosition, postScrollEvent)

func newScrollAnimator(
	pos func() image.Point,
	post func(at image.Point, deltaX, deltaY int, modifiers action.Modifiers),
) *scrollanim.Animator {
	return scrollanim.NewWholePixels(func(modifiers action.Modifiers) (scrollanim.Session, error) {
		return cgScrollSession{pos: pos, post: post, modifiers: modifiers}, nil
	})
}
