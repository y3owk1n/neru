package loader

import (
	"context"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
)

// alertInvalidReload shows which file failed to load without blocking the
// reload. The macOS alert is modal, and waiting on it made `neru config
// reload` time out. The systray has no other way to show the failure.
func (s *Service) alertInvalidReload(
	ctx context.Context,
	loadResult *config.LoadResult,
	logger *zap.Logger,
) {
	if s.alertProvider == nil {
		return
	}

	// One alert at a time, so repeated failures don't stack dialogs.
	if !s.alertShowing.CompareAndSwap(false, true) {
		logger.Debug("Config validation alert already showing; not queueing another")

		return
	}

	// The title is the error, the message is the file to fix.
	title := loadResult.ValidationError.Error()
	path := loadResult.ConfigPath

	// The dialog outlives the request, so drop its cancellation.
	alertCtx := context.WithoutCancel(ctx)

	go func() {
		defer func() {
			s.alertShowing.Store(false)

			if recovered := recover(); recovered != nil {
				logger.Error("Panic while showing the config alert",
					zap.Any("recover", recovered))
			}
		}()

		alertErr := s.alertProvider.ShowAlert(alertCtx, title, path)
		if alertErr != nil {
			logger.Warn("Failed to show config validation alert", zap.Error(alertErr))
		}
	}()
}

// ReloadWithAppContext reloads the configuration at path. A file that fails
// validation raises an alert and returns the error. A valid one replaces the
// service's configuration and is sent to every watcher that is ready.
func (s *Service) ReloadWithAppContext(
	ctx context.Context,
	path string,
	logger *zap.Logger,
) (*config.LoadResult, error) {
	loadResult := s.LoadWithValidation(path)

	if loadResult.ValidationError != nil {
		s.alertInvalidReload(ctx, loadResult, logger)

		return loadResult, derrors.WrapConfigFailed(loadResult.ValidationError, "validate config")
	}

	s.mu.Lock()
	s.config = loadResult.Config
	s.written = loadResult.Written
	s.path = loadResult.ConfigPath
	watchers := make([]chan<- *config.Config, len(s.watchers))
	copy(watchers, s.watchers)
	s.mu.Unlock()

	// Notify watchers outside the lock.
	for _, watcher := range watchers {
		select {
		case watcher <- loadResult.Config:
		case <-ctx.Done():
			return loadResult, derrors.WrapContextCanceled(ctx, "notify config watchers")
		default:
			// Watcher not ready, skip.
		}
	}

	logger.Info("Configuration reloaded successfully", zap.String("path", loadResult.ConfigPath))

	return loadResult, nil
}
