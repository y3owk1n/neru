//go:build linux

package inject_test

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
	linuxplatform "github.com/y3owk1n/neru/v2/internal/adapter/platform/linux"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/linux/inject"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
	"github.com/y3owk1n/neru/v2/internal/domain/motion"
)

// TestScrollAtCursor_ModifiersNoBackend applies to modified scrolls
// only. An unmodified scroll stays a silent no-op.
func TestScrollAtCursor_ModifiersNoBackend(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	// The backend is detected once per process and cached, so this branch can't
	// run on a session with a display server.
	if platform.DetectLinuxBackend() != platform.BackendUnknown {
		t.Skip("a display server backend was detected; the no-backend branch is unreachable here")
	}

	err := inject.ScrollAtCursor(0, -50, action.ModCtrl)
	if err == nil {
		t.Fatal("ScrollAtCursor with ctrl returned nil; a dropped modifier must be reported")
	}

	if !derrors.IsNotSupported(err) {
		t.Fatalf("ScrollAtCursor with ctrl returned %v, want a CodeNotSupported error", err)
	}

	unmodified := inject.ScrollAtCursor(0, -50, 0)
	if unmodified != nil {
		t.Fatalf("unmodified ScrollAtCursor returned %v, want nil", unmodified)
	}
}

// smoothScrollOn returns smooth scroll enabled at the default tuning.
func smoothScrollOn() (motion.Animation, bool) {
	return motion.Animation{Scroll: motion.SmoothScroll{
		Enabled:          true,
		Steps:            20,
		MaxDuration:      180,
		DurationPerPixel: 1.0,
	}}, true
}

func TestScrollAtCursor_SmoothNoBackend(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	if platform.DetectLinuxBackend() != platform.BackendUnknown {
		t.Skip("a display server backend was detected; the no-backend branch is unreachable here")
	}

	linuxplatform.SetAnimationSource(smoothScrollOn)
	t.Cleanup(func() { linuxplatform.SetAnimationSource(nil) })

	for _, modifiers := range []action.Modifiers{0, action.ModCtrl} {
		err := inject.ScrollAtCursor(0, -50, modifiers)
		if err == nil {
			t.Fatalf("smooth ScrollAtCursor (%v) returned nil with no backend to animate through",
				modifiers)
		}

		if !derrors.IsNotSupported(err) {
			t.Fatalf("smooth ScrollAtCursor (%v) returned %v, want a CodeNotSupported error",
				modifiers, err)
		}
	}
}
