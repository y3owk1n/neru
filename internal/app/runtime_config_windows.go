//go:build windows

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/windows"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

func configurePlatformRuntimeConfigProviders(cfgService *loader.Service, _ *zap.Logger) {
	windows.SetAnimationSource(cfgService.Animation)
}
