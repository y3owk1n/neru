//go:build darwin

package darwin

// HandleAXObserverNotification synthesizes an observer notification and
// dispatches it through the registered handler. Tests use it to check the
// callback wiring without a live accessibility notification.
func HandleAXObserverNotification(notif string) {
	dispatchAXObserverNotification(notif)
}
