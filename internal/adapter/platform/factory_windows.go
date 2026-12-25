//go:build windows

package platform

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/configalert"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// NewSystemPort returns a Windows SystemPort implementation.
func NewSystemPort() (ports.SystemPort, error) {
	return windows.NewSystemAdapter(), nil
}

// NewFontResolver returns a FontResolver that maps generic aliases to Windows
// families and checks the rest against installed GDI fonts.
func NewFontResolver() ports.FontResolver {
	return windows.NewFontResolver()
}

// NewTextMeasurer returns a GDI-backed TextMeasurer.
func NewTextMeasurer() ports.TextMeasurer {
	return windows.NewTextMeasurer()
}

// ShowConfigOnboardingAlert displays a native Windows dialog for new users without a config file.
func ShowConfigOnboardingAlert(configPath string) int {
	return windows.ShowConfigOnboardingAlert(configPath)
}

// ShowStartupFailureAlert displays a native Windows dialog saying Neru failed to start.
func ShowStartupFailureAlert(errorMessage string) {
	windows.ShowAlert(configalert.StartupTitle, configalert.StartupBody(errorMessage))
}

// ShowConfigValidationErrorAlert displays a native Windows dialog for config validation errors.
func ShowConfigValidationErrorAlert(errorMessage, configPath string) int {
	return windows.ShowConfigValidationErrorAlert(errorMessage, configPath, false)
}

// CheckAccessibilityPermissions is always true on Windows for startup gating.
func CheckAccessibilityPermissions() bool {
	return true
}

// ShowAccessibilityPermissionStartupAlert is a no-op on Windows.
func ShowAccessibilityPermissionStartupAlert() int {
	return AccessibilityPermissionStartupGranted
}
