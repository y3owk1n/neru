//go:build linux

package accessibility

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/atspi"
	"github.com/y3owk1n/neru/v2/internal/adapter/accessibility/ax"
)

// NewPlatformAXClient returns the AT-SPI client. AT-SPI activates on the first
// hints request.
func NewPlatformAXClient(logger *zap.Logger, settingsSource ax.SettingsSource) ax.Client {
	return atspi.New(logger, settingsSource)
}
