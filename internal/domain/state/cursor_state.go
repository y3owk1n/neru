package state

import "sync"

// CursorState tracks per-session cursor flags, such as whether a click was
// performed and needs a delay before the cursor moves again.
type CursorState struct {
	mu sync.RWMutex

	actionPerformed bool
}

// NewCursorState creates a new CursorState.
func NewCursorState() *CursorState {
	return &CursorState{}
}

// Reset clears the session flags.
func (c *CursorState) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.actionPerformed = false
}

// MarkActionPerformed records that a click or mouse action just ran. A
// --repeat re-activation waits for the app to handle the click before it moves
// the cursor.
func (c *CursorState) MarkActionPerformed() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.actionPerformed = true
}

// WasActionPerformed returns whether a click action was performed in this
// mode session. The flag is cleared by Reset.
func (c *CursorState) WasActionPerformed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.actionPerformed
}
