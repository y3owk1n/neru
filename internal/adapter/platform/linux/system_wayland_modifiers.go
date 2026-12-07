//go:build linux

package linux

import "sync"

// wlrootsModifierDispatcher ref counts synthetic modifiers. Sticky modifiers
// and clicks may hold the same one. It emits a press for the first holder and
// a release for the last.
type wlrootsModifierDispatcher struct {
	mu     sync.Mutex
	counts map[string]int
	send   func(modifier string, isDown bool) error
}

func newWlrootsModifierDispatcher(
	send func(modifier string, isDown bool) error,
) *wlrootsModifierDispatcher {
	return &wlrootsModifierDispatcher{
		counts: make(map[string]int),
		send:   send,
	}
}

func (d *wlrootsModifierDispatcher) event(modifier string, isDown bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	count := d.counts[modifier]

	if isDown {
		if count == 0 {
			err := d.send(modifier, true)
			if err != nil {
				return err
			}
		}

		d.counts[modifier] = count + 1

		return nil
	}

	if count == 0 {
		return d.send(modifier, false)
	}

	if count > 1 {
		d.counts[modifier] = count - 1

		return nil
	}

	err := d.send(modifier, false)
	if err != nil {
		return err
	}

	delete(d.counts, modifier)

	return nil
}
