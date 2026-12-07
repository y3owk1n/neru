//go:build darwin

package darwin

/*
#include "screencapture.h"
*/
import "C"

// Return values of ShowScreenCapturePermissionAlert, in native NSAlert button
// order. SystemAdapter.RequestScreenCapturePermission checks Quit and Cancel
// and treats the rest as granted, so screenCaptureAlertGranted is unused and
// only documents the order.
const (
	screenCaptureAlertGranted = 1
	screenCaptureAlertCancel  = 2
	screenCaptureAlertQuit    = 3
)

// CheckScreenCapturePermissions checks if the application has screen recording permission.
func CheckScreenCapturePermissions() bool {
	return C.NeruCheckScreenCapturePermissions() != 0
}

// ShowScreenCapturePermissionAlert displays the macOS screen recording permission guidance.
func ShowScreenCapturePermissionAlert() int {
	return int(C.NeruShowScreenCapturePermissionAlert())
}
