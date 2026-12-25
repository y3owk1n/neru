package modes

import (
	"context"
	"image"
	"runtime/debug"

	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// Mode, then the optional extensions vim mode implements (extensions.go).
var (
	_ Mode                   = (*VimMode)(nil)
	_ cursorFollowSelector   = (*VimMode)(nil)
	_ themeRefresher         = (*VimMode)(nil)
	_ screenRefresher        = (*VimMode)(nil)
	_ captureScopeReporter   = (*VimMode)(nil)
	_ hotkeyOverrideReporter = (*VimMode)(nil)
)

// VimMode implements the Mode interface for moving over on-screen text with
// vim keys.
type VimMode struct {
	baseMode
}

// NewVimMode creates a new vim mode implementation.
func NewVimMode(handler *handlerState) *VimMode {
	return &VimMode{
		baseMode: newBaseMode(handler, "VimMode"),
	}
}

// Activate reads the screen and opens vim mode over it.
func (m *VimMode) Activate(activation modecmd.Activation) {
	m.handler.startVim(activation)
}

// HandleKey feeds the key to the vim machine.
func (m *VimMode) HandleKey(key string) {
	m.handler.handleVimKey(key)
}

// RefreshForMonitorMove reads the display the cursor landed on.
func (m *VimMode) RefreshForMonitorMove(_ context.Context, _ image.Rectangle) {
	if m.handler.vim != nil {
		m.handler.startVim(m.handler.vimSessionActivation())
	}
}

// RefreshForThemeChange redraws the session in the new colors.
func (m *VimMode) RefreshForThemeChange() bool {
	if m.handler.vim == nil {
		return false
	}

	m.handler.redrawFrame(m.handler.vimFrame(), "refresh vim after theme change")

	return true
}

// RefreshForScreenChange reads the screen again. With vim disabled it returns
// false and the caller resizes the overlay.
func (m *VimMode) RefreshForScreenChange(_ context.Context) bool {
	if m.handler.config == nil || !m.handler.config.Vim.Enabled || m.handler.vim == nil {
		return false
	}

	m.handler.startVim(m.handler.vimSessionActivation())

	return true
}

// Exit tears vim mode down, so registers and macros last one session. It drops
// the vision port's last frame and frees memory to the OS off the lock, since
// screen reads copy pixels several times and the runtime takes minutes.
func (m *VimMode) Exit() {
	if m.handler.vim != nil {
		if m.handler.vim.mapTimer != nil {
			m.handler.vim.mapTimer.Stop()
		}

		m.handler.stopScrolledRead()
		m.handler.cancelYoungRefine()

		if m.handler.vision != nil {
			m.handler.vision.ForgetLastRead()
		}

		go debug.FreeOSMemory()
	}

	m.handler.vim = nil
	m.handler.stopIndicatorPolling()
}

// CursorFollowSelection reports whether the real cursor follows the vim
// cursor.
func (m *VimMode) CursorFollowSelection() (bool, bool) {
	if m.handler.vim == nil {
		return false, false
	}

	return m.handler.vim.follow, true
}

// ApplyCursorFollowSelection sets or toggles the preference. Turning it on
// moves the real cursor to the vim cursor.
func (m *VimMode) ApplyCursorFollowSelection(desired *bool) (bool, bool) {
	session := m.handler.vim
	if session == nil {
		return false, false
	}

	if desired == nil {
		session.follow = !session.follow
	} else {
		session.follow = *desired
	}

	m.handler.followVimCursor()

	return session.follow, true
}

// ActiveCaptureScope reports the scope the open session read.
func (m *VimMode) ActiveCaptureScope() string {
	if m.handler.vim == nil {
		return ""
	}

	return m.handler.vim.scope
}

// HasAppHotkeyOverrides reports whether [[vim.app_configs]] binds any per-app
// hotkey.
func (m *VimMode) HasAppHotkeyOverrides() bool {
	if m.handler.config == nil {
		return false
	}

	return m.handler.config.Vim.HasAppHotkeyOverrides()
}
