//go:build linux

package atspi

import (
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/gnomeshell"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// gnomeGeometry is the part of the bridge this source uses. It's an interface
// so tests can skip GNOME Shell and the process wide bridge.
type gnomeGeometry interface {
	EnsureStarted()
	Focused() (gnomeshell.Window, bool, error)
}

// gnomeOriginSource offsets AT-SPI window coordinates by the focused window
// frame from the Neru GNOME Shell extension.
type gnomeOriginSource struct {
	logger   *zap.Logger
	geometry gnomeGeometry
}

func newGNOMEOriginSource(logger *zap.Logger) *gnomeOriginSource {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &gnomeOriginSource{
		logger:   logger.Named("accessibility.gnome"),
		geometry: gnomeshell.Shared(logger),
	}
}

func (s *gnomeOriginSource) start() { s.geometry.EnsureStarted() }

// originFor returns the cached origin only if the cached window is the frame's
// window. Identity catches focus moving between reads. Size catches a
// transient the shell saw and AT-SPI didn't.
func (s *gnomeOriginSource) originFor(frame windowFrame) (image.Point, bool, error) {
	// Asked every activation since the shell can reload the extension. Never
	// blocks.
	s.geometry.EnsureStarted()

	window, cached, err := s.geometry.Focused()
	if err != nil {
		return image.Point{}, false, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"no GNOME window-origin source",
		)
	}

	if !cached {
		return image.Point{}, false, nil
	}

	return gnomeOrigin(window, frame, s.logger)
}

// gnomeOrigin applies the identity and size checks to a cached window.
func gnomeOrigin(
	window gnomeshell.Window,
	frame windowFrame,
	logger *zap.Logger,
) (image.Point, bool, error) {
	if !gnomeAppMatches(window.AppID, frame.FocusedAppID) ||
		!kwinTitleMatches(window.Title, frame.FocusedTitle) {
		logger.Debug("GNOME origin rejected: cached window is not the AT-SPI frame's window")

		return image.Point{}, false, nil
	}

	rect := window.Rect
	if absInt(rect.Dx()-frame.Width) > windowOriginSizeTolerance ||
		absInt(rect.Dy()-frame.Height) > windowOriginSizeTolerance {
		logger.Debug("GNOME origin rejected: cached size does not match AT-SPI frame",
			zap.Int("cached_w", rect.Dx()), zap.Int("cached_h", rect.Dy()),
			zap.Int("frame_w", frame.Width), zap.Int("frame_h", frame.Height))

		return image.Point{}, false, nil
	}

	return rect.Min, true, nil
}

// gnomeAppMatches matches like frame selection does. A missing identity on
// either side is not a mismatch.
func gnomeAppMatches(windowAppID, frameAppID string) bool {
	if windowAppID == "" || frameAppID == "" {
		return true
	}

	return appMatchesFocusedID(windowAppID, frameAppID)
}
