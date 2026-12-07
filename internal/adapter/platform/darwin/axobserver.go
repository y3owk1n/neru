//go:build darwin

package darwin

/*
#include "axobserver.h"
*/
import "C"

// AXObserverNotificationHandler receives the name of the AX notification that
// fired, for debug logs.
type AXObserverNotificationHandler func(notif string)

var axObserverHandlerSlot cgoSlot[AXObserverNotificationHandler]

// SetAXObserverHandler registers the process-global observer callback. Passing
// nil clears it and drops any in-flight callback via the slot's generation.
func SetAXObserverHandler(handler AXObserverNotificationHandler) {
	axObserverHandlerSlot.Set(handler)
}

// ObserverThreadRunning reports whether the observer run-loop thread is running.
func ObserverThreadRunning() bool {
	return C.NeruObserverThreadRunning() != 0
}

// WatchFocusedAppInBackground switches the watch to the focused app. Returns at
// once and runs on the bridge's serial queue, so a caller may hold a lock. If
// the focused app can't be resolved or is Neru showing an alert, the current
// watch stays. messagingTimeout (seconds, ignored when <= 0) bounds each AX
// call to the watched app.
func WatchFocusedAppInBackground(messagingTimeout float64) {
	C.NeruObserverWatchFocusedAsync(C.float(messagingTimeout))
}

// UnwatchInBackground stops watching. Returns at once and runs after any
// watch queued before it.
func UnwatchInBackground() {
	C.NeruObserverUnwatchAsync()
}

// WatchObserver switches the watch to pid, waits, and reports success. On
// failure nothing is watched, so a later call starts clean. messagingTimeout
// (seconds, ignored when <= 0) bounds this observer's AX calls to the app's
// element only.
func WatchObserver(pid int, messagingTimeout float64) bool {
	return C.NeruObserverWatch(C.int(pid), C.float(messagingTimeout)) != 0
}

// UnwatchObserver stops watching, stops the run loop thread, and waits. Safe
// when nothing is watched.
func UnwatchObserver() {
	C.NeruObserverUnwatch()
}

// ObserverLiveCounts returns live AXObserver and app element ref counts for
// leak tests. Both are zero at idle.
func ObserverLiveCounts() (int64, int64) {
	return int64(C.NeruObserverLiveObserverCount()),
		int64(C.NeruObserverLiveAppElementCount())
}

//export handleAXObserverNotification
func handleAXObserverNotification(notif *C.char) {
	dispatchAXObserverNotification(C.GoString(notif))
}

// dispatchAXObserverNotification routes a notification name through the
// registered handler.
func dispatchAXObserverNotification(notif string) {
	axObserverHandlerSlot.withValid(func(handler AXObserverNotificationHandler) {
		handler(notif)
	})
}
