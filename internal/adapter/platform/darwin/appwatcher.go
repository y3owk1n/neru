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

// StartUIChangeSourcesInBackground starts reporting front-application switches
// and menu tracking sessions. It returns at once, so a caller may hold a lock.
func StartUIChangeSourcesInBackground() {
	C.NeruStartUIChangeSources()
}

// StopUIChangeSourcesInBackground stops reporting front-application switches
// and menu tracking sessions. It returns at once, like
// StartUIChangeSourcesInBackground.
func StopUIChangeSourcesInBackground() {
	C.NeruStopUIChangeSources()
}

// UIChangeSourcesInstalled reports how many of the front-switch and menu
// tracking sources are installed, after every start and stop queued before the
// call. It waits on the main queue, so only tests call it.
func UIChangeSourcesInstalled() int {
	return int(C.NeruUIChangeSourcesInstalled())
}
