//go:build darwin

package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/darwin"
	"github.com/y3owk1n/neru/v2/internal/config/loader"
)

func configurePlatformRuntimeConfigProviders(cfgService *loader.Service, _ *zap.Logger) {
	darwin.SetAnimationSource(cfgService.Animation)
}
