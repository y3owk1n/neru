//go:build linux

package atspi

import (
	"image"
	"os"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Origin sources for Wayland. A Wayland client can't know its position, so
// AT-SPI reports window coordinates and a per-compositor source gives the
// screen origin. KWin pushes it over D-Bus. niri, Sway and Hyprland answer via
// [github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli]. Every
// source falls back to window coordinates, but keeps "no origin" (routine)
// apart from a failed query (fixable).

// coordPairLen is the length of an [x,y] or [w,h] pair in compositor JSON.
const coordPairLen = 2

// reportOriginFailure warns that the window position is unknown and hints will
// be misplaced. It runs every activation, so a repeated reason goes to debug.
func (c *Client) reportOriginFailure(err error) {
	reason := derrors.Message(err)

	if previous := c.originFailure.Load(); previous != nil && *previous == reason {
		c.logger.Debug("Focused window position still unavailable", zap.Error(err))

		return
	}

	c.originFailure.Store(&reason)

	c.logger.Warn(
		"Could not read the focused window's position; hints stay window-relative",
		zap.Error(err),
	)
}

// clearOriginFailure forgets the last reason, so a later failure warns again.
// Any answer clears it, even one with no origin.
func (c *Client) clearOriginFailure() { c.originFailure.Store(nil) }

// windowOriginSizeTolerance is the max difference in px, per side, between the
// compositor's window size and the AT-SPI frame. Past it the origin belongs to
// another window. Qt matches exactly, GTK with CSD can be off by a title bar.
const windowOriginSizeTolerance = 32

// absInt returns the absolute value of v.
func absInt(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

// windowFrame is the AT-SPI frame an origin is asked for, so a source can
// check its focused window is the one being walked.
type windowFrame struct {
	// Width and Height are the frame's AT-SPI extents.
	Width, Height int

	// FocusedAppID and FocusedTitle are the focused identity at selection.
	// Empty on X11 and GNOME. Empty is not a mismatch, so sources go on to the
	// size check.
	FocusedAppID string
	FocusedTitle string
}

// windowOriginSource gives the focused window's screen origin, to offset
// AT-SPI window coordinates.
type windowOriginSource interface {
	// start does one time setup. Best effort, logs failures.
	start()
	// originFor returns the focused window's screen origin if that window is
	// frame's. ok false with nil error means no origin (nothing focused,
	// another window, tiled niri). An error means the source failed, which
	// the user can fix. Both fall back to unoffset coordinates.
	originFor(frame windowFrame) (origin image.Point, ok bool, err error)
}

// noWindowOrigin is the source for X11, where AT-SPI already reports screen
// coordinates, and for Wayland compositors with no geometry source. It never
// reports an origin.
type noWindowOrigin struct {
	logger  *zap.Logger
	backend platform.LinuxBackend
}

func newNoWindowOrigin(logger *zap.Logger, backend platform.LinuxBackend) noWindowOrigin {
	if logger == nil {
		logger = zap.NewNop()
	}

	return noWindowOrigin{logger: logger.Named("accessibility.windoworigin"), backend: backend}
}

func (s noWindowOrigin) start() {
	s.logger.Debug(
		"No window-origin source for this backend; hint coordinates stay window-relative",
		zap.String("backend", s.backend.String()),
	)
}

// originFor returns no origin on X11, which is correct. On Wayland without a
// source (River, Wayfire) it returns CodeNotSupported, per "Stubs are loud" in
// internal/adapter/platform/AGENTS.md.
func (s noWindowOrigin) originFor(_ windowFrame) (image.Point, bool, error) {
	if s.backend == platform.BackendX11 {
		return image.Point{}, false, nil
	}

	return image.Point{}, false, derrors.New(
		derrors.CodeNotSupported,
		"no window-origin source on linux backend "+s.backend.String()+
			": this compositor exposes no way to ask where the focused window is",
	)
}

// newWindowOriginSource picks the geometry source for backend. The backend
// decides first because the KWin bridge is costly and must not start on X11
// (#1430). Compositor sockets are read only for wlroots.
func newWindowOriginSource(backend platform.LinuxBackend, logger *zap.Logger) windowOriginSource {
	switch backend {
	case platform.BackendWaylandKDE:
		return newKWinOriginSource(logger)
	case platform.BackendWaylandWlroots:
		return newWlrootsOriginSource(logger)
	case platform.BackendWaylandCOSMIC:
		return newCosmicOriginSource(logger)
	case platform.BackendWaylandGNOME:
		return newGNOMEOriginSource(logger)
	case platform.BackendX11,
		platform.BackendWaylandOther,
		platform.BackendUnknown:
		return newNoWindowOrigin(logger, backend)
	}

	return newNoWindowOrigin(logger, backend)
}

// newWlrootsOriginSource picks the wlroots source by the compositor's IPC
// socket variable.
func newWlrootsOriginSource(logger *zap.Logger) windowOriginSource {
	switch {
	case os.Getenv("NIRI_SOCKET") != "":
		return newNiriOriginSource(logger)
	case os.Getenv("SWAYSOCK") != "":
		return newSwayOriginSource(logger)
	case os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "":
		return newHyprlandOriginSource(logger)
	default:
		return newNoWindowOrigin(logger, platform.BackendWaylandWlroots)
	}
}
