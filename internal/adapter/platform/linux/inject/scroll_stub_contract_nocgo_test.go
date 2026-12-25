//go:build linux && !cgo

package inject

import (
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/scrollanim"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain/action"
)

// TestScrollBackendAvailable_NoCgo is called directly because
// the detected backend is cached process wide. Detection reads only the
// environment, so it reports a real backend even when this build can't inject.
func TestScrollBackendAvailable_NoCgo(t *testing.T) {
	checks := map[string]func() error{
		"x11":     x11ScrollBackendAvailable,
		"wayland": waylandScrollBackendAvailable,
	}

	for backend, available := range checks {
		err := available()
		if err == nil {
			t.Errorf("the %s availability check passed on a CGO-less build; "+
				"the animation would inject nothing and report success", backend)

			continue
		}

		if !derrors.IsNotSupported(err) {
			t.Errorf("the %s availability check returned %v, want CodeNotSupported",
				backend, err)
		}
	}
}

func TestBeginScrollSession_NoCgo(t *testing.T) {
	sessions := map[string]func(action.Modifiers) (scrollanim.Session, error){
		"x11":     newX11ScrollSession,
		"wayland": newWaylandScrollSession,
	}

	for backend, open := range sessions {
		session, err := open(0)
		if err == nil {
			t.Errorf("the %s session opened on a CGO-less build", backend)

			continue
		}

		if session != nil {
			t.Errorf("the %s session refused and handed back a session anyway", backend)
		}

		if !derrors.IsNotSupported(err) {
			t.Errorf("the %s session returned %v, want CodeNotSupported", backend, err)
		}
	}
}
