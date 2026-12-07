package event

import (
	"sync"

	"go.uber.org/zap"
)

// Bus hands each published event to every subscriber, in the same order for
// all of them.
//
// Publish never blocks. The mode handler publishes under its lock, and the
// macOS app watcher publishes from the main queue. A subscriber with a full
// buffer misses the event, and the next one it gets counts the misses.
//
// mu is a leaf. It's held only across non-blocking channel ops, never across a
// call out of this package, logging included.
type Bus struct {
	logger *zap.Logger

	mu   sync.Mutex
	seq  uint64
	subs map[*subscription]struct{}
}

type subscription struct {
	events  chan Event
	dropped uint64
	// names are the events offered. Nil offers all of them.
	names map[Name]bool
}

// NewBus returns a bus with no subscribers. A nil logger logs nothing.
func NewBus(logger *zap.Logger) *Bus {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Bus{logger: logger.Named("events"), subs: make(map[*subscription]struct{})}
}

// Publish numbers the event and offers it to every subscriber. A nil bus
// publishes nothing.
func (b *Bus) Publish(evt Event) {
	if b == nil {
		return
	}

	b.offer(&evt)

	// Checked first, so a daemon not logging at debug builds no fields.
	if ce := b.logger.Check(zap.DebugLevel, "Event published"); ce != nil {
		ce.Write(
			zap.Uint64("seq", evt.Seq),
			zap.String("event", string(evt.Name)),
			zap.String("mode", evt.Mode),
			zap.String("reason", string(evt.Reason)),
			zap.String("action", evt.Action),
			zap.String("bundle_id", evt.BundleID),
			zap.Bool("ok", evt.OK),
			zap.Bool("on", evt.On),
			zap.String("slot", evt.Slot),
			zap.Int("x", evt.Point.X),
			zap.Int("y", evt.Point.Y),
			zap.String("modifiers", evt.Modifiers),
			zap.String("monitor", evt.Monitor))
	}
}

// Seq returns the number of the last event published, zero before the first.
// Every event at or below it has been offered to subscribers.
func (b *Bus) Seq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.seq
}

// Subscribe returns a channel of every event published from now on, buffering
// up to buffer of them, and a func that ends the subscription and closes the
// channel. A nil bus returns a closed channel.
func (b *Bus) Subscribe(buffer int) (<-chan Event, func()) {
	sub := b.SubscribeTo(buffer, nil)

	return sub.Events(), sub.Stop
}

// Subscription receives the events it was opened for and counts the ones it
// lost.
type Subscription struct {
	bus  *Bus
	sub  *subscription
	stop func()
}

// SubscribeTo is Subscribe for only the named events, all of them when names
// is empty. Other events never fill the buffer or count as missed, but still
// advance Seq.
func (b *Bus) SubscribeTo(buffer int, names []Name) *Subscription {
	if b == nil {
		closed := make(chan Event)
		close(closed)

		return &Subscription{sub: &subscription{events: closed}, stop: func() {}}
	}

	sub := &subscription{events: make(chan Event, buffer)}

	if len(names) > 0 {
		sub.names = make(map[Name]bool, len(names))
		for _, name := range names {
			sub.names[name] = true
		}
	}

	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()

	var once sync.Once

	return &Subscription{bus: b, sub: sub, stop: func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()

			delete(b.subs, sub)
			close(sub.events)
		})
	}}
}

// Events is the channel the subscription's events arrive on. Only Stop
// closes it.
func (s *Subscription) Events() <-chan Event {
	return s.sub.events
}

// Stop ends the subscription and closes its channel.
func (s *Subscription) Stop() {
	s.stop()
}

// Missed reports how many events were lost since the last one delivered. It
// doesn't clear the count.
func (s *Subscription) Missed() uint64 {
	if s.bus == nil {
		return 0
	}

	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()

	return s.sub.dropped
}

// Drain empties the queue and clears the unreported losses. The count it
// returns is the queued events plus their Dropped values plus the unreported
// losses. It also returns the bus's current Seq. Drain holds the bus lock, so
// each counted event is at or below that Seq.
func (s *Subscription) Drain() (uint64, uint64) {
	if s.bus == nil {
		return 0, 0
	}

	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()

	taken := s.sub.dropped
	s.sub.dropped = 0

	for {
		select {
		case evt, open := <-s.sub.events:
			if !open {
				return taken, s.bus.seq
			}

			taken += 1 + evt.Dropped
		default:
			return taken, s.bus.seq
		}
	}
}

// offer numbers evt and makes one non-blocking send of it to each subscriber.
func (b *Bus) offer(evt *Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.seq++
	evt.Seq = b.seq

	for sub := range b.subs {
		if sub.names != nil && !sub.names[evt.Name] {
			continue
		}

		delivered := *evt
		delivered.Dropped = sub.dropped

		select {
		case sub.events <- delivered:
			sub.dropped = 0
		default:
			sub.dropped++
		}
	}
}
