//go:build linux

package atspi

import (
	"image"
	"strings"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/kwin"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// KDE origin source. KWin has no CLI, so geometry comes from the script
// [github.com/y3owk1n/neru/v2/internal/adapter/platform/kwin] installs, the bridge
// SystemPort.FocusedWindowBounds also reads.

// kwinGeometry is the part of the bridge this source uses. It's an interface so
// tests can skip KWin and the process wide bridge.
type kwinGeometry interface {
	EnsureStarted()
	Focused() (kwin.Window, bool, error)
}

type kwinOriginSource struct {
	logger   *zap.Logger
	geometry kwinGeometry
}

func newKWinOriginSource(logger *zap.Logger) *kwinOriginSource {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &kwinOriginSource{
		logger:   logger.Named("accessibility.kwin"),
		geometry: kwin.Shared(logger),
	}
}

func (s *kwinOriginSource) start() { s.geometry.EnsureStarted() }

// originFor returns the cached origin only if the cached window is frame's.
// KWin and AT-SPI can disagree (a transient window KWin ignored, or a
// transition one of them saw first), so it checks identity, then size within
// windowOriginSizeTolerance. Size alone can't tell same sized windows apart
// (#972). A check with nothing to compare passes. A missing script is reported
// as CodeNotSupported, since hints are misplaced until it's installed.
func (s *kwinOriginSource) originFor(frame windowFrame) (image.Point, bool, error) {
	// Called on every activation because a KWin restart removes the script. It
	// costs nothing once installed and doesn't block.
	s.geometry.EnsureStarted()

	window, cached, err := s.geometry.Focused()
	if err != nil {
		return image.Point{}, false, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"the KWin focused-window geometry script is not installed",
		)
	}

	if !cached {
		return image.Point{}, false, nil
	}

	if !s.isFrameWindow(window, frame) {
		return image.Point{}, false, nil
	}

	rect := window.Rect
	if absInt(rect.Dx()-frame.Width) > windowOriginSizeTolerance ||
		absInt(rect.Dy()-frame.Height) > windowOriginSizeTolerance {
		s.logger.Debug("KWin origin rejected: cached size does not match AT-SPI frame",
			zap.Int("cached_w", rect.Dx()), zap.Int("cached_h", rect.Dy()),
			zap.Int("frame_w", frame.Width), zap.Int("frame_h", frame.Height))

		return image.Point{}, false, nil
	}

	return rect.Min, true, nil
}

// isFrameWindow reports whether KWin's cached window is the frame's, by
// identity. Both sides come from KWin, so a disagreement means two windows. A
// missing identity (X11, GNOME) counts as a match, since a false reject
// misplaces correct hints.
func (s *kwinOriginSource) isFrameWindow(window kwin.Window, frame windowFrame) bool {
	if !kwinAppMatches(window, frame.FocusedAppID) {
		s.logger.Debug("KWin origin rejected: cached window is a different application")

		return false
	}

	if !kwinTitleMatches(window.Title, frame.FocusedTitle) {
		s.logger.Debug("KWin origin rejected: cached window is a different window " +
			"of the focused application")

		return false
	}

	return true
}

// kwinAppMatches reports whether KWin's class or name for the window matches
// appID. They differ for some windows (XWayland Firefox is class "firefox",
// name "navigator"). "konsole" matches "org.kde.konsole".
func kwinAppMatches(window kwin.Window, appID string) bool {
	if appID == "" || (window.Class == "" && window.Name == "") {
		return true
	}

	return appMatchesFocusedID(window.Class, appID) || appMatchesFocusedID(window.Name, appID)
}

// kwinTitleMatches reports whether KWin's caption and the focused title belong
// to the same window. A prefix either way counts, since KWin appends suffixes (a
// shortcut, a hostname, "<2>"). It still tells apart two same app windows with
// different documents (#972).
func kwinTitleMatches(caption, focusedTitle string) bool {
	caption = strings.TrimSpace(caption)
	focused := strings.TrimSpace(focusedTitle)

	if caption == "" || focused == "" {
		return true
	}

	return strings.HasPrefix(caption, focused) || strings.HasPrefix(focused, caption)
}
