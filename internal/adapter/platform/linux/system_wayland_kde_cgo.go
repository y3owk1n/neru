//go:build linux && cgo

package linux

/*
#cgo linux pkg-config: libei-1.0 liboeffis-1.0
#include <stdlib.h>
#include "libei_client.h"
*/
import "C"

import (
	"context"
	"sync"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// libeiConnectTimeoutMs caps how long a mid-action input call waits for the
// libei session. Keep it short. These calls run on the eventtap goroutine
// holding the keyboard grab. Warm-up sets the session up.
const libeiConnectTimeoutMs = 1500

// libeiWarmupTimeoutMs caps the startup warm-up. It's long because the one
// time "Remote Control" consent dialog shows here. Later starts use the stored
// restore token.
const libeiWarmupTimeoutMs = 120000

// libeiModifierReportTimeout caps the wait for the compositor to report
// pressed modifiers, polled every libeiModifierReportPoll. Mutter reports
// within 7 ms under load.
const (
	libeiModifierReportTimeout = 25 * time.Millisecond
	libeiModifierReportPoll    = 500 * time.Microsecond
)

// libeiState holds the libei RemoteDesktop session for input on compositors
// without zwlr_virtual_pointer_v1 (KWin). It's set up on first input, so
// probes never trigger the consent prompt.
type libeiState struct {
	mu     sync.Mutex
	client *C.NeruEiClient
	// closePortal ends the RemoteDesktop session and its bus connection. nil
	// for the liboeffis fallback, which neru_ei_disconnect ends.
	closePortal func()
	ready       bool
}

var globalLibeiState = &libeiState{}

// ensureLocked sets up the portal session on first use. Caller holds mu.
func (s *libeiState) ensureLocked() error {
	return s.ensureLockedTimeout(libeiConnectTimeoutMs)
}

// ensureLockedTimeout sets up the portal session within timeoutMs. Caller
// holds mu. Both attempts share the deadline.
func (s *libeiState) ensureLockedTimeout(timeoutMs int) error {
	if s.ready {
		return nil
	}

	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)

	client, closePortal, portalErr := connectViaPortal(deadline)
	if portalErr == nil {
		s.client, s.closePortal, s.ready = client, closePortal, true

		return nil
	}

	// A user refusal is final. The fallback would prompt again.
	if !promptingFallbackAllowed(portalErr) {
		return libeiSessionError(portalErr)
	}

	// Fall back to liboeffis. It can't reuse a grant, so it prompts.
	remainingMs := int(time.Until(deadline).Milliseconds())
	if remainingMs <= 0 {
		return libeiSessionError(portalErr)
	}

	client = C.neru_ei_connect(C.int(remainingMs))
	if client == nil {
		return libeiSessionError(portalErr)
	}

	s.client, s.closePortal, s.ready = client, nil, true

	return nil
}

// connectViaPortal runs the RemoteDesktop handshake (with any stored restore
// token) and attaches libei to the EIS socket. It returns the client and a
// func that ends the session. neru_ei_connect_fd always closes the fd.
func connectViaPortal(deadline time.Time) (*C.NeruEiClient, func(), error) {
	store, err := newFileRestoreTokenStore(remoteDesktopTokenBase)
	if err != nil {
		return nil, nil, derrors.Wrap(
			err,
			derrors.CodeActionFailed,
			"could not resolve where to keep the RemoteDesktop portal grant",
		)
	}

	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	grant, err := establishPortalGrant(ctx, store, openRemoteDesktopSession)
	if err != nil {
		return nil, nil, err
	}

	// Always pass the fd, since only neru_ei_connect_fd closes it. Floor of 1
	// because C treats <= 0 as its 30 second default.
	remainingMs := max(int(time.Until(deadline).Milliseconds()), 1)

	client := C.neru_ei_connect_fd(C.int(grant.eisFD), C.int(remainingMs))
	if client == nil {
		grant.close()

		return nil, nil, derrors.Wrap(
			errPortalGrantYieldedNoDevices,
			derrors.CodeActionFailed,
			"the RemoteDesktop portal granted a session but no pointer device came "+
				"up on it",
		)
	}

	return client, grant.close, nil
}

// libeiSessionError wraps the portal's failure for the user. The restore token
// never appears in an error (portal_restore_token.go).
func libeiSessionError(cause error) error {
	return derrors.Wrap(
		cause,
		derrors.CodeActionFailed,
		"could not establish a libei input session via the RemoteDesktop "+
			"portal. Approve the one-time \"Remote Control\" consent prompt "+
			"(KDE Plasma and COSMIC route input through xdg-desktop-portal because "+
			"KWin and cosmic-comp do not implement zwlr_virtual_pointer_v1, and COSMIC "+
			"needs xdg-desktop-portal-cosmic 1.7 or later for its RemoteDesktop portal)",
	)
}

// libeiEnsure sets up the portal session without injecting input. The daemon
// calls it at startup (WarmWaylandInput) before any keyboard grab. It's the
// only path allowed to hold mu through the consent wait. Mid-action input uses
// tryAcquire. Runtime selection is in system_wayland_input.go.
func libeiEnsure() error {
	globalLibeiState.mu.Lock()
	defer globalLibeiState.mu.Unlock()

	return globalLibeiState.ensureLockedTimeout(libeiWarmupTimeoutMs)
}

// tryAcquire takes mu without blocking and makes sure the session is ready.
// On success the caller holds mu and must Unlock. On error mu is released.
func (s *libeiState) tryAcquire() error {
	if !s.mu.TryLock() {
		return derrors.New(
			derrors.CodeActionFailed,
			"libei input session busy (RemoteDesktop warm-up in progress). "+
				"Approve the one-time \"Remote Control\" consent prompt, then retry",
		)
	}

	err := s.ensureLocked()
	if err != nil {
		s.mu.Unlock()

		return err
	}

	return nil
}

// execute runs an input action on the libei client. On failure (e.g. a stale
// session after sleep) it resets the session and retries once.
func (s *libeiState) execute(
	clientFn func(client *C.NeruEiClient) bool,
	errorProvider func() error,
) error {
	err := s.tryAcquire()
	if err != nil {
		return err
	}

	client := s.client
	ok := clientFn(client)
	s.mu.Unlock()

	if ok {
		return nil
	}

	// The session may be stale after suspend. Reset and retry once.
	LibeiReset()

	err = s.tryAcquire()
	if err != nil {
		return err
	}
	defer s.mu.Unlock()

	if !clientFn(s.client) {
		return errorProvider()
	}

	return nil
}

func libeiMoveAbs(posX, posY int) error {
	return globalLibeiState.execute(
		func(c *C.NeruEiClient) bool { return C.neru_ei_move_abs(c, C.int(posX), C.int(posY)) != 0 },
		func() error {
			return derrors.Newf(
				derrors.CodeActionFailed,
				"libei failed to move pointer to (%d, %d)",
				posX, posY,
			)
		},
	)
}

func libeiButton(button int, pressed bool) error {
	pressedInt := C.int(0)
	if pressed {
		pressedInt = C.int(1)
	}

	return globalLibeiState.execute(
		func(c *C.NeruEiClient) bool { return C.neru_ei_button(c, C.int(button), pressedInt) != 0 },
		func() error {
			return derrors.New(derrors.CodeActionFailed, "libei failed to emit button event")
		},
	)
}

// libeiScrollContinuous emits one scroll of any pixel distance. KWin forwards
// ei_device_scroll_delta with zero v120, so fractions of a notch arrive at
// once for smooth scroll.
func libeiScrollContinuous(axis int, delta float64) error {
	return globalLibeiState.execute(
		func(c *C.NeruEiClient) bool {
			return C.neru_ei_scroll(c, C.int(axis), C.double(delta)) != 0
		},
		func() error {
			return derrors.New(derrors.CodeActionFailed, "libei failed to emit scroll event")
		},
	)
}

// libeiScrollDiscrete emits wheel clicks, in 120ths of a click.
func libeiScrollDiscrete(axis, value120 int) error {
	return globalLibeiState.execute(
		func(c *C.NeruEiClient) bool {
			return C.neru_ei_scroll_discrete(c, C.int(axis), C.int(value120)) != 0
		},
		func() error {
			return derrors.New(derrors.CodeActionFailed, "libei failed to emit scroll event")
		},
	)
}

func libeiKey(keycode int, pressed bool) error {
	pressedInt := C.int(0)
	if pressed {
		pressedInt = C.int(1)
	}

	return globalLibeiState.execute(
		func(c *C.NeruEiClient) bool { return C.neru_ei_key(c, C.int(keycode), pressedInt) != 0 },
		func() error {
			return derrors.New(
				derrors.CodeNotSupported,
				"libei keyboard injection unavailable because the RemoteDesktop portal "+
					"session did not grant a keyboard device. Restart neru and "+
					"check \"Enable keyboard\" in the consent prompt. If the prompt "+
					"does not appear, run `flatpak permission-remove kde-authorized "+
					"remote-desktop \"\"` first to clear the saved grant",
			)
		},
	)
}

// libeiModifiersRisen returns the session's count of modifier bits turned on,
// or 0 with no session. The bool is false while another call holds mu.
func libeiModifiersRisen() (uint32, bool) {
	if !globalLibeiState.mu.TryLock() {
		return 0, false
	}

	defer globalLibeiState.mu.Unlock()

	if !globalLibeiState.ready {
		return 0, true
	}

	return uint32(C.neru_ei_modifiers_risen(globalLibeiState.client)), true
}

// libeiAwaitModifiersRisen polls until the compositor reports count more
// modifier bits on than since, up to libeiModifierReportTimeout. Holding mu
// would make other input calls fail. A modifier already down costs the full
// timeout.
func libeiAwaitModifiersRisen(since, count uint32) {
	deadline := time.Now().Add(libeiModifierReportTimeout)

	for {
		risen, ok := libeiModifiersRisen()
		if ok && risen-since >= count || time.Now().After(deadline) {
			return
		}

		time.Sleep(libeiModifierReportPoll)
	}
}

// libeiHasKeyboard reports whether the session has a keyboard, which the
// portal often omits. TryLock keeps `action feed` from blocking behind
// warm-up. When busy, return a retriable error.
func libeiHasKeyboard() (bool, bool) {
	if !globalLibeiState.mu.TryLock() {
		return false, true
	}

	defer globalLibeiState.mu.Unlock()

	if !globalLibeiState.ready {
		return false, false
	}

	return C.neru_ei_has_keyboard(globalLibeiState.client) != 0, false
}

// LibeiReset tears down the libei portal session. The next input sets it up
// again. Call it after wake and after an evdev failure.
func LibeiReset() {
	globalLibeiState.mu.Lock()
	defer globalLibeiState.mu.Unlock()

	if !globalLibeiState.ready {
		return
	}

	// libei first, since it holds the EIS socket.
	if globalLibeiState.client != nil {
		C.neru_ei_disconnect(globalLibeiState.client)
		globalLibeiState.client = nil
	}

	if globalLibeiState.closePortal != nil {
		globalLibeiState.closePortal()
		globalLibeiState.closePortal = nil
	}

	globalLibeiState.ready = false
}
