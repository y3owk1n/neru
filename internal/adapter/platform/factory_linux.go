//go:build linux

package platform

import (
	"context"
	"fmt"
	"os"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/configalert"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

// newLinuxSystemAdapter builds the adapter for backend and tells it whether
// this session scrolls through the uinput wheel.
func newLinuxSystemAdapter(backend LinuxBackend) *linux.SystemAdapter {
	adapter := linux.NewSystemAdapter(backend.String())
	adapter.SetUinputScroll(IsHyprlandSession())

	return adapter
}

// NewSystemPort returns a Linux SystemPort implementation.
func NewSystemPort() (ports.SystemPort, error) {
	switch backend := detectLinuxBackend(); backend {
	case BackendX11, BackendWaylandWlroots, BackendWaylandKDE, BackendWaylandCOSMIC:
		return newLinuxSystemAdapter(backend), nil
	case BackendWaylandGNOME:
		// The GNOME overlay draws on Xwayland. Without it every mode is invisible.
		if !XwaylandAvailable() {
			return nil, unsupportedLinuxBackendError(backend)
		}

		return newLinuxSystemAdapter(backend), nil
	case BackendUnknown, BackendWaylandOther:
		return nil, unsupportedLinuxBackendError(backend)
	default:
		return nil, unsupportedLinuxBackendError(backend)
	}
}

// NewFontResolver returns a fontconfig FontResolver (CGO builds) or a
// passthrough that still maps generic aliases.
func NewFontResolver() ports.FontResolver {
	return linux.NewFontResolver()
}

// NewTextMeasurer returns a cairo TextMeasurer (CGO builds) or one that reports
// CodeNotSupported so callers estimate.
func NewTextMeasurer() ports.TextMeasurer {
	return linux.NewTextMeasurer()
}

// ShowConfigOnboardingAlert tells a first-time user that Neru started on
// built-in defaults and how to create a config, then returns that choice.
//
// Linux sends a notification and doesn't ask. A dialog needs a toolkit Neru
// doesn't link or a helper (zenity, kdialog) a minimal session may lack.
func ShowConfigOnboardingAlert(configPath string) int {
	title := "Neru is running on built-in defaults"
	message := "No configuration file at " + configPath +
		". Run `neru config init` to create one."

	// Bounded by the adapter's notify deadline, so a wedged session bus can't
	// hang startup.
	err := linux.ShowAlert(context.Background(), title, message)
	if err != nil {
		// Nothing upstream prints this, so fall back to stderr.
		fmt.Fprintf(os.Stderr, "⚠️  %s.\n%s\n\n", title, message)
	}

	return ConfigOnboardingDefaults
}

// ShowConfigValidationErrorAlert shows a rejected config as a notification
// that stays until dismissed, then returns what the dismissed macOS dialog does.
func ShowConfigValidationErrorAlert(errorMessage, configPath string) int {
	// The launcher already wrote this to stderr.
	_ = linux.ShowAlert(
		context.Background(),
		configalert.Title,
		configalert.Body(errorMessage, configPath, false),
	)

	return ConfigValidationOK
}

// ShowStartupFailureAlert shows a startup failure as a notification.
func ShowStartupFailureAlert(errorMessage string) {
	// The launcher already wrote this to stderr.
	_ = linux.ShowAlert(
		context.Background(),
		configalert.StartupTitle,
		configalert.StartupBody(errorMessage),
	)
}

// CheckAccessibilityPermissions is always true on Linux for startup gating.
func CheckAccessibilityPermissions() bool {
	return true
}

// ShowAccessibilityPermissionStartupAlert is a no-op on Linux.
func ShowAccessibilityPermissionStartupAlert() int {
	return AccessibilityPermissionStartupGranted
}
