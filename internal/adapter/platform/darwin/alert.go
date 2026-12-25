//go:build darwin

package darwin

/*
#include "alert.h"
#include "alert_run.h"
*/
import "C"

import (
	"unsafe"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/configalert"
)

// ConfigOnboardingChoice is the user's choice in the config onboarding alert.
type ConfigOnboardingChoice int

// ConfigValidationChoice is the user's choice in the config validation error alert.
type ConfigValidationChoice int

// AccessibilityPermissionStartupChoice is the user's choice in the startup permission alert.
type AccessibilityPermissionStartupChoice int

const (
	// ConfigOnboardingCreate indicates the user chose to create a config file.
	ConfigOnboardingCreate ConfigOnboardingChoice = 1
	// ConfigOnboardingDefaults indicates the user chose to use default configuration.
	ConfigOnboardingDefaults ConfigOnboardingChoice = 2
	// ConfigOnboardingQuit indicates the user chose to quit the application.
	ConfigOnboardingQuit ConfigOnboardingChoice = 3

	// ConfigValidationOK indicates the user clicked OK.
	ConfigValidationOK ConfigValidationChoice = 1
	// ConfigValidationCopyPath indicates the user clicked Copy Path.
	ConfigValidationCopyPath ConfigValidationChoice = 2

	// AccessibilityPermissionStartupGranted indicates accessibility permission is granted.
	AccessibilityPermissionStartupGranted AccessibilityPermissionStartupChoice = 1
	// AccessibilityPermissionStartupQuit indicates the user chose to quit.
	AccessibilityPermissionStartupQuit AccessibilityPermissionStartupChoice = 2
)

// ShowConfigValidationError shows a rejected config, at launch or on reload.
// Copy Path copies configPath.
func ShowConfigValidationError(
	errorMessage, configPath string,
	reload bool,
) ConfigValidationChoice {
	cTitle := C.CString(configalert.Title)
	cBody := C.CString(configalert.Body(errorMessage, configPath, reload))
	cPath := C.CString(configPath)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cBody))
	defer C.free(unsafe.Pointer(cPath))

	return ConfigValidationChoice(C.NeruShowConfigValidationErrorAlert(cTitle, cBody, cPath))
}

// RefuseAlerts dismisses an open modal alert and refuses later ones. Safe from
// any goroutine. Quit calls it since an alert blocks the main thread.
func RefuseAlerts() {
	C.NeruRefuseAlerts()
}

// ShowStartupFailure displays a native macOS alert saying Neru failed to start.
func ShowStartupFailure(errorMessage string) {
	cTitle := C.CString(configalert.StartupTitle)
	cBody := C.CString(configalert.StartupBody(errorMessage))
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cBody))

	C.NeruShowStartupFailureAlert(cTitle, cBody)
}

// ShowNotification displays a native macOS notification with a title and message.
func ShowNotification(title, message string) {
	cTitle := C.CString(title)
	cMessage := C.CString(message)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cMessage))

	C.NeruShowNotification(cTitle, cMessage)
}

// ShowConfigOnboardingAlert displays a native macOS alert for new users without a config file.
func ShowConfigOnboardingAlert(configPath string) ConfigOnboardingChoice {
	cPath := C.CString(configPath)
	defer C.free(unsafe.Pointer(cPath))

	return ConfigOnboardingChoice(C.NeruShowConfigOnboardingAlert(cPath))
}

// ShowAccessibilityPermissionStartupAlert displays the macOS startup guidance for granting
// accessibility permission.
func ShowAccessibilityPermissionStartupAlert() AccessibilityPermissionStartupChoice {
	return AccessibilityPermissionStartupChoice(C.NeruShowAccessibilityPermissionStartupAlert())
}
