//go:build !linux

package accessibility

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/native"
)

// NewPlatformAXClient returns the native client: AXUIElement on macOS, UI
// Automation on Windows.
func NewPlatformAXClient(logger *zap.Logger, settingsSource ax.SettingsSource) ax.Client {
	return native.New(logger, settingsSource)
}
