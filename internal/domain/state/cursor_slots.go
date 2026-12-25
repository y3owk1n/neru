package state

import (
	"image"
	"maps"
	"sync"

	"github.com/y3owk1n/neru/v2/internal/domain/event"
)

// DefaultCursorSlot is the slot used when none is named. It's an ordinary
// name, so `--slot default` equals no flag and status JSON has no empty key.
const DefaultCursorSlot = "default"

// CursorSlots stores cursor positions under names, so a nested macro's save
// doesn't clobber the outer sequence's.
type CursorSlots struct {
	mu    sync.RWMutex
	slots map[string]image.Point

	// events gets each save and restore, published under mu so subscribers see
	// them in apply order.
	events *event.Bus
}

// NewCursorSlots creates an empty slot store.
func NewCursorSlots() *CursorSlots {
	return &CursorSlots{slots: make(map[string]image.Point)}
}

// PublishTo sets the bus saves and restores are published on. Call it before
// the first save.
func (c *CursorSlots) PublishTo(bus *event.Bus) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.events = bus
}

// Save stores pos under name, replacing whatever that slot held.
func (c *CursorSlots) Save(name string, pos image.Point) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.slots == nil {
		c.slots = make(map[string]image.Point)
	}

	c.slots[name] = pos
	c.events.Publish(event.Event{Name: event.CursorSave, Slot: name, Point: pos})
}

// Take removes the named slot and reports what it held. Atomic, so two racing
// restores can't both consume it.
func (c *CursorSlots) Take(name string) (image.Point, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	pos, ok := c.slots[name]
	if !ok {
		return image.Point{}, false
	}

	delete(c.slots, name)
	c.events.Publish(event.Event{Name: event.CursorRestore, Slot: name})

	return pos, true
}

// Snapshot returns a copy of the occupied slots. Never nil, so it always
// encodes as a JSON object.
func (c *CursorSlots) Snapshot() map[string]image.Point {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.slots == nil {
		return make(map[string]image.Point)
	}

	return maps.Clone(c.slots)
}
