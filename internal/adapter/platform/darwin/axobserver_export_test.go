//go:build darwin

package darwin

// HandleAXObserverNotification dispatches a synthetic observer notification
// through the registered handler, so tests can check the wiring without a live
// AX notification.
func HandleAXObserverNotification(notif string) {
	dispatchAXObserverNotification(notif)
}
