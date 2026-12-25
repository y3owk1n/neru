package eventtap

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// Adapter implements ports.EventTapPort by wrapping a tap.Tap.
//
// mu sits below the mode handler's lock (`internal/app/modes/AGENTS.md`), so
// nothing holding mu may wait on anything that takes the handler's lock.
// Destroy tears the tap down outside mu.
type Adapter struct {
	tap    tap.Tap
	logger *zap.Logger
	mu     sync.RWMutex
	// destroyed is set by Destroy under mu. Every method that drives the tap
	// returns early on it, so a caller racing shutdown stays out of a tap being
	// torn down. Enable and Disable also log it at debug, since they return nil.
	destroyed bool
	// teardownDone closes when the tap teardown returns. A second Destroy waits
	// on it, so the tap is down when either call returns.
	teardownDone chan struct{}
	enabled      bool
}

// NewAdapter creates an event tap adapter.
func NewAdapter(tap tap.Tap, logger *zap.Logger) *Adapter {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &Adapter{
		tap:    tap,
		logger: logger.Named("eventtap.adapter"),
	}
}

// Enable enables the event tap. After Destroy it does nothing and returns nil,
// since losing that race to shutdown is not an error.
func (a *Adapter) Enable(_ context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		a.logger.Debug("Enable ignored: the event tap has been destroyed")

		return nil
	}

	a.tap.Enable()
	a.enabled = true

	return nil
}

// Disable disables the event tap. After Destroy it does nothing, like Enable.
func (a *Adapter) Disable(_ context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		a.logger.Debug("Disable ignored: the event tap has been destroyed")

		return nil
	}

	a.tap.Disable()
	a.enabled = false

	return nil
}

// IsEnabled reports whether capture is active.
func (a *Adapter) IsEnabled() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.enabled
}

// SetHandler is unsupported. The callback is fixed at creation.
func (a *Adapter) SetHandler(_ func(key string)) {
	a.logger.Warn("SetHandler called but EventTap doesn't support changing handler after creation")
}

// SetHotkeys sets the hotkeys the tap watches. An empty slice clears them.
func (a *Adapter) SetHotkeys(hotkeys []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return
	}

	if len(hotkeys) == 0 {
		a.logger.Debug("Event tap hotkeys cleared")
	}

	a.tap.SetHotkeys(hotkeys)
}

// SetModifierPassthrough sets whether unbound modifier shortcuts pass through
// to the OS, and which stay blocked. A focus change calls it, and that call can
// race Destroy.
func (a *Adapter) SetModifierPassthrough(enabled bool, blacklist []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return
	}

	a.tap.SetModifierPassthrough(enabled, blacklist)
}

// SetInterceptedModifierKeys sets the modifier shortcuts the active mode still
// consumes.
func (a *Adapter) SetInterceptedModifierKeys(keys []string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return
	}

	a.tap.SetInterceptedModifierKeys(keys)
}

// SetPassthroughCallback sets a func called when a modifier shortcut passes
// through to the OS.
func (a *Adapter) SetPassthroughCallback(callback func()) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return
	}

	a.tap.SetPassthroughCallback(callback)
}

// SetStickyModifierToggle turns sticky modifier toggle detection on or off.
func (a *Adapter) SetStickyModifierToggle(enabled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return
	}

	a.tap.SetStickyModifierToggle(enabled)
}

// SetKeyboardLayout sets the reference layout for key translation. No lock or
// destroyed check, since no backend touches the tap handle here. Linux and
// Windows just return true.
func (a *Adapter) SetKeyboardLayout(layoutID string) bool {
	return a.tap.SetKeyboardLayout(layoutID)
}

// PostModifierEvent posts a synthetic modifier press or release. No lock, since
// it doesn't touch the tap handle.
func (a *Adapter) PostModifierEvent(modifier string, isDown bool) {
	a.tap.PostModifierEvent(modifier, isDown)
}

// Destroy tears down the tap. Safe to call twice, and from the startup unwind.
// The tap is down when it returns, even for a second caller.
//
// Teardown runs outside mu. Each backend waits for its key dispatcher to drain,
// and the dispatcher calls HandleKeyPress, which takes the handler's lock and
// then mu through SetModifierPassthrough. Holding mu across that wait would
// deadlock against a focus change. claimTeardown sets the state under mu.
func (a *Adapter) Destroy() {
	teardownDone, ours := a.claimTeardown()
	if !ours {
		<-teardownDone

		return
	}

	defer close(teardownDone)

	a.tap.Destroy()
}

// KeyboardLayouts lists the layouts keys are named against and the active one,
// for neru doctor.
func (a *Adapter) KeyboardLayouts() ports.KeyboardLayouts {
	return keyboardLayouts()
}

// claimTeardown marks the adapter destroyed and disabled under mu. It returns
// the channel that closes when teardown ends, and true if this caller must run
// the teardown. False means another caller is running it, so wait on the
// channel.
func (a *Adapter) claimTeardown() (chan struct{}, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.destroyed {
		return a.teardownDone, false
	}

	a.destroyed = true
	a.enabled = false
	a.teardownDone = make(chan struct{})

	return a.teardownDone, true
}

var _ ports.EventTapPort = (*Adapter)(nil)
