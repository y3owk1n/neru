//go:build linux

package inject

import (
	"sync"

	"go.uber.org/zap"
)

// pkgLogger is global because the scroll path picks its backend below
// any struct that has a logger.
var (
	pkgLoggerMu sync.RWMutex
	pkgLogger   = zap.NewNop()
)

// SetLogger sets the package logger. Called once at startup from
// internal/app/runtime_config_linux.go.
func SetLogger(logger *zap.Logger) {
	if logger == nil {
		logger = zap.NewNop()
	}

	pkgLoggerMu.Lock()
	pkgLogger = logger.Named("accessibility.native")
	pkgLoggerMu.Unlock()
}

func currentLogger() *zap.Logger {
	pkgLoggerMu.RLock()
	defer pkgLoggerMu.RUnlock()

	return pkgLogger
}
