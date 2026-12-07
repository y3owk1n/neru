//go:build !darwin

package native

import (
	"context"

	"go.uber.org/zap"
)

// PrimeApplication reports success at once. Only macOS Chromium and Gecko
// build their tree lazily. AT-SPI and UI Automation expose it eagerly.
func PrimeApplication(_ context.Context, _ string, _ *zap.Logger) bool {
	return true
}
