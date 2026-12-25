//go:build linux

package inject

import (
	"sync"
	"time"

	linuxplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// libeiFrameMs is the gap between the bursts of a long libei scroll, the
// default smooth scroll frame (180 ms over 20 steps).
const libeiFrameMs = 9

// pacedScroll is one unanimated scroll in the libei queue.
type pacedScroll struct {
	deltaX, deltaY int
	modifiers      action.Modifiers
}

// pacedScroller runs unanimated libei scrolls one at a time, in order. A long
// one takes about 180 ms, and a scroll sent meanwhile waits its turn.
type pacedScroller struct {
	// run sends one scroll and returns when it has gone out.
	run func(pacedScroll)

	mu      sync.Mutex
	queue   []pacedScroll
	running bool
}

// busy reports whether a scroll is going out or waiting.
func (p *pacedScroller) busy() bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.running
}

// add queues scroll. One going the same way as the scroll waiting before it,
// with the same modifiers, joins it, so a held key builds no backlog.
func (p *pacedScroller) add(scroll pacedScroll) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if last := len(p.queue) - 1; last >= 0 && sameHeading(p.queue[last], scroll) {
		p.queue[last].deltaX += scroll.deltaX
		p.queue[last].deltaY += scroll.deltaY

		return
	}

	p.queue = append(p.queue, scroll)

	if !p.running {
		p.running = true

		go p.drain()
	}
}

func (p *pacedScroller) drain() {
	for {
		p.mu.Lock()

		if len(p.queue) == 0 {
			p.running = false
			p.mu.Unlock()

			return
		}

		next := p.queue[0]
		p.queue = p.queue[1:]
		p.mu.Unlock()

		p.run(next)
	}
}

func sameHeading(left, right pacedScroll) bool {
	return left.modifiers == right.modifiers &&
		sign(left.deltaX) == sign(right.deltaX) &&
		sign(left.deltaY) == sign(right.deltaY)
}

func sign(value int) int {
	switch {
	case value > 0:
		return 1
	case value < 0:
		return -1
	default:
		return 0
	}
}

// libeiScrolls runs every unanimated scroll while a long libei scroll is
// queued or going out.
var libeiScrolls = &pacedScroller{run: sendPacedScroll}

// sendPacedScroll sends a long libei scroll a burst per frame, at smooth
// scroll's pace, so the compositor keeps up. A short one goes out at once.
// Errors are dropped, since the caller checked the backend before queueing.
func sendPacedScroll(scroll pacedScroll) {
	frames := linuxplatform.LibeiScrollFrames(
		float64(max(abs(scroll.deltaX), abs(scroll.deltaY))),
	)
	if frames == 0 {
		_ = scrollAtCursorNow(scroll.deltaX, scroll.deltaY, scroll.modifiers)

		return
	}

	session, err := newWaylandScrollSession(scroll.modifiers)
	if err != nil {
		return
	}
	defer session.Close()

	stepX := float64(scroll.deltaX) / float64(frames)
	stepY := float64(scroll.deltaY) / float64(frames)

	for frame := range frames {
		// The last frame takes the remainder.
		frameX, frameY := stepX, stepY
		if frame == frames-1 {
			frameX = float64(scroll.deltaX) - stepX*float64(frames-1)
			frameY = float64(scroll.deltaY) - stepY*float64(frames-1)
		}

		if session.Inject(frameX, frameY) != nil {
			return
		}

		if frame < frames-1 {
			time.Sleep(libeiFrameMs * time.Millisecond)
		}
	}
}
