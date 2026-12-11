package modifierstate

import (
	"slices"
	"sync"
)

// Stash keeps a press's Plan until the matching release, across a drag. The
// release may use a different display connection. That's fine because plan
// keycodes belong to the server.
//
// Map keys are the backend's button identifiers. The zero value is ready to
// use.
type Stash struct {
	mu    sync.Mutex
	plans map[uint32]Plan
}

// Put records the plan a press took, so the matching release can undo it.
//
// A second press of a button already down merges into the earlier plan, so
// neither plan's keys get stranded. When the plans name one key on opposite
// sides, the earlier plan wins, since it saw the key before Neru touched it.
func (s *Stash) Put(button uint32, plan Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.plans == nil {
		s.plans = make(map[uint32]Plan, 1)
	}

	s.plans[button] = s.plans[button].mergedWith(plan)
}

// Take returns and forgets the plan the matching press stashed. With no press
// behind it, it reports false so the caller can take its own hold.
func (s *Stash) Take(button uint32) (Plan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	plan, held := s.plans[button]
	if !held {
		return Plan{}, false
	}

	delete(s.plans, button)

	return plan, true
}

// ForgetReleasedKey drops keycode from the keys every stashed plan restores, so
// a drag's end doesn't press back a key the user let go of. Keys the backend
// pressed keep their release.
func (s *Stash) ForgetReleasedKey(keycode uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for button, plan := range s.plans {
		plan.Suppress = slices.DeleteFunc(plan.Suppress, func(edit Edit) bool {
			return edit.Keycode == keycode
		})
		s.plans[button] = plan
	}
}

// mergedWith folds a later plan into this one, dropping edits the two cancel.
func (p Plan) mergedWith(next Plan) Plan {
	return Plan{
		Suppress: appendUnclaimed(p.Suppress, next.Suppress, p.Press),
		Press:    appendUnclaimed(p.Press, next.Press, p.Suppress),
	}
}

// appendUnclaimed appends next to edits, skipping keys already in edits or in
// opposite.
func appendUnclaimed(edits, next, opposite []Edit) []Edit {
	merged := edits

	for _, edit := range next {
		if namesKey(merged, edit.Keycode) || namesKey(opposite, edit.Keycode) {
			continue
		}

		merged = append(merged, edit)
	}

	return merged
}

// namesKey reports whether any edit injects keycode. It compares keycodes
// only, since an X11 layout can map Meta and Super to one key.
func namesKey(edits []Edit, keycode uint32) bool {
	return slices.ContainsFunc(edits, func(edit Edit) bool { return edit.Keycode == keycode })
}
