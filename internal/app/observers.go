package app

// Platform observers (theme, sleep and wake) store teardown closures on the
// App. These run each at most once, per instance, so tests with several Apps
// don't touch each other's observers.

// stopThemeObserver runs the theme observer teardown at most once. A no-op
// where the observer stops with the app context.
func (a *App) stopThemeObserver() {
	a.observerMu.Lock()
	stop := a.themeObserverStop
	a.themeObserverStop = nil
	a.observerMu.Unlock()

	if stop != nil {
		stop()
	}
}

// stopSleepObserver runs the sleep observer teardown at most once. Only Linux
// registers one.
func (a *App) stopSleepObserver() {
	a.observerMu.Lock()
	stop := a.sleepObserverStop
	a.sleepObserverStop = nil
	a.observerMu.Unlock()

	if stop != nil {
		stop()
	}
}
