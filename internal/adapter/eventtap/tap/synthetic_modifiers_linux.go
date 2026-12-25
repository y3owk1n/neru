//go:build linux

package tap

import "github.com/y3owk1n/neru/v2/internal/domain/action"

// SyntheticModifierSink is an optional Tap extension for backends that can't
// tell injected modifier keys from the user's. Only X11 needs it. XTest keys
// carry no origin, so an injected press and release could latch a sticky
// modifier (#1484). Taps without it still inject, just unannounced.
type SyntheticModifierSink interface {
	// RememberSyntheticModifier books one modifier key event the caller is
	// about to inject so the tap ignores it. modifier names exactly one.
	// Call it right before injecting, since the tap reads on another goroutine.
	RememberSyntheticModifier(modifier action.Modifiers, isDown bool)
}
