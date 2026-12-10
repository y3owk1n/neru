//go:build darwin

package darwin

/*
#include "eventtap.h"
#include "theme.h"
#include "appwatcher.h"
#include "accessibility.h"
#include <stdlib.h>

extern void hotkeyCallbackBridge(int hotkeyId, int eventKind, void* userData);
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"go.uber.org/zap"
)

var (
	appWatcherSlot     cgoSlot[AppWatcherInterface]
	mcDetectionEnabled atomic.Bool
)

// HotkeyEventKind describes whether a global hotkey was pressed or released.
type HotkeyEventKind int

const (
	// HotkeyEventPressed is emitted when a registered hotkey is pressed.
	HotkeyEventPressed HotkeyEventKind = 1
	// HotkeyEventReleased is emitted when a registered hotkey is released.
	HotkeyEventReleased HotkeyEventKind = 2
)

// HotkeyHandler defines the signature for hotkey event handlers.
type HotkeyHandler func(hotkeyID int, eventKind HotkeyEventKind)

var hotkeyHandlerSlot cgoSlot[HotkeyHandler]

// SetHotkeyHandler sets the global hotkey event handler.
func SetHotkeyHandler(handler HotkeyHandler) {
	hotkeyHandlerSlot.Set(handler)
}

// CreateHotkeyTap registers a global hotkey on the shared hotkey CGEventTap.
// Returns a handle to pass to DestroyHotkeyTap, or nil on failure.
func CreateHotkeyTap(hotkeyID, keyCode, modifiers int) unsafe.Pointer {
	return unsafe.Pointer(C.NeruCreateHotkeyTap(
		C.int(hotkeyID),
		C.int(keyCode),
		C.int(modifiers),
		C.HotkeyTapCallback(C.hotkeyCallbackBridge),
		nil,
	))
}

// DestroyHotkeyTap unregisters a hotkey previously registered by CreateHotkeyTap.
func DestroyHotkeyTap(tap unsafe.Pointer) {
	if tap == nil {
		return
	}
	C.NeruDestroyHotkeyTap(C.HotkeyTapRef(tap))
}

// ParseKeyString parses a key string into a key code and modifiers on macOS.
func ParseKeyString(keyString string) (int, int, bool) {
	cKeyString := C.CString(keyString)
	defer C.free(unsafe.Pointer(cKeyString))

	var keyCode C.int
	var modifiers C.int
	result := C.NeruParseKeyString(cKeyString, &keyCode, &modifiers)

	return int(keyCode), int(modifiers), result == 1
}

// SpecialKeyName returns the event tap's name for a key code ("Return", "F1"),
// or "" for an unnamed key. Lets tests pin the tap's spelling.
func SpecialKeyName(keyCode uint16) string {
	cName := C.NeruCopySpecialKeyName(C.int(keyCode))
	if cName == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cName))

	return C.GoString(cName)
}

// ChordKeyName returns the event tap's name for the key of a Cmd, Alt or Ctrl
// chord ("k", "0", "Return"), or "" when it has none. Lets tests pin the
// tap's spelling.
func ChordKeyName(keyCode uint16) string {
	cName := C.NeruCopyChordKeyName(C.int(keyCode))
	if cName == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cName))

	return C.GoString(cName)
}

// ChordLookupHas reports whether a Ctrl chord on keyCode finds binding in a
// lookup the event tap builds. sharedNamesToo builds it as the passthrough lookups
// do. Lets tests pin the lookup.
func ChordLookupHas(binding string, keyCode uint16, sharedNamesToo bool) bool {
	cBinding := C.CString(binding)
	defer C.free(unsafe.Pointer(cBinding))

	shared := C.int(0)
	if sharedNamesToo {
		shared = 1
	}

	return C.NeruChordLookupHas(cBinding, C.int(keyCode), shared) != 0
}

//export hotkeyCallbackBridge
func hotkeyCallbackBridge(hotkeyID C.int, eventKind C.int, _ unsafe.Pointer) {
	id := int(hotkeyID)
	kind := HotkeyEventKind(eventKind)
	hotkeyHandlerSlot.withValid(func(handler HotkeyHandler) {
		handler(id, kind)
	})
}

// SetAppWatcher configures the application watcher implementation.
func SetAppWatcher(watcher AppWatcherInterface) {
	log := getLogger()
	log.Debug("Setting app watcher")

	appWatcherSlot.Set(watcher)
}

// SetDetectMissionControlEnabled enables or disables Mission Control detection.
// Disabled means no timer, window scans, or callbacks in the ObjC layer.
func SetDetectMissionControlEnabled(enabled bool) {
	mcDetectionEnabled.Store(enabled)
	C.NeruSetDetectMissionControlEnabled(C.bool(enabled))
}

// StartAppWatcher begins monitoring application lifecycle events.
func StartAppWatcher() {
	log := getLogger()
	log.Debug("Starting app watcher")
	C.NeruStartAppWatcher()
}

// StopAppWatcher ceases monitoring application lifecycle events.
func StopAppWatcher() {
	log := getLogger()
	log.Debug("Stopping app watcher")
	C.NeruStopAppWatcher()
}

func dispatchAppWatcherAppEvent(
	handlerName, forwardMsg string,
	appName, bundleID *C.char,
	forward func(AppWatcherInterface, string, string),
) {
	log := getLogger()

	appWatcherSlot.withValid(func(watcher AppWatcherInterface) {
		name := C.GoString(appName)
		bundleIDValue := C.GoString(bundleID)
		log.Debug(forwardMsg,
			zap.String("handler", handlerName),
			zap.String("app_name", name),
			zap.String("bundle_id", bundleIDValue))
		forward(watcher, name, bundleIDValue)
	})
}

func dispatchAppWatcherVoidEvent(
	handlerName, forwardMsg string,
	async bool,
	forward func(AppWatcherInterface),
) {
	log := getLogger()

	dispatch := func(watcher AppWatcherInterface) {
		log.Debug(forwardMsg, zap.String("handler", handlerName))
		forward(watcher)
	}

	if async {
		appWatcherSlot.withValidAsync(dispatch)

		return
	}

	appWatcherSlot.withValid(dispatch)
}

//export handleAppLaunch
func handleAppLaunch(appName *C.char, bundleID *C.char) {
	dispatchAppWatcherAppEvent("handleAppLaunch", "Forwarding app launch event", appName, bundleID,
		func(w AppWatcherInterface, name, id string) { w.HandleLaunch(name, id) })
}

//export handleAppTerminate
func handleAppTerminate(appName *C.char, bundleID *C.char) {
	dispatchAppWatcherAppEvent(
		"handleAppTerminate",
		"Forwarding app termination event",
		appName,
		bundleID,
		func(w AppWatcherInterface, name, id string) { w.HandleTerminate(name, id) },
	)
}

//export handleAppActivate
func handleAppActivate(appName *C.char, bundleID *C.char) {
	dispatchAppWatcherAppEvent(
		"handleAppActivate",
		"Forwarding app activation event",
		appName,
		bundleID,
		func(w AppWatcherInterface, name, id string) { w.HandleActivate(name, id) },
	)
}

//export handleAppDeactivate
func handleAppDeactivate(appName *C.char, bundleID *C.char) {
	dispatchAppWatcherAppEvent(
		"handleAppDeactivate",
		"Forwarding app deactivation event",
		appName,
		bundleID,
		func(w AppWatcherInterface, name, id string) { w.HandleDeactivate(name, id) },
	)
}

//export handleFrontAppSwitched
func handleFrontAppSwitched(appName *C.char, bundleID *C.char) {
	dispatchAppWatcherAppEvent(
		"handleFrontAppSwitched",
		"Forwarding front app switch event",
		appName,
		bundleID,
		func(w AppWatcherInterface, name, id string) { w.HandleFrontAppSwitch(name, id) },
	)
}

//export handleMenuTrackingChanged
func handleMenuTrackingChanged() {
	dispatchAppWatcherVoidEvent(
		"handleMenuTrackingChanged",
		"Forwarding menu tracking change event",
		true,
		func(w AppWatcherInterface) { w.HandleMenuTrackingChanged() },
	)
}

//export handleScreenParametersChanged
func handleScreenParametersChanged() {
	dispatchAppWatcherVoidEvent(
		"handleScreenParametersChanged",
		"Forwarding screen parameters changed event",
		true,
		func(w AppWatcherInterface) { w.HandleScreenParametersChanged() },
	)
}

//export handleMissionControlActivated
func handleMissionControlActivated() {
	if !mcDetectionEnabled.Load() {
		return
	}

	dispatchAppWatcherVoidEvent(
		"handleMissionControlActivated",
		"Forwarding Mission Control activated event",
		true,
		func(w AppWatcherInterface) { w.HandleMissionControlActivated() },
	)
}

//export handleMissionControlDeactivated
func handleMissionControlDeactivated() {
	if !mcDetectionEnabled.Load() {
		return
	}

	dispatchAppWatcherVoidEvent(
		"handleMissionControlDeactivated",
		"Forwarding Mission Control deactivated event",
		true,
		func(w AppWatcherInterface) { w.HandleMissionControlDeactivated() },
	)
}

// HandleAppLaunch simulates an app launch event for testing.
func HandleAppLaunch(appName, bundleID string) {
	cName := C.CString(appName)
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cBundle))

	handleAppLaunch(cName, cBundle)
}

// HandleAppTerminate simulates an app terminate event for testing.
func HandleAppTerminate(appName, bundleID string) {
	cName := C.CString(appName)
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cBundle))

	handleAppTerminate(cName, cBundle)
}

// HandleAppActivate simulates an app activate event for testing.
func HandleAppActivate(appName, bundleID string) {
	cName := C.CString(appName)
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cBundle))

	handleAppActivate(cName, cBundle)
}

// HandleAppDeactivate simulates an app deactivate event for testing.
func HandleAppDeactivate(appName, bundleID string) {
	cName := C.CString(appName)
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cBundle))

	handleAppDeactivate(cName, cBundle)
}

// HandleFrontAppSwitched simulates a front app switch for testing.
func HandleFrontAppSwitched(appName, bundleID string) {
	cName := C.CString(appName)
	cBundle := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cBundle))

	handleFrontAppSwitched(cName, cBundle)
}

// HandleMenuTrackingChanged simulates a menu tracking change for testing.
func HandleMenuTrackingChanged() {
	handleMenuTrackingChanged()
}

// HandleScreenParametersChanged simulates a screen parameters changed event for testing.
func HandleScreenParametersChanged() {
	handleScreenParametersChanged()
}

// HandleMissionControlActivated simulates a Mission Control activation event for testing.
func HandleMissionControlActivated() {
	handleMissionControlActivated()
}

// HandleMissionControlDeactivated simulates a Mission Control deactivation event for testing.
func HandleMissionControlDeactivated() {
	handleMissionControlDeactivated()
}
