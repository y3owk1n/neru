package menuitem

import "sync"

// State is a menu item's title and flags. It is safe for concurrent use.
type State struct {
	mu       sync.RWMutex
	title    string
	disabled bool
	checked  bool
	hidden   bool

	// changed runs after every setter call. Nil means nothing to do.
	changed func()
}

// Snapshot is a State read under one lock.
type Snapshot struct {
	Title    string
	Disabled bool
	Checked  bool
	Hidden   bool
}

// New returns the state of an enabled, unchecked, visible item.
func New(title string, changed func()) *State {
	return &State{title: title, changed: changed}
}

// Snapshot returns the current title and flags.
func (s *State) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return Snapshot{Title: s.title, Disabled: s.disabled, Checked: s.checked, Hidden: s.hidden}
}

// Checked returns whether the item is checked.
func (s *State) Checked() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.checked
}

// SetTitle sets the item title.
func (s *State) SetTitle(title string) { s.set(func() { s.title = title }) }

// Enable enables the item.
func (s *State) Enable() { s.set(func() { s.disabled = false }) }

// Disable disables the item.
func (s *State) Disable() { s.set(func() { s.disabled = true }) }

// Check checks the item.
func (s *State) Check() { s.set(func() { s.checked = true }) }

// Uncheck unchecks the item.
func (s *State) Uncheck() { s.set(func() { s.checked = false }) }

// Show shows the item.
func (s *State) Show() { s.set(func() { s.hidden = false }) }

// Hide hides the item.
func (s *State) Hide() { s.set(func() { s.hidden = true }) }

func (s *State) set(apply func()) {
	s.mu.Lock()
	apply()
	s.mu.Unlock()

	if s.changed != nil {
		s.changed()
	}
}
