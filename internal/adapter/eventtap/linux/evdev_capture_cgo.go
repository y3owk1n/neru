// Device layer of the evdev proxy. Finds keyboards in /dev/input, grabs them
// and reads them onto one channel for the run loop.

//go:build linux && cgo

package linux

/*
#include "../../platform/linux/evdev.h"
#include "../../platform/linux/wayland_keymap.h"
*/
import "C"

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.uber.org/zap"
)

type waylandEvdevCapture struct {
	files  []*os.File
	events chan waylandEvdevEvent
	logger *zap.Logger

	// grab is whether devices are opened with EVIOCGRAB. False when there is no
	// uinput device to re-emit through.
	grab bool

	closeOnce sync.Once
	stopCh    chan struct{}
	done      sync.WaitGroup

	deviceMu      sync.Mutex
	inotifyFd     int
	hotplugStopCh chan struct{}
	hotplugOnce   sync.Once
	hotplugWg     sync.WaitGroup

	// xkbState is a C xkb_state from the compositor's keymap, for key names
	// that respect XKB options. It may have no keymap yet, and lookups then
	// fall back to the evdev tables.
	xkbState unsafe.Pointer // *C.neru_xkb_state

	// appliedLayout is the requestedKeyboardLayout last applied to xkbState.
	// Compared by pointer.
	appliedLayout *string

	// devices holds per file state. Access it and files under deviceMu.
	devices map[*os.File]trackedDevice

	// pending lists keyboards found with a key down at construction.
	// startReaders starts their idle waits.
	pending []string

	// pendingPaths lists keyboards with an idle wait running, so overlapping
	// scans start one each. Access it under deviceMu.
	pendingPaths map[string]struct{}

	// sessionActive is whether a mode session captures keys. yielded counts the
	// yields running per path, and sessions are refused while it has any. Both
	// are accessed under deviceMu, so releaseIfIdle and beginSession can't
	// interleave.
	sessionActive bool
	yielded       map[string]int

	// sessionLost tells the run goroutine to end any session, since a new
	// keyboard was yielded and its keys go to the compositor.
	sessionLost chan struct{}

	// pointer is the uinput mouse that re-emits a grabbed keyboard's motion
	// and buttons, nil until needed. Created under deviceMu, read without it
	// by the run goroutine.
	pointer atomic.Pointer[pointerProxy]
}

// pointerProxy is the pointer half of the proxy, by its uinput fd.
type pointerProxy struct {
	fd C.int
}

type trackedDevice struct {
	// virtual is whether the device is another process's uinput keyboard, such
	// as a remapper's output. yieldPhysicalKeyboards skips these.
	virtual bool

	// released is set when yieldDevice let go of the file, so the reader's exit
	// isn't treated as a vanished device.
	released bool
}

// newWaylandEvdevCapture opens every keyboard under /dev/input, grabbing each
// once no key on it is down if grab is set. Devices a remapper (kanata, keyd)
// holds are skipped and its output is grabbed.
func newWaylandEvdevCapture(logger *zap.Logger, grab bool) (*waylandEvdevCapture, error) {
	paths, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return nil, err
	}

	capture := &waylandEvdevCapture{
		files:        make([]*os.File, 0, len(paths)),
		devices:      make(map[*os.File]trackedDevice),
		pendingPaths: make(map[string]struct{}),
		yielded:      make(map[string]int),
		sessionLost:  make(chan struct{}, 1),
		events:       make(chan waylandEvdevEvent, waylandEvdevEventBufferSize),
		logger:       logger,
		grab:         grab,
		stopCh:       make(chan struct{}),
		inotifyFd:    -1,
	}

	for _, path := range paths {
		if _, outcome := capture.addDeviceLocked(path); outcome == deviceBusy {
			capture.pending = append(capture.pending, path)
		}
	}

	if len(capture.files) == 0 && len(capture.pending) == 0 {
		logger.Warn(
			"No keyboard /dev/input/event* devices could be opened initially; "+
				"hotplug watcher will monitor for newly connected keyboard devices",
			zap.Int("total_event_devices", len(paths)),
		)
	} else {
		logger.Debug(
			"Evdev capture created",
			zap.Int("keyboard_devices", len(capture.files)),
			zap.Int("keyboards_with_a_key_down", len(capture.pending)),
			zap.Int("total_event_devices", len(paths)),
			zap.Bool("grabbed", grab),
		)
	}

	return capture, nil
}

func (capture *waylandEvdevCapture) Close() {
	if capture == nil {
		return
	}

	capture.closeOnce.Do(func() {
		close(capture.stopCh)

		capture.stopHotplugWatcher()

		capture.deviceMu.Lock()
		for _, file := range capture.files {
			if capture.grab {
				C.neru_evdev_grab(C.int(file.Fd()), 0)
			}

			_ = file.Close()
		}

		capture.files = nil

		if pointer := capture.pointer.Swap(nil); pointer != nil {
			C.neru_uinput_destroy(pointer.fd)
		}

		capture.deviceMu.Unlock()

		// Wait for every reader so none sends on events after it closes.
		capture.done.Wait()

		close(capture.events)

		if capture.xkbState != nil {
			C.neru_xkb_state_destroy((*C.neru_xkb_state)(capture.xkbState))
			capture.xkbState = nil
		}

		if capture.logger != nil {
			capture.logger.Debug("Evdev capture closed")
		}
	})
}

// deviceOutcome is the result of addDeviceLocked.
type deviceOutcome int

const (
	// deviceSkipped is not a keyboard to read, already tracked, or owned by
	// another grabber.
	deviceSkipped deviceOutcome = iota
	// deviceAdopted is now tracked, and grabbed if the capture grabs.
	deviceAdopted
	// deviceBusy has a key down, so it isn't grabbed yet. libinput drops a
	// release that arrives on the proxy for a press on the physical device
	// (ADR 0014). waitIdle grabs it later.
	deviceBusy
)

// addDeviceLocked opens path and keeps it if it is a keyboard to read with no
// key down. Caller holds deviceMu, or is the constructor.
func (capture *waylandEvdevCapture) addDeviceLocked(path string) (*os.File, deviceOutcome) {
	// Read write so LED changes can be written back. Fall back to read only.
	file, openErr := os.OpenFile(path, os.O_RDWR, 0)
	if openErr != nil {
		file, openErr = os.Open(path)
	}

	if openErr != nil {
		return nil, deviceSkipped
	}

	descriptor := C.int(file.Fd())

	if reason := skipReason(descriptor); reason != "" {
		_ = file.Close()

		if capture.logger != nil {
			capture.logger.Debug(
				"Input device is not a keyboard to capture",
				zap.String("device", path),
				zap.String("reason", reason),
			)
		}

		return nil, deviceSkipped
	}

	for _, tracked := range capture.files {
		if tracked.Name() == path {
			_ = file.Close()

			return nil, deviceSkipped
		}
	}

	if capture.grab {
		if C.neru_evdev_grab(descriptor, 1) != 0 {
			// Owned by another grabber, likely a remapper. Debug level, since its
			// output device gets captured.
			if capture.logger != nil {
				capture.logger.Debug(
					"Keyboard device refused the grab; leaving it to its owner",
					zap.String("device", path),
				)
			}

			_ = file.Close()

			return nil, deviceSkipped
		}

		// Keep a keyboard with relative motion only if the pointer proxy exists.
		// Checked after the grab so a keyboard owned elsewhere creates no proxy.
		if C.neru_evdev_has_rel_axes(descriptor) != 0 && !capture.ensurePointerProxyLocked(path) {
			C.neru_evdev_grab(descriptor, 0)
			_ = file.Close()

			return nil, deviceSkipped
		}

		// Checked under the grab so no press slips in. With a key down, ungrab
		// so its release goes to the compositor like the press did.
		held, heldErr := keysHeld(descriptor)
		if held || heldErr != nil {
			C.neru_evdev_grab(descriptor, 0)
			_ = file.Close()

			return nil, deviceBusy
		}
	}

	capture.files = append(capture.files, file)
	capture.devices[file] = trackedDevice{virtual: isVirtualInputNode(sysfsRoot, path)}

	return file, deviceAdopted
}

// ensurePointerProxyLocked creates the pointer proxy if missing and reports
// whether one exists. Caller holds deviceMu.
func (capture *waylandEvdevCapture) ensurePointerProxyLocked(path string) bool {
	if capture.pointer.Load() != nil {
		return true
	}

	var pointerFd C.int = -1

	created, errno := C.neru_uinput_create_proxy_pointer(&pointerFd)
	if created == 0 {
		if capture.logger != nil {
			capture.logger.Warn(
				"Keyboard reports pointer motion and the pointer proxy could not be created; "+
					"leaving it to the compositor, so its keys are not captured",
				zap.String("device", path),
				zap.Error(errno),
			)
		}

		return false
	}

	capture.pointer.Store(&pointerProxy{fd: pointerFd})

	if capture.logger != nil {
		capture.logger.Info(
			"Evdev pointer proxy created for a keyboard that reports pointer motion",
		)
	}

	return true
}

// skipReason says why descriptor is not a keyboard to capture, or returns "".
// For the log, and never the device name. It also checks the vendor ID, so
// Neru's devices are skipped even without a name.
func skipReason(descriptor C.int) string {
	var deviceName [waylandEvdevDeviceNameSize]C.char
	if C.neru_evdev_get_name(descriptor, &deviceName[0], waylandEvdevDeviceNameSize) <= 0 {
		deviceName[0] = 0
	}

	name := C.GoString(&deviceName[0])

	switch {
	case C.neru_evdev_is_keyboard(descriptor) == 0:
		return "no keyboard keys"
	case touchSurface(descriptor):
		return "touch or tablet axes"
	case C.neru_evdev_is_neru_device(descriptor) != 0 || isNeruInjectionDevice(name):
		return "neru's own device"
	}

	return ""
}

// touchSurface reports whether fd has position axes. False if they can't be
// read.
func touchSurface(fd C.int) bool {
	var bits C.ulong

	if C.neru_evdev_get_abs_bits(fd, &bits, C.size_t(unsafe.Sizeof(bits))) != 0 {
		return false
	}

	return hasPointerAxes(uint64(bits))
}

// keysHeld reports whether any key is down on fd. An error means the device is
// gone.
func keysHeld(fd C.int) (bool, error) {
	var bits [evdevKeyCodeCount / evdevBitsPerWord]C.ulong

	result, err := C.neru_evdev_get_key_state(fd, &bits[0], C.size_t(unsafe.Sizeof(bits)))
	if result != 0 {
		return false, err
	}

	for _, word := range bits {
		if word != 0 {
			return true, nil
		}
	}

	return false, nil
}

// startReaders starts a reader per keyboard, the idle waits and the hotplug
// watcher. If the scan found a remapper output, its remapper may still be
// starting, so the physical keyboards are yielded to it.
func (capture *waylandEvdevCapture) startReaders() {
	capture.deviceMu.Lock()

	virtual := false

	for _, file := range capture.files {
		capture.startReader(file)

		virtual = virtual || capture.devices[file].virtual
	}

	for _, path := range capture.pending {
		capture.grabWhenIdleLocked(path)
	}

	capture.pending = nil
	capture.deviceMu.Unlock()

	if virtual {
		capture.yieldPhysicalKeyboards()
	}

	capture.startHotplugWatcher()
}

// grabWhenIdleLocked starts an idle wait for a busy keyboard, unless one is
// running. Caller holds deviceMu.
func (capture *waylandEvdevCapture) grabWhenIdleLocked(path string) {
	if _, waiting := capture.pendingPaths[path]; waiting {
		return
	}

	capture.pendingPaths[path] = struct{}{}

	if capture.logger != nil {
		capture.logger.Info(
			"Keyboard has a key down; holding it once the key is released",
			zap.String("device", path),
		)
	}

	go capture.waitIdle(path)
}

// waitIdle adopts path once no key is down on it. waitDone runs before adopt,
// since adopt may start a new wait that a deferred cleanup would erase.
func (capture *waylandEvdevCapture) waitIdle(path string) {
	idle := capture.pollUntilIdle(path)

	capture.waitDone(path)

	if idle {
		capture.adopt(path, "its key came up")
	}
}

// pollUntilIdle polls key state until no key is down on path. Polling reads no
// events, so the owner loses none. False means the device is gone or the
// capture is closing.
func (capture *waylandEvdevCapture) pollUntilIdle(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}

	defer func() { _ = file.Close() }()

	descriptor := C.int(file.Fd())

	ticker := time.NewTicker(waylandEvdevIdlePollInterval)
	defer ticker.Stop()

	for {
		held, err := keysHeld(descriptor)
		if err != nil {
			return false
		}

		if !held {
			return true
		}

		select {
		case <-capture.stopCh:
			return false
		case <-ticker.C:
		}
	}
}

// waitDone forgets the wait on path.
func (capture *waylandEvdevCapture) waitDone(path string) {
	capture.deviceMu.Lock()
	delete(capture.pendingPaths, path)
	capture.deviceMu.Unlock()
}

// pendingCount is how many keyboards wait to go idle.
func (capture *waylandEvdevCapture) pendingCount() int {
	if capture == nil {
		return 0
	}

	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	return len(capture.pendingPaths)
}

func (capture *waylandEvdevCapture) startReader(file *os.File) {
	capture.done.Add(1)
	go capture.readLoop(file)
}

// readLoop sends every device event to the proxy, blocking, since a dropped
// event on a grabbed device is a lost key. It tracks held keys so releaseHeld
// can release them if the device vanishes, for example across suspend.
func (capture *waylandEvdevCapture) readLoop(file *os.File) {
	defer capture.done.Done()

	descriptor := C.int(file.Fd())
	held := make(map[uint16]struct{})

	for {
		var inputEvent C.struct_input_event

		readResult := C.neru_evdev_read_event(descriptor, &inputEvent)
		if readResult <= 0 {
			if capture.logger != nil {
				capture.logger.Debug(
					"Evdev reader exiting",
					zap.String("device", file.Name()),
					zap.Int("read_result", int(readResult)),
				)
			}

			// Disconnected. Untrack it so no LED write hits a stale fd.
			capture.deviceMu.Lock()
			device := capture.devices[file]
			capture.removeFileLocked(file)
			remapperRunning := capture.remapperRunningLocked()
			capture.deviceMu.Unlock()
			_ = file.Close()

			capture.releaseHeld(held)

			// A vanished remapper output frees its keyboards, so rescan. Skip it
			// for a device we yielded, and for a physical keyboard while a
			// remapper runs, since the scan could take a keyboard it wants.
			if device.released || (!device.virtual && remapperRunning) {
				return
			}

			select {
			case <-capture.stopCh:
			default:
				go capture.rescan()
			}

			return
		}

		event := waylandEvdevEvent{
			eventType: uint16(inputEvent._type),
			code:      uint16(inputEvent.code),
			value:     int32(inputEvent.value),
		}

		if event.eventType == evdevEventKey {
			switch event.value {
			case evdevValuePress:
				held[event.code] = struct{}{}
			case evdevValueRelease:
				delete(held, event.code)
			}
		}

		select {
		case capture.events <- event:
		case <-capture.stopCh:
			return
		}
	}
}

// releaseHeld sends a release for each key a vanished device had down, then a
// sync report.
func (capture *waylandEvdevCapture) releaseHeld(held map[uint16]struct{}) {
	if len(held) == 0 {
		return
	}

	events := make([]waylandEvdevEvent, 0, len(held)+1)
	for _, code := range slices.Sorted(maps.Keys(held)) {
		events = append(
			events,
			waylandEvdevEvent{eventType: evdevEventKey, code: code, value: evdevValueRelease},
		)
	}

	events = append(events, waylandEvdevEvent{eventType: evdevEventSyn, code: evdevSynReport})

	for _, event := range events {
		select {
		case capture.events <- event:
		case <-capture.stopCh:
			return
		}
	}
}

// removeFileLocked untracks file. Caller holds deviceMu.
func (capture *waylandEvdevCapture) removeFileLocked(file *os.File) {
	delete(capture.devices, file)

	for i, f := range capture.files {
		if f == file {
			capture.files = append(capture.files[:i], capture.files[i+1:]...)

			return
		}
	}
}

// yieldPhysicalKeyboards lets go of every physical keyboard for a remapper
// whose output just appeared, and takes back any left unclaimed. Any uinput
// keyboard triggers this. No keyboard is yielded during a session, and
// beginSession refuses while yielded.
func (capture *waylandEvdevCapture) yieldPhysicalKeyboards() {
	capture.deviceMu.Lock()

	if !capture.grab {
		capture.deviceMu.Unlock()

		return
	}

	yielded := make([]*os.File, 0, len(capture.files))

	for _, file := range capture.files {
		device := capture.devices[file]
		if device.virtual || device.released {
			continue
		}

		device.released = true
		capture.devices[file] = device
		yielded = append(yielded, file)
	}

	capture.deviceMu.Unlock()

	if len(yielded) == 0 {
		return
	}

	if capture.logger != nil {
		capture.logger.Info(
			"Yielding physical keyboards to a remapper that just started",
			zap.Int("keyboards", len(yielded)),
		)
	}

	for _, file := range yielded {
		go capture.yieldDevice(file)
	}
}

// yieldNewKeyboard leaves a new physical keyboard to a running remapper for the
// grace, and reports whether it did. Kanata does not retry a refused grab
// (ADR 0014).
func (capture *waylandEvdevCapture) yieldNewKeyboard(path string) bool {
	if isVirtualInputNode(sysfsRoot, path) {
		return false
	}

	capture.deviceMu.Lock()

	if !capture.grab || !capture.remapperRunningLocked() {
		capture.deviceMu.Unlock()

		return false
	}

	capture.yielded[path]++

	select {
	case capture.sessionLost <- struct{}{}:
	default:
	}

	capture.deviceMu.Unlock()

	if capture.logger != nil {
		capture.logger.Info(
			"Leaving a new keyboard to the running remapper",
			zap.String("device", path),
		)
	}

	go capture.takeBack(path)

	return true
}

// remapperRunningLocked reports whether a remapper's output is captured. Any
// uinput keyboard counts. Caller holds deviceMu.
func (capture *waylandEvdevCapture) remapperRunningLocked() bool {
	for _, device := range capture.devices {
		if device.virtual {
			return true
		}
	}

	return false
}

// isKeyboardNode reports whether path is a keyboard to capture.
func isKeyboardNode(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}

	defer func() { _ = file.Close() }()

	return skipReason(C.int(file.Fd())) == ""
}

// takeBack ends a yield after the grace and adopts the keyboard if still free.
// Only the last yield on a path adopts, so an older one can't cut it short.
func (capture *waylandEvdevCapture) takeBack(path string) {
	select {
	case <-capture.stopCh:
		return
	case <-time.After(waylandEvdevYieldGrace):
	}

	capture.deviceMu.Lock()

	if capture.yielded[path] > 1 {
		capture.yielded[path]--
		capture.deviceMu.Unlock()

		return
	}

	capture.deviceMu.Unlock()

	capture.adopt(path, "the remapper left it")

	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	capture.yielded[path]--
	if capture.yielded[path] == 0 {
		delete(capture.yielded, path)
	}
}

// beginSession marks a mode session active. It fails while a keyboard is
// yielded, since its keys would go to the focused app.
func (capture *waylandEvdevCapture) beginSession() error {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	if len(capture.yielded) > 0 {
		return errWaylandEvdevYielded
	}

	capture.sessionActive = true

	return nil
}

// yielding reports whether any keyboard is yielded.
func (capture *waylandEvdevCapture) yielding() bool {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	return len(capture.yielded) > 0
}

func (capture *waylandEvdevCapture) endSession() {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	capture.sessionActive = false
}

// yieldDevice lets go of a keyboard once no key is down and no session is
// active, so no forwarded press loses its release (ADR 0014). The revoke wakes
// the reader with ENODEV. After the grace it is adopted again if still free.
func (capture *waylandEvdevCapture) yieldDevice(file *os.File) {
	ticker := time.NewTicker(waylandEvdevIdlePollInterval)
	defer ticker.Stop()

	for {
		released, gone := capture.releaseIfIdle(file)
		if gone {
			return
		}

		if released {
			break
		}

		select {
		case <-capture.stopCh:
			return
		case <-ticker.C:
		}
	}

	capture.takeBack(file.Name())
}

// releaseIfIdle ungrabs and revokes file if no key is down and no session is
// active. Returns (released, gone). Holding deviceMu keeps the reader from
// closing the fd under the ioctl and keeps beginSession out.
func (capture *waylandEvdevCapture) releaseIfIdle(file *os.File) (bool, bool) {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	if _, tracked := capture.devices[file]; !tracked {
		return false, true
	}

	if capture.sessionActive {
		return false, false
	}

	descriptor := C.int(file.Fd())

	held, err := keysHeld(descriptor)
	if err != nil {
		return false, true
	}

	if held {
		return false, false
	}

	C.neru_evdev_grab(descriptor, 0)
	C.neru_evdev_revoke(descriptor)
	capture.yielded[file.Name()]++

	return true, false
}

// ungrabAll gives every device back to the compositor and stops grabbing new
// ones. Used when there is nothing to re-emit through.
func (capture *waylandEvdevCapture) ungrabAll() {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	if !capture.grab {
		return
	}

	capture.grab = false

	for _, file := range capture.files {
		C.neru_evdev_grab(C.int(file.Fd()), 0)
	}
}

func (capture *waylandEvdevCapture) deviceCount() int {
	if capture == nil {
		return 0
	}

	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	return len(capture.files)
}

// writeToDevices writes one event to every captured device, to pass LED
// changes on to the physical keyboards.
func (capture *waylandEvdevCapture) writeToDevices(event *C.struct_input_event) {
	capture.deviceMu.Lock()
	defer capture.deviceMu.Unlock()

	for _, file := range capture.files {
		C.neru_evdev_write_event(C.int(file.Fd()), event)
	}
}
