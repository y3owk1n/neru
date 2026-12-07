//go:build linux && cgo

package linux

import (
	"sync"
	"time"

	"go.uber.org/zap"
)

// GlobalHotkeyListener replaces OS global hotkeys, which Wayland
// compositors don't expose. The evdev proxy matches its chords while no mode
// is open and withholds a match from the focused app. While a mode is open the
// mode handler resolves the same chords (internal/app/modes/keymap.go,
// settledKeymaps).
type GlobalHotkeyListener struct {
	logger *zap.Logger

	mu       sync.Mutex
	bindings map[string]hotkeyBinding
	proxy    *evdevProxy
	running  bool
}

// NewGlobalHotkeyListener creates an inactive listener. Call Start to begin.
func NewGlobalHotkeyListener(logger *zap.Logger) *GlobalHotkeyListener {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &GlobalHotkeyListener{
		logger:   logger.Named("hotkeys.evdev"),
		bindings: make(map[string]hotkeyBinding),
	}
}

// SetBinding registers callbacks for a chord such as "Ctrl+Shift+G". press
// fires on key down, release (nil for none) on key up. Safe before or after
// Start.
func (l *GlobalHotkeyListener) SetBinding(chord string, press, release func()) {
	signature := canonicalBindingSignature(chord)
	if signature == "" || press == nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.bindings[signature] = hotkeyBinding{press: press, release: release}
	l.publishLocked()
}

// ClearBindings removes every chord binding without stopping the listener.
func (l *GlobalHotkeyListener) ClearBindings() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.bindings = make(map[string]hotkeyBinding)
	l.publishLocked()
}

// Start attaches the bindings to the evdev proxy, building it on first use.
// Idempotent. Fails when no keyboard opens, usually for lack of read access to
// /dev/input/event*.
func (l *GlobalHotkeyListener) Start() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.running {
		return nil
	}

	proxy, err := acquireEvdevProxy(l.logger)
	if err != nil {
		return err
	}

	if proxy.deviceCount() == 0 {
		return errWaylandEvdevUnavailable
	}

	l.proxy = proxy
	l.running = true
	l.publishLocked()

	l.logger.Info(
		"Wayland evdev global hotkey listener active",
		zap.Int("devices", proxy.deviceCount()),
	)

	return nil
}

// Stop detaches the bindings. The proxy keeps forwarding keys. Idempotent.
func (l *GlobalHotkeyListener) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.running {
		return
	}

	l.running = false
	l.publishLocked()
}

// StopWithTimeout is Stop, a pointer swap. The deadline is ignored.
func (l *GlobalHotkeyListener) StopWithTimeout(_ time.Duration) bool {
	l.Stop()

	return true
}

// IsRunning reports whether the listener is matching chords.
func (l *GlobalHotkeyListener) IsRunning() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.running && l.proxy != nil && l.proxy.alive()
}

// publishLocked gives the proxy all bindings while running, none otherwise.
func (l *GlobalHotkeyListener) publishLocked() {
	if l.proxy == nil {
		return
	}

	if l.running {
		l.proxy.setBindings(l.bindings)
	} else {
		l.proxy.setBindings(nil)
	}
}
