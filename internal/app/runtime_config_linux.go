//go:build linux

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/internal/adapter/platform/linux/inject"
	"github.com/y3owk1n/neru/internal/config/loader"
)

func configurePlatformRuntimeConfigProviders(cfgService *loader.Service, logger *zap.Logger) {
	// platform/linux/inject reads smooth_scroll from this source too.
	linux.SetAnimationSource(cfgService.Animation)
	// The scroll fallback logs from code with no logger field.
	inject.SetLogger(logger)
}
