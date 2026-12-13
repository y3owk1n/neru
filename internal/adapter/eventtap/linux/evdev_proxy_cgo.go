// The evdev keyboard proxy (ADR 0014). Every keyboard stays grabbed and is
// re-emitted through one uinput keyboard. One goroutine reads every device and
// hands each event to the mode session if one is open, else to the hotkey
// matcher.

//go:build linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
#include "../../platform/linux/wayland_keymap.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/domain/keyvocab"
)

type evdevProxy struct {
	logger  *zap.Logger
	capture *waylandEvdevCapture

	// uinputFd is the proxy keyboard, or -1 when /dev/uinput won't open. The
	// proxy is then passive. Devices are read without a grab, hotkeys still
	// match, and mode sessions are refused.
	uinputFd C.int

	// forwarding is whether keys are re-emitted on uinputFd. failOpen clears it
	// for good when a write fails.
	forwarding atomic.Bool

	// Only the run goroutine uses these.
	rule    forwardRule
	global  waylandEvdevKeyState
	session *evdevSession

	// lifted holds modifiers released on the proxy while the user still holds
	// them (liftHeldModifiers). Their physical release is swallowed.
	lifted map[uint16]bool

	// pointerFrame is whether the current frame wrote to the pointer proxy, so
	// its sync report goes there too.
	pointerFrame bool

	// keyboardNode and pointerNode are the proxy's event nodes, opened once udev
	// creates them and probed by probeOwnDevices. heldByAnother is a test seam.
	keyboardNode  *proxyNode
	pointerNode   *proxyNode
	heldByAnother func(*proxyNode) bool

	// emitted sees every key event the proxy synthesizes. Tests use it.
	emitted func(code uint16, value int32)

	bindings atomic.Pointer[map[string]hotkeyBinding]

	// heldHotkeys maps each held key whose press matched a chord to its release
	// callback. Only the run goroutine uses it. The release fires when the key comes
	// up, whichever consumer got the events in between.
	heldHotkeys map[uint16]func()

	// dispatch runs matched callbacks in order, off this goroutine.
	dispatch *HotkeyDispatcher

	control chan proxyCommand
	done    chan struct{}
}

// proxyCommand swaps the current session (nil ends it), or with run set runs
// run on the run goroutine. ack closes once that's done, so no event goes to
// the old session after that.
type proxyCommand struct {
	session *evdevSession
	run     func()
	ack     chan struct{}
}

// hotkeyBinding is what the idle matcher fires for a chord. press on key down,
// release (may be nil) on key up.
type hotkeyBinding struct {
	press   func()
	release func()
}

var (
	sharedProxyMu sync.Mutex
	sharedProxy   *evdevProxy
)

// acquireEvdevProxy returns the process-wide proxy, building it on first use.
// A failed build can be retried, since joining the input group later fixes
// it. Nothing closes it. The kernel drops the grabs and uinput device on exit.
func acquireEvdevProxy(logger *zap.Logger) (*evdevProxy, error) {
	sharedProxyMu.Lock()
	defer sharedProxyMu.Unlock()

	if sharedProxy != nil {
		return sharedProxy, nil
	}

	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("evdev")

	proxy, err := newEvdevProxy(logger)
	if err != nil {
		return nil, err
	}

	sharedProxy = proxy

	return proxy, nil
}

// WarmEvdevProxy builds the proxy at daemon start, so keyboards are held before
// any mode activates. Built lazily, a mode started from a compositor binding
// found its modifier down and the session was refused.
func WarmEvdevProxy(logger *zap.Logger) error {
	_, err := acquireEvdevProxy(logger)

	return err
}

func newEvdevProxy(logger *zap.Logger) (*evdevProxy, error) {
	var uinputFd C.int = -1

	created, errno := C.neru_uinput_create_proxy_keyboard(&uinputFd)
	if created == 0 {
		// Warn level, since hotkeys still work. Mode capture fails later with its
		// own error.
		logger.Warn(
			"Keyboard capture unavailable: /dev/uinput is not writable, so modes fall back "+
				"to the overlay's keyboard focus (add a udev rule or the input group to grant access)",
			zap.Error(errno),
		)
	}

	capture, err := newWaylandEvdevCapture(logger, uinputFd >= 0)
	if err != nil {
		if uinputFd >= 0 {
			C.neru_uinput_destroy(uinputFd)
		}

		return nil, fmt.Errorf("%w: %w", errWaylandEvdevUnavailable, err)
	}

	capture.refreshXkbState()

	proxy := &evdevProxy{
		logger:        logger,
		capture:       capture,
		uinputFd:      uinputFd,
		global:        newWaylandEvdevKeyState(),
		control:       make(chan proxyCommand),
		done:          make(chan struct{}),
		heldByAnother: (*proxyNode).heldByAnother,
		heldHotkeys:   make(map[uint16]func()),
		lifted:        make(map[uint16]bool),
		dispatch:      NewHotkeyDispatcher(),
	}

	proxy.forwarding.Store(uinputFd >= 0)

	empty := map[string]hotkeyBinding{}
	proxy.bindings.Store(&empty)

	go proxy.run()

	capture.startReaders()

	if uinputFd >= 0 {
		go proxy.ledLoop()
	}

	logger.Info(
		"Evdev keyboard proxy running",
		zap.Int("devices", capture.deviceCount()),
		zap.Bool("forwarding", proxy.forwarding.Load()),
	)

	return proxy, nil
}

func (p *evdevProxy) deviceCount() int {
	return p.capture.deviceCount()
}

func (p *evdevProxy) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// setBindings replaces the idle matcher's chords. The run goroutine reads the
// map without a lock, so it is swapped whole.
func (p *evdevProxy) setBindings(bindings map[string]hotkeyBinding) {
	copied := make(map[string]hotkeyBinding, len(bindings))
	maps.Copy(copied, bindings)

	p.bindings.Store(&copied)
}

// startSession routes every key to session from the next event on, and returns
// once that holds.
func (p *evdevProxy) startSession(session *evdevSession) error {
	if !p.forwarding.Load() {
		return errWaylandEvdevPassive
	}

	if p.deviceCount() == 0 {
		if p.capture.pendingCount() > 0 {
			return errWaylandEvdevGrabPending
		}

		return errWaylandEvdevUnavailable
	}

	err := p.capture.beginSession()
	if err != nil {
		return err
	}

	err = p.send(proxyCommand{session: session, ack: make(chan struct{})})
	if err != nil {
		p.capture.endSession()

		return err
	}

	return nil
}

// stopSession returns keys to the compositor and idle matcher, and returns once
// no event can go to the session.
func (p *evdevProxy) stopSession() {
	_ = p.send(proxyCommand{ack: make(chan struct{})})
	p.capture.endSession()
}

func (p *evdevProxy) send(cmd proxyCommand) error {
	select {
	case p.control <- cmd:
	case <-p.done:
		return errWaylandEvdevProxyStopped
	}

	select {
	case <-cmd.ack:
		return nil
	case <-p.done:
		return errWaylandEvdevProxyStopped
	}
}

func (p *evdevProxy) run() {
	defer close(p.done)

	keymap := time.NewTicker(waylandEvdevKeymapPollInterval)
	defer keymap.Stop()

	probe := time.NewTicker(waylandEvdevProxyProbeInterval)
	defer probe.Stop()

	for {
		select {
		case cmd := <-p.control:
			if cmd.run != nil {
				cmd.run()
				close(cmd.ack)

				continue
			}

			p.session = cmd.session

			if cmd.session != nil {
				cmd.session.begin(p)
				p.refreshKeymap()
			}

			close(cmd.ack)
		case event, ok := <-p.capture.events:
			if !ok {
				return
			}

			p.handle(event)
		case <-keymap.C:
			p.refreshKeymap()
		case <-probe.C:
			p.probeOwnDevices()
		}
	}
}

// probeOwnDevices fails open when another process grabs a proxy device, as a
// remapper's auto detect does. Otherwise every key loops and the keyboard is
// dead. Nodes open here since udev creates them after the uinput device.
func (p *evdevProxy) probeOwnDevices() {
	if !p.forwarding.Load() {
		return
	}

	if p.keyboardNode == nil {
		p.keyboardNode = openProxyNode(p.uinputFd)
	}

	if pointer := p.capture.pointer.Load(); p.pointerNode == nil && pointer != nil {
		p.pointerNode = openProxyNode(pointer.fd)
	}

	for _, node := range []*proxyNode{p.keyboardNode, p.pointerNode} {
		if node != nil && p.heldByAnother(node) {
			p.failOpen(errWaylandEvdevProxyGrabbed)

			return
		}
	}
}

// refreshKeymap picks up a replaced compositor keymap and feeds it the held
// keys, so a modifier held across a layout change still picks the level.
func (p *evdevProxy) refreshKeymap() {
	if !p.capture.pollKeymap() {
		return
	}

	for code := range p.global.pressed {
		p.capture.feedKey(code, true)
	}
}

// handle applies the forward rule to one event and passes it on. Motion and
// buttons go straight to the pointer proxy, unadvertised buttons are dropped
// (isMouseButton). LED events are dropped since ledLoop writes them.
func (p *evdevProxy) handle(event waylandEvdevEvent) {
	switch event.eventType {
	case evdevEventKey:
		if isPointerButton(event.code) {
			if isMouseButton(event.code) {
				p.emitPointer(event)
			}

			return
		}

		p.handleKey(event)
	case evdevEventRel:
		p.emitPointer(event)
	case evdevEventSyn:
		p.emit(event)

		if p.pointerFrame {
			p.pointerFrame = false
			p.emitPointer(event)
		}
	case evdevEventMsc:
		p.emit(event)
	}
}

func (p *evdevProxy) handleKey(event waylandEvdevEvent) {
	code := event.code
	modifier := p.capture.modifierName(code)

	switch event.value {
	case evdevValuePress:
		p.capture.feedKey(code, true)
		p.trackGlobal(code, true)

		// A chord the idle matcher takes is withheld, like on macOS. Modifiers are
		// never withheld, so compositor binds on a bare modifier still fire in a mode
		// (#1665), unless the tap is a sticky toggle (see the release).
		withhold := modifier == "" && (p.session != nil || p.matchHotkey(code))

		forwarded := p.rule.press(code, withhold)
		if forwarded {
			// A second keyboard pressing a lifted modifier puts it back down for the
			// compositor.
			delete(p.lifted, code)
			p.emit(event)
		} else if modifier == "" && !p.global.modifiers.allZero() {
			p.cancelModifierShortcut()
		}

		if p.session != nil {
			p.session.handlePress(code, modifier, forwarded)
		}
	case evdevValueRepeat:
		forwarded := p.rule.repeat(code)
		if forwarded && !p.lifted[code] {
			p.emit(event)
		}

		if p.session != nil {
			p.session.handleRepeat(code, modifier, forwarded)
		}
	case evdevValueRelease:
		p.capture.feedKey(code, false)
		p.trackGlobal(code, false)
		p.releaseHotkey(code)

		forwarded := p.rule.release(code)
		if forwarded {
			// The compositor already saw a lifted modifier go up.
			if p.lifted[code] {
				delete(p.lifted, code)
			} else {
				if modifier != "" && p.session != nil && p.session.ownsModifierTap() {
					p.cancelModifierShortcut()
				}

				p.emit(event)
			}
		}

		if p.session != nil {
			p.session.handleRelease(code, modifier, forwarded)
		}
	}
}

// cancelModifierShortcut handles a withheld press under a held modifier, and a
// sticky modifier tap. KWin, Mutter and Hyprland fire release binds on a
// modifier pressed and released alone, and the compositor never saw the key
// between. A tap on a key nothing binds fills that gap (ADR 0014).
func (p *evdevProxy) cancelModifierShortcut() {
	for _, code := range cancelTapKeys {
		if !p.rule.isDown(code) {
			p.emitKey(code, evdevValuePress)
			p.emitKey(code, evdevValueRelease)

			return
		}
	}
}

// cancelTapKeys are the keys cancelModifierShortcut can tap, in order. It skips
// a held one, since a tap would release it early.
var cancelTapKeys = [...]uint16{evdevKeyF15, evdevKeyF14, evdevKeyF16}

// trackGlobal records every press and release on every device, whoever
// consumed it. The idle matcher builds chords from it, and passthrough reads
// held modifiers from it.
func (p *evdevProxy) trackGlobal(code uint16, isDown bool) {
	if modifier := p.capture.modifierName(code); modifier != "" {
		p.global.trackModifier(code, modifier, isDown)

		return
	}

	p.global.trackKey(code, isDown)
}

// matchHotkey fires the binding for the chord a press completes, and reports
// whether it did. Repeats don't fire again.
func (p *evdevProxy) matchHotkey(code uint16) bool {
	bindings := *p.bindings.Load()
	if len(bindings) == 0 {
		return false
	}

	key := p.capture.keyName(code)
	if key == "" {
		return false
	}

	chord := p.global.modifiers.prefix() + key

	signature := canonicalChordSignature(chord)
	if signature == "" {
		return false
	}

	binding, bound := bindings[signature]
	if !bound {
		// A binding may name the typed character (Shift+:). Deprecated,
		// removed in v2.
		if typed := keyvocab.TypedChord(chord, p.capture.keyText(code)); typed != "" {
			signature = canonicalChordSignature(typed)
			binding, bound = bindings[signature]
		}
	}

	if !bound || binding.press == nil {
		return false
	}

	p.logger.Debug("Global hotkey matched", zap.String("chord", signature))

	if binding.release != nil {
		p.heldHotkeys[code] = binding.release
	}

	p.dispatch.Dispatch(binding.press)

	return true
}

// releaseHotkey fires the release owed for a key whose press matched a chord.
// Keyed by key alone, since it is owed whether or not the modifier is down.
func (p *evdevProxy) releaseHotkey(code uint16) {
	release, held := p.heldHotkeys[code]
	if !held {
		return
	}

	delete(p.heldHotkeys, code)

	p.dispatch.Dispatch(release)
}

// emit re-emits one event on the proxy keyboard.
func (p *evdevProxy) emit(event waylandEvdevEvent) {
	var raw C.struct_input_event
	raw._type = C.ushort(event.eventType)
	raw.code = C.ushort(event.code)
	raw.value = C.int(event.value)

	p.write(p.uinputFd, &raw, 1)
}

// emitPointer re-emits one event on the pointer proxy. Without one (passive
// proxy) it does nothing, since the device isn't grabbed.
func (p *evdevProxy) emitPointer(event waylandEvdevEvent) {
	pointer := p.capture.pointer.Load()
	if pointer == nil {
		return
	}

	if event.eventType != evdevEventSyn {
		p.pointerFrame = true
	}

	var raw C.struct_input_event
	raw._type = C.ushort(event.eventType)
	raw.code = C.ushort(event.code)
	raw.value = C.int(event.value)

	p.write(pointer.fd, &raw, 1)
}

// emitKey emits a synthesized key event plus its sync report.
func (p *evdevProxy) emitKey(code uint16, value int32) {
	if p.emitted != nil {
		p.emitted(code, value)
	}

	frame := keyFrame(code, value)
	p.write(p.uinputFd, &frame[0], len(frame))
}

// keyFrame is one key event and its sync report.
func keyFrame(code uint16, value int32) [2]C.struct_input_event {
	var frame [2]C.struct_input_event
	frame[0]._type = C.ushort(evdevEventKey)
	frame[0].code = C.ushort(code)
	frame[0].value = C.int(value)
	frame[1]._type = C.ushort(evdevEventSyn)
	frame[1].code = C.ushort(evdevSynReport)

	return frame
}

// write puts count events on one proxy device. A short write means the device
// is gone, and failOpen runs.
func (p *evdevProxy) write(fd C.int, events *C.struct_input_event, count int) {
	if !p.forwarding.Load() {
		return
	}

	written, err := C.neru_evdev_write_events(fd, events, C.int(count))
	if int(written) == count*int(unsafe.Sizeof(C.struct_input_event{})) {
		return
	}

	if err == nil {
		err = fmt.Errorf("%w: %d bytes for %d events", errWaylandEvdevShortWrite, written, count)
	}

	p.failOpen(err)
}

// failOpen gives the keyboards back to the compositor and stops re-emitting
// when a proxy device stops taking writes. Typing works at once. Mode capture
// is lost, so later sessions are refused and the tap uses overlay focus. Only
// a restart brings the proxy back.
func (p *evdevProxy) failOpen(err error) {
	if !p.forwarding.CompareAndSwap(true, false) {
		return
	}

	p.releaseForwarded()

	p.capture.ungrabAll()

	// Keys now go to the compositor too, so end the session. This is safe
	// because only the run goroutine uses the session.
	if p.session != nil {
		close(p.session.ended)
		p.session = nil
		p.capture.endSession()
	}

	if errors.Is(err, errWaylandEvdevProxyGrabbed) {
		p.logger.Error(
			"Another process grabbed a neru proxy device, which a key remapper's device " +
				"auto-detect does; released the keyboards to the compositor so your keys and " +
				"remaps work, mode keyboard capture is off until the daemon restarts. Exclude " +
				"the neru- devices in the remapper's config (docs/guide/linux.md)",
		)

		return
	}

	p.logger.Error(
		"Keyboard proxy write failed; released the keyboards to the compositor, "+
			"mode keyboard capture is off until the daemon restarts",
		zap.Error(err),
	)
}

// releaseForwarded releases on the proxy every key the rule counts as down,
// base keys first, then resets the rule. Without it a key held at fail open
// stays down on the proxy (Hyprland then adds Super to every key).
func (p *evdevProxy) releaseForwarded() {
	var keys, modifiers []uint16

	for code := range uint16(evdevKeyCodeCount) {
		switch {
		case !p.rule.isDown(code):
		case p.capture.modifierName(code) != "":
			modifiers = append(modifiers, code)
		default:
			keys = append(keys, code)
		}
	}

	p.rule = forwardRule{}

	for _, code := range append(keys, modifiers...) {
		frame := keyFrame(code, evdevValueRelease)
		C.neru_evdev_write_events(p.uinputFd, &frame[0], C.int(len(frame)))
	}
}

// forwardWithheld sends a withheld press to the compositor after all, with the
// held modifiers the session also withheld. Each is marked forwarded, so
// repeats and release follow the normal rule.
func (p *evdevProxy) forwardWithheld(code uint16) {
	held := make([]uint16, 0, len(p.global.pressed))

	for pressed := range p.global.pressed {
		if pressed != code && p.capture.modifierName(pressed) != "" && !p.rule.isDown(pressed) {
			held = append(held, pressed)
		}
	}

	// Sorted, so equal modifier sets arrive at the app in the same order.
	slices.Sort(held)

	for _, modifierCode := range held {
		p.rule.seed(modifierCode)
		p.emitKey(modifierCode, evdevValuePress)
	}

	p.rule.seed(code)
	p.emitKey(code, evdevValuePress)
}

// liftHeldModifiers releases on the proxy every modifier the user holds, and
// reports whether any was. Wayland pointer events include held modifiers, so an
// injected click would be modified (footnote 6 of
// docs/contributing/platform-internals.md). Run goroutine only.
func (p *evdevProxy) liftHeldModifiers() bool {
	held := make([]uint16, 0, len(p.global.pressed))

	for pressed := range p.global.pressed {
		if p.capture.modifierName(pressed) != "" && p.rule.isDown(pressed) && !p.lifted[pressed] {
			held = append(held, pressed)
		}
	}

	if len(held) == 0 {
		return false
	}

	slices.Sort(held)

	for _, code := range held {
		p.lifted[code] = true
		p.emitKey(code, evdevValueRelease)
	}

	return true
}

// restoreLiftedModifiers presses again the lifted modifiers the user still
// holds, then taps cancelModifierShortcut so the modifier doesn't read as a
// lone press, a launcher shortcut on KWin, Mutter and Hyprland. Runs on the
// run goroutine.
func (p *evdevProxy) restoreLiftedModifiers() {
	if len(p.lifted) == 0 {
		return
	}

	held := make([]uint16, 0, len(p.lifted))

	for code := range p.lifted {
		if p.rule.isDown(code) {
			held = append(held, code)
		}
	}

	clear(p.lifted)

	if len(held) == 0 {
		return
	}

	slices.Sort(held)

	for _, code := range held {
		p.emitKey(code, evdevValuePress)
	}

	p.cancelModifierShortcut()
}

// LiftHeldModifiers releases the modifiers the user holds on the proxy, so the
// next injected pointer action has only the modifiers it asks for. Reports
// whether any was released. RestoreLiftedModifiers undoes it.
func LiftHeldModifiers() (bool, error) {
	proxy := currentEvdevProxy()
	if proxy == nil || !proxy.forwarding.Load() {
		return false, nil
	}

	var lifted bool

	err := proxy.send(proxyCommand{
		run: func() { lifted = proxy.liftHeldModifiers() },
		ack: make(chan struct{}),
	})

	return lifted, err
}

// RestoreLiftedModifiers presses again the modifiers LiftHeldModifiers
// released that the user still holds.
func RestoreLiftedModifiers() error {
	proxy := currentEvdevProxy()
	if proxy == nil || !proxy.forwarding.Load() {
		return nil
	}

	return proxy.send(proxyCommand{
		run: proxy.restoreLiftedModifiers,
		ack: make(chan struct{}),
	})
}

// currentEvdevProxy returns the proxy if built. It never builds one, since a
// pointer action is no reason to grab the keyboards.
func currentEvdevProxy() *evdevProxy {
	sharedProxyMu.Lock()
	defer sharedProxyMu.Unlock()

	return sharedProxy
}

// ledLoop copies the compositor's LED changes from the proxy keyboard to the
// physical ones. Ends when the proxy keyboard is destroyed.
func (p *evdevProxy) ledLoop() {
	for {
		var event C.struct_input_event

		if C.neru_evdev_read_event(p.uinputFd, &event) <= 0 {
			return
		}

		if uint16(event._type) != evdevEventLed {
			continue
		}

		p.capture.writeToDevices(&event)

		var sync C.struct_input_event
		sync._type = C.ushort(evdevEventSyn)
		p.capture.writeToDevices(&sync)
	}
}
