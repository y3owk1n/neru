// Package heldmotion drives the held key glide. Direction keys held on either
// key path feed one fixed rate loop that moves the cursor.
package heldmotion

import (
	"context"
	"image"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// TickInterval is the motion loop's period.
const TickInterval = 10 * time.Millisecond

// tapWindowScale is the tap window in units of one interval plus the easing. A
// diagonal key needs about 1.41 of those to move one step.
const tapWindowScale = 2

// MaxTickDelta caps the time a late tick may integrate, so a stalled
// scheduler stutters and doesn't jump.
const MaxTickDelta = 4 * TickInterval

type heldKey struct {
	group, key string
}

// heldEntry is one held key's direction and binding step, which sets the
// glide speed.
type heldEntry struct {
	dir  motion.Direction
	step float64
	// traveled is the distance moved along dir since the press.
	traveled float64
	// tapUntil ends the tap window. A key still short of a step after it was
	// blocked by an edge or its opposite key and gets no tap.
	tapUntil time.Time
}

// tap is the remaining travel for a key released before it moved a full step.
// A tap on a stepped binding always moves one step.
type tap struct {
	dir      motion.Direction
	distance float64
}

// Controller holds the held key set and runs its loop. mu is a leaf lock and
// callers may hold their own locks.
type Controller struct {
	ctx    context.Context //nolint:containedctx // bounds the loop to the daemon's lifetime
	system ports.SystemPort
	ramp   func() motion.Ramp
	logger *zap.Logger

	mu      sync.Mutex
	held    map[heldKey]heldEntry
	taps    []tap
	current motion.Ramp
	running bool
	loopID  uint64
}

// New wires a controller. ramp is read on every press, so a reload applies at
// the next key down. It runs inside Press under the caller's lock, so it must
// not block or call the mode handler. A nil logger becomes a no-op.
func New(
	ctx context.Context,
	system ports.SystemPort,
	ramp func() motion.Ramp,
	logger *zap.Logger,
) *Controller {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Controller{
		ctx:    ctx,
		system: system,
		ramp:   ramp,
		logger: logger.Named("heldmotion"),
		held:   map[heldKey]heldEntry{},
	}
}

// Group namespaces keys for one key path, so a path releases only what it
// pressed. Every method is nil safe.
type Group struct {
	c    *Controller
	name string
}

// Group returns the namespace for one key path.
func (c *Controller) Group(name string) *Group {
	if c == nil {
		return nil
	}

	return &Group{c: c, name: name}
}

// Press adds key to the held set, pointing in dir with a binding that steps
// stepPx per interval, and starts the loop when idle.
func (g *Group) Press(key string, dir motion.Direction, stepPx float64) {
	if g == nil {
		return
	}

	g.c.press(heldKey{group: g.name, key: key}, heldEntry{dir: dir, step: stepPx})
}

// Release drops key from the held set, reporting whether it was held.
func (g *Group) Release(key string) bool {
	if g == nil {
		return false
	}

	return g.c.release(heldKey{group: g.name, key: key})
}

// IsHeld reports whether key is in this group's held set.
func (g *Group) IsHeld(key string) bool {
	if g == nil {
		return false
	}

	g.c.mu.Lock()
	defer g.c.mu.Unlock()

	_, ok := g.c.held[heldKey{group: g.name, key: key}]

	return ok
}

// ReleaseAll drops every key this group holds.
func (g *Group) ReleaseAll() {
	if g == nil {
		return
	}

	g.c.mu.Lock()
	defer g.c.mu.Unlock()

	for key := range g.c.held {
		if key.group == g.name {
			delete(g.c.held, key)
		}
	}
}

func (c *Controller) press(key heldKey, entry heldEntry) {
	ramp := c.ramp()
	entry.tapUntil = time.Now().Add(tapWindowScale * (ramp.Interval + motion.Smoothing))

	c.mu.Lock()
	defer c.mu.Unlock()

	c.current = ramp
	c.held[key] = entry

	if c.running {
		return
	}

	c.running = true
	c.loopID++

	go c.run(c.loopID)
}

// release removes the key from the held set. If it was a tap that moved less
// than one step (the glide eases in), it queues the rest of that step.
func (c *Controller) release(key heldKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.held[key]
	delete(c.held, key)

	// After a failed loop the key is still held, but nothing would run the tap.
	if !ok || !c.running || entry.traveled >= entry.step || time.Now().After(entry.tapUntil) {
		return ok
	}

	c.taps = append(c.taps, tap{dir: entry.dir, distance: entry.step - entry.traveled})

	return true
}

// advance runs one tick and returns the position to post. Queued taps,
// stepping and travel counting happen in one lock hold, so a release can't
// queue distance already traveled. With nothing held or queued it marks the
// loop finished in the same hold. A racing press then joins this loop or
// starts a new one.
func (c *Controller) advance(
	integrator *motion.Integrator,
	elapsed time.Duration,
	scale float64,
) (image.Point, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.held) == 0 && len(c.taps) == 0 {
		c.running = false

		return image.Point{}, false
	}

	for _, owed := range c.taps {
		integrator.Nudge(owed.dir, owed.distance*scale)
	}

	c.taps = nil

	var step float64

	dirs := make([]motion.Direction, 0, len(c.held))
	for _, entry := range c.held {
		dirs = append(dirs, entry.dir)
		step = max(step, entry.step)
	}

	pos := integrator.Step(c.current.ParamsFor(step*scale), motion.Combine(dirs...), elapsed)

	// Credit each key along its heading, so one axis of a diagonal counts
	// only its share. Steps are apparent units, travel is pixels.
	movedX, movedY := integrator.Moved()
	for key, entry := range c.held {
		entry.traveled += max(0, movedX*entry.dir.X+movedY*entry.dir.Y) / scale
		c.held[key] = entry
	}

	return pos, true
}

// finish marks loop id stopped and drops the taps it never ran, unless a
// newer loop took over.
func (c *Controller) finish(id uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.loopID == id {
		c.running = false
		c.taps = nil
	}
}

func (c *Controller) run(id uint64) {
	defer c.finish(id)

	ctx := c.ctx

	// A glide still in flight would fight the loop for the cursor.
	if settler, ok := c.system.(ports.CursorSettler); ok {
		err := settler.SettleCursor(ctx)
		if err != nil {
			c.logger.Debug("Failed to settle cursor before motion", zap.Error(err))
		}
	}

	start, err := c.system.CursorPosition(ctx)
	if err != nil {
		c.logger.Warn("Held-key glide cannot read the cursor position", zap.Error(err))

		return
	}

	integrator := motion.NewIntegrator(start, c.screenUnion(ctx))
	scale := c.screenScale(ctx)

	ticker := time.NewTicker(TickInterval)
	defer ticker.Stop()

	last := time.Now()
	posted := start
	postFailed := false

	for {
		var now time.Time

		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}

		pos, ok := c.advance(integrator, min(now.Sub(last), MaxTickDelta), scale)
		if !ok {
			return
		}

		last = now

		if pos == posted {
			continue
		}

		err := c.post(ctx, pos)
		if err != nil {
			if !postFailed {
				c.logger.Warn("Held-key glide failed to move the cursor", zap.Error(err))
			}

			// Unsupported won't change on the next tick.
			if derrors.IsNotSupported(err) {
				return
			}

			postFailed = true

			continue
		}

		posted = pos
	}
}

// screenUnion spans every screen so a glide can cross monitors. Falls back to
// the active screen, then to no clamp.
func (c *Controller) screenUnion(ctx context.Context) image.Rectangle {
	var union image.Rectangle

	screens, err := c.system.Screens(ctx)
	if err == nil {
		for _, screen := range screens {
			union = union.Union(screen.Bounds)
		}
	}

	if union.Empty() {
		bounds, err := c.system.ScreenBounds(ctx)
		if err == nil {
			union = bounds
		}
	}

	return union
}

// screenScale is the pixels per apparent unit where the glide starts, so a
// step travels as far as on macOS. 1 when it can't be read. Read once per
// glide, off the caller's lock.
func (c *Controller) screenScale(ctx context.Context) float64 {
	scale, err := c.system.ScreenScale(ctx, image.Rectangle{})
	if err != nil {
		if !derrors.IsNotSupported(err) {
			c.logger.Debug("Failed to read screen scale", zap.Error(err))
		}

		return 1
	}

	if scale <= 0 {
		return 1
	}

	return scale
}

func (c *Controller) post(ctx context.Context, pos image.Point) error {
	if mover, ok := c.system.(ports.InstantCursorMover); ok {
		return mover.MoveCursorInstantly(ctx, pos)
	}

	return c.system.MoveCursorToPoint(ctx, pos, true)
}
