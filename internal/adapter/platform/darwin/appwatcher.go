//go:build darwin

package darwin

/*
#include "appwatcher.h"
*/
import "C"

// AppWatcherInterface interface defines callbacks for application lifecycle events.
type AppWatcherInterface interface {
	HandleLaunch(appName, bundleID string)
	HandleTerminate(appName, bundleID string)
	HandleActivate(appName, bundleID string)
	HandleDeactivate(appName, bundleID string)
	HandleFrontAppSwitch(appName, bundleID string)
	HandleMenuTrackingChanged()
	HandleScreenParametersChanged()
	HandleMissionControlActivated()
	HandleMissionControlDeactivated()
}

// StartUIChangeSourcesInBackground starts reporting front app switches and
// menu tracking. Returns at once, so a caller may hold a lock.
func StartUIChangeSourcesInBackground() {
	C.NeruStartUIChangeSources()
}

// StopUIChangeSourcesInBackground stops reporting front app switches and menu
// tracking. Returns at once.
func StopUIChangeSourcesInBackground() {
	C.NeruStopUIChangeSources()
}

// UIChangeSourcesInstalled reports how many of those sources are installed
// once queued starts and stops finish. Waits on the main queue. Tests only.
func UIChangeSourcesInstalled() int {
	return int(C.NeruUIChangeSourcesInstalled())
}
