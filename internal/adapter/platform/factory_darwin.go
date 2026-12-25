//go:build darwin

package platform

import (
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// NewSystemPort returns a macOS SystemPort implementation.
func NewSystemPort() (ports.SystemPort, error) {
	return darwin.NewSystemAdapter(), nil
}

// NewFontResolver returns a macOS-backed FontResolver.
func NewFontResolver() ports.FontResolver {
	return darwin.NewFontResolver()
}

// NewTextMeasurer returns a CoreText-backed TextMeasurer.
func NewTextMeasurer() ports.TextMeasurer {
	return darwin.NewTextMeasurer()
}

// ShowConfigOnboardingAlert displays a native macOS alert for new users without a config file.
func ShowConfigOnboardingAlert(configPath string) int {
	return int(darwin.ShowConfigOnboardingAlert(configPath))
}

// ShowStartupFailureAlert displays a native macOS alert saying Neru failed to start.
func ShowStartupFailureAlert(errorMessage string) {
	darwin.ShowStartupFailure(errorMessage)
}

// ShowConfigValidationErrorAlert displays a native macOS alert for config validation errors.
func ShowConfigValidationErrorAlert(errorMessage, configPath string) int {
	return int(darwin.ShowConfigValidationError(errorMessage, configPath, false))
}

// CheckAccessibilityPermissions checks macOS accessibility permission without prompting.
func CheckAccessibilityPermissions() bool {
	return darwin.CheckAccessibilityPermissions()
}

// ShowAccessibilityPermissionStartupAlert displays the macOS startup permission guidance.
func ShowAccessibilityPermissionStartupAlert() int {
	return int(darwin.ShowAccessibilityPermissionStartupAlert())
}
