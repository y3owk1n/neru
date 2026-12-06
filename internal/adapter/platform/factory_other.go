//go:build !darwin && !linux && !windows

package platform

import (
	"fmt"
	"runtime"

	"github.com/y3owk1n/neru/internal/ports"
)

// NewSystemPort returns an error on unsupported platforms.
func NewSystemPort() (ports.SystemPort, error) {
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedPlatform, runtime.GOOS)
}

// NewFontResolver returns the no-op FontResolver on unsupported platforms.
func NewFontResolver() ports.FontResolver {
	return nil
}

// NewTextMeasurer returns nil on unsupported platforms, which leaves the
// default in place. It reports CodeNotSupported and callers estimate.
func NewTextMeasurer() ports.TextMeasurer {
	return nil
}

// ShowConfigOnboardingAlert is a stub on non-darwin platforms.
func ShowConfigOnboardingAlert(_ string) int {
	return ConfigOnboardingDefaults
}

// ShowConfigValidationErrorAlert is a stub on non-darwin platforms.
func ShowConfigValidationErrorAlert(_, _ string) int {
	return ConfigValidationOK
}

// ShowStartupFailureAlert is a stub on unsupported platforms. The launcher
// already wrote the failure to stderr.
func ShowStartupFailureAlert(_ string) {}

// CheckAccessibilityPermissions is always true on unsupported platforms for startup gating.
func CheckAccessibilityPermissions() bool {
	return true
}

// ShowAccessibilityPermissionStartupAlert is a no-op on unsupported platforms.
func ShowAccessibilityPermissionStartupAlert() int {
	return AccessibilityPermissionStartupGranted
}
