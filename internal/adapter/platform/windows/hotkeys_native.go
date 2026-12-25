//go:build windows

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.uber.org/zap"
)

// Global hotkey registration via RegisterHotKey on a dedicated message thread.
// Does not parse Neru config bindings.
const (
	wmHotkey = 0x0312

	// modNoRepeat is MOD_NOREPEAT, one WM_HOTKEY per press with no autorepeat.
	// The release watcher reports the hold, like the macOS tap.
	modNoRepeat = 0x4000

	// maxHotkeyID is the highest id RegisterHotKey allows an app. The ones
	// above belong to shared DLLs.
	maxHotkeyID = 0xBFFF

	hotkeyPollInterval   = 10 * time.Millisecond
	hotkeyThreadReadyTTL = 2 * time.Second
)

var (
	errHotkeyCallbackNil    = errors.New("hotkey callback is nil")
	errHotkeyThreadNotReady = errors.New("hotkey message thread not ready")
)

type hotkeyRegistration struct {
	id         int
	keyString  string
	modifiers  uint32
	virtualKey uint32
}

// hotkeyCallbacks fires press on WM_HOTKEY and release (nil for Register) once
// the key reads up.
type hotkeyCallbacks struct {
	press   func()
	release func()
}

type hotkeyRegisterRequest struct {
	keyString  string
	modifiers  uint32
	virtualKey uint32
	callbacks  hotkeyCallbacks
	resp       chan hotkeyRegisterResponse
}

type hotkeyRegisterResponse struct {
	id  int
	err error
}

type hotkeyUnregisterRequest struct {
	id int
}

// hotkeyHold is one press's release watcher. released is set when the key
// reads up, and done closes after the release callback runs or the watcher
// stops. A WM_HOTKEY between the two is a new press and waits on done, so the
// stale release can't cancel the repeat the new press starts.
type hotkeyHold struct {
	stop     chan struct{}
	done     chan struct{}
	released atomic.Bool
}

// HotkeyRegistry manages RegisterHotKey bindings on a dedicated message thread.
type HotkeyRegistry struct {
	mu        sync.Mutex
	callbacks map[int]hotkeyCallbacks
	// held maps registry id to the release watcher of each held hotkey. A
	// WM_HOTKEY for an id in here is the key still held and fires nothing.
	held map[int]*hotkeyHold
	// keyDown reports whether a virtual key is down. Tests replace
	// GetAsyncKeyState here.
	keyDown      func(vk uint32) bool
	threadDone   chan struct{}
	threadStop   chan struct{}
	registered   map[int]hotkeyRegistration
	nextID       int
	registerCh   chan hotkeyRegisterRequest
	unregisterCh chan hotkeyUnregisterRequest
	threadReady  chan struct{}
	logger       *zap.Logger
}

var (
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procPeekMessageW     = user32.NewProc("PeekMessageW")

	globalHotkeyRegistry *HotkeyRegistry
	globalHotkeyOnce     sync.Once
)

// GlobalHotkeyRegistry returns the process-wide hotkey registry.
//
// The error matches other platforms. It's always nil on Windows.
func GlobalHotkeyRegistry() (*HotkeyRegistry, error) {
	globalHotkeyOnce.Do(func() {
		registry := &HotkeyRegistry{
			callbacks:    make(map[int]hotkeyCallbacks),
			held:         make(map[int]*hotkeyHold),
			keyDown:      isVirtualKeyDown,
			registered:   make(map[int]hotkeyRegistration),
			threadStop:   make(chan struct{}),
			threadDone:   make(chan struct{}),
			registerCh:   make(chan hotkeyRegisterRequest),
			unregisterCh: make(chan hotkeyUnregisterRequest),
			threadReady:  make(chan struct{}),
			nextID:       1,
			logger:       zap.NewNop(),
		}

		registry.start()

		globalHotkeyRegistry = registry
	})

	return globalHotkeyRegistry, nil
}

// SetHotkeyRegistryLogger attaches a logger for hotkey diagnostics.
func (r *HotkeyRegistry) SetHotkeyRegistryLogger(logger *zap.Logger) {
	if r == nil {
		return
	}

	if logger == nil {
		logger = zap.NewNop()
	}

	r.logger = logger.Named("hotkeys.win32")
}

// Register binds a hotkey string to a callback and returns a registry id.
func (r *HotkeyRegistry) Register(keyString string, callback func()) (int, error) {
	return r.RegisterWithRelease(keyString, callback, nil)
}

// RegisterWithRelease binds a hotkey string to a press callback and an optional
// release callback, and returns a registry id.
//
// RegisterHotKey reports only the press, so the release comes from polling
// GetAsyncKeyState every hotkeyPollInterval until the key reads up. The poll
// runs only while a hotkey is held. A permanent WH_KEYBOARD_LL hook would sit
// on every keystroke while idle.
func (r *HotkeyRegistry) RegisterWithRelease(keyString string, press, release func()) (int, error) {
	if press == nil {
		return 0, errHotkeyCallbackNil
	}

	mods, virtualKey, err := ParseHotkeyString(keyString)
	if err != nil {
		return 0, err
	}

	select {
	case <-r.threadReady:
	case <-time.After(hotkeyThreadReadyTTL):
		return 0, errHotkeyThreadNotReady
	}

	resp := make(chan hotkeyRegisterResponse, 1)
	r.registerCh <- hotkeyRegisterRequest{
		keyString:  keyString,
		modifiers:  mods,
		virtualKey: virtualKey,
		callbacks:  hotkeyCallbacks{press: press, release: release},
		resp:       resp,
	}

	result := <-resp

	return result.id, result.err
}

// Unregister removes a previously registered hotkey id.
func (r *HotkeyRegistry) Unregister(hotkeyID int) {
	r.unregisterCh <- hotkeyUnregisterRequest{id: hotkeyID}
}

// UnregisterAll removes all hotkeys.
func (r *HotkeyRegistry) UnregisterAll() {
	r.mu.Lock()

	ids := make([]int, 0, len(r.registered))
	for id := range r.registered {
		ids = append(ids, id)
	}
	r.mu.Unlock()

	for _, id := range ids {
		r.Unregister(id)
	}
}

func (r *HotkeyRegistry) start() {
	go r.messageLoop()
}

func (r *HotkeyRegistry) messageLoop() {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()
	defer close(r.threadDone)

	close(r.threadReady)
	r.logger.Debug("Hotkey message thread started")

	var message msg
	for {
		r.drainPendingOps()

		ret, _, _ := procPeekMessageW.Call(
			uintptr(unsafe.Pointer(&message)),
			0,
			0,
			0,
			pmRemove,
		)
		if ret != 0 {
			if message.message == wmQuit {
				return
			}

			if message.message == wmHotkey {
				r.handleHotkeyMessage(int(message.wParam))

				continue
			}

			discardCall(procTranslateMessage.Call(uintptr(unsafe.Pointer(&message))))
			discardCall(procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message))))

			continue
		}

		select {
		case req := <-r.registerCh:
			r.handleRegister(req)
		case req := <-r.unregisterCh:
			r.handleUnregister(req)
		case <-r.threadStop:
			return
		case <-time.After(hotkeyPollInterval):
		}
	}
}

func (r *HotkeyRegistry) drainPendingOps() {
	for {
		select {
		case req := <-r.registerCh:
			r.handleRegister(req)
		case req := <-r.unregisterCh:
			r.handleUnregister(req)
		case <-r.threadStop:
			return
		default:
			return
		}
	}
}

// takeID returns the next free id, starting over after maxHotkeyID. An id is
// not reused right away, since a WM_HOTKEY for it may still be queued. Caller
// must hold r.mu.
func (r *HotkeyRegistry) takeID() int {
	for {
		hotkeyID := r.nextID

		r.nextID++
		if r.nextID > maxHotkeyID {
			r.nextID = 1
		}

		if _, taken := r.registered[hotkeyID]; !taken {
			return hotkeyID
		}
	}
}

func (r *HotkeyRegistry) handleRegister(req hotkeyRegisterRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()

	hotkeyID := r.takeID()

	// NULL hwnd posts WM_HOTKEY to this thread. UnregisterHotKey must match.
	ret, _, regErr := procRegisterHotKey.Call(
		0,
		uintptr(hotkeyID),
		uintptr(req.modifiers|modNoRepeat),
		uintptr(req.virtualKey),
	)
	if ret == 0 {
		req.resp <- hotkeyRegisterResponse{
			err: fmt.Errorf("RegisterHotKey %q (modifiers %#x, virtual key %#x): %w",
				req.keyString, req.modifiers, req.virtualKey, regErr),
		}

		return
	}

	r.callbacks[hotkeyID] = req.callbacks
	r.registered[hotkeyID] = hotkeyRegistration{
		id:         hotkeyID,
		keyString:  req.keyString,
		modifiers:  req.modifiers,
		virtualKey: req.virtualKey,
	}

	r.logger.Debug(
		"Hotkey registered with the system",
		zap.String("key", req.keyString),
		zap.Int("id", hotkeyID),
		zap.Uint32("modifiers", req.modifiers),
		zap.Uint32("virtual_key", req.virtualKey),
	)

	req.resp <- hotkeyRegisterResponse{id: hotkeyID}
}

func (r *HotkeyRegistry) handleUnregister(req hotkeyUnregisterRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()

	discardCall(procUnregisterHotKey.Call(0, uintptr(req.id)))
	delete(r.callbacks, req.id)
	delete(r.registered, req.id)

	// No release owed. The binder stops every repeat before unregistering.
	if hold, held := r.held[req.id]; held {
		close(hold.stop)
		delete(r.held, req.id)
	}
}

func (r *HotkeyRegistry) handleHotkeyMessage(hotkeyID int) {
	r.mu.Lock()
	reg, hasReg := r.registered[hotkeyID]
	callbacks := r.callbacks[hotkeyID]
	previous, held := r.held[hotkeyID]
	r.mu.Unlock()

	if !hasReg {
		r.logger.Warn("WM_HOTKEY received for unknown id", zap.Int("id", hotkeyID))

		return
	}

	r.logger.Debug(
		"WM_HOTKEY received",
		zap.String("key", reg.keyString),
		zap.Int("id", hotkeyID),
	)

	if held {
		// Still held from the first press. An autorepeat MOD_NOREPEAT missed.
		if !previous.released.Load() {
			return
		}

		// Pressed again while the release was being delivered. Let the
		// release land first.
		<-previous.done
	}

	var hold *hotkeyHold

	if callbacks.release != nil {
		hold = &hotkeyHold{stop: make(chan struct{}), done: make(chan struct{})}

		r.mu.Lock()
		r.held[hotkeyID] = hold
		r.mu.Unlock()
	}

	callbacks.press()

	if hold != nil {
		go r.watchRelease(hotkeyID, reg.virtualKey, hold, callbacks.release)
	}
}

// watchRelease polls the key every hotkeyPollInterval and fires release once
// it's up, unless the hold is stopped first by an unregister.
func (r *HotkeyRegistry) watchRelease(
	hotkeyID int,
	virtualKey uint32,
	hold *hotkeyHold,
	release func(),
) {
	defer close(hold.done)

	ticker := time.NewTicker(hotkeyPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-hold.stop:
			return
		case <-ticker.C:
		}

		if r.keyDown(virtualKey) {
			continue
		}

		hold.released.Store(true)
		release()

		r.mu.Lock()
		if r.held[hotkeyID] == hold {
			delete(r.held, hotkeyID)
		}
		r.mu.Unlock()

		return
	}
}
