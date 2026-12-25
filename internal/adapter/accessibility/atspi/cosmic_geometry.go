//go:build linux

package atspi

import (
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
)

// cosmicOriginSource reads the focused window's origin from cosmic-comp's
// zcosmic_toplevel_info_v1, which the wlroots client already tracks. No query
// leaves the process. The geometry is the compositor's last push.
type cosmicOriginSource struct {
	logger *zap.Logger
}

func newCosmicOriginSource(logger *zap.Logger) *cosmicOriginSource {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &cosmicOriginSource{logger: logger.Named("accessibility.cosmic")}
}

func (s *cosmicOriginSource) start() {}

func (s *cosmicOriginSource) originFor(frame windowFrame) (image.Point, bool, error) {
	bounds, found, err := linux.WaylandFocusedWindowGeometry()
	if err != nil {
		return image.Point{}, false, err
	}

	if !found {
		return image.Point{}, false, nil
	}

	return cosmicOrigin(bounds, frame, s.logger)
}

// cosmicOrigin accepts the rectangle only if its size matches the frame, so a
// focus change during the AT-SPI read can't use another window's position.
func cosmicOrigin(
	bounds image.Rectangle,
	frame windowFrame,
	logger *zap.Logger,
) (image.Point, bool, error) {
	if absInt(bounds.Dx()-frame.Width) > windowOriginSizeTolerance ||
		absInt(bounds.Dy()-frame.Height) > windowOriginSizeTolerance {
		logger.Debug("COSMIC origin rejected: window size does not match AT-SPI frame",
			zap.Int("window_w", bounds.Dx()), zap.Int("window_h", bounds.Dy()),
			zap.Int("frame_w", frame.Width), zap.Int("frame_h", frame.Height))

		return image.Point{}, false, nil
	}

	return bounds.Min, true, nil
}
