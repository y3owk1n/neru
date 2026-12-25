//go:build linux

package inject

import (
	"sync"

	"github.com/y3owk1n/neru/v2/internal/adapter/eventtap/tap"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// Global because the injection entry points are package functions named by
// internal/adapter/mouse/backend_linux.go. Wired in
// internal/app/wiring_platform_linux.go. Nil in the CLI, tests and early
// startup.
var (
	syntheticModifierMu   sync.RWMutex
	syntheticModifierSink tap.SyntheticModifierSink
)

// SetSyntheticModifierSink wires the live tap so injected modifier keys are
// announced before they're pressed. Passing nil unwires it.
func SetSyntheticModifierSink(sink tap.SyntheticModifierSink) {
	syntheticModifierMu.Lock()
	syntheticModifierSink = sink
	syntheticModifierMu.Unlock()
}

// recordSyntheticModifier announces one modifier key event to the wired sink,
// if any.
func recordSyntheticModifier(modifier action.Modifiers, isDown bool) {
	syntheticModifierMu.RLock()

	sink := syntheticModifierSink

	syntheticModifierMu.RUnlock()

	if sink == nil {
		return
	}

	sink.RememberSyntheticModifier(modifier, isDown)
}
