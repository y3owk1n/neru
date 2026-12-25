//go:build linux

package linux

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ports"
)

func TestPipewireCaptureError_OwnWording(t *testing.T) {
	tests := []struct {
		name          string
		status        captureStatus
		wantSubstring string
		wantAbsent    string
	}{
		{
			name:          "no PipeWire connection",
			status:        captureStatusNoDisplay,
			wantSubstring: "pipewire",
			wantAbsent:    "display server",
		},
		{
			name:          "PipeWire refused the stream",
			status:        captureStatusNoProtocol,
			wantSubstring: "PipeWire refused",
			wantAbsent:    "wlr-screencopy",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := pipewireCaptureError(testCase.status)
			if err == nil {
				t.Fatal("pipewireCaptureError() = nil, want an error")
			}

			if !strings.Contains(err.Error(), testCase.wantSubstring) {
				t.Errorf("error = %q, which does not mention %q",
					err.Error(), testCase.wantSubstring)
			}

			if strings.Contains(err.Error(), testCase.wantAbsent) {
				t.Errorf("error = %q, which still borrows %q",
					err.Error(), testCase.wantAbsent)
			}
		})
	}
}

func TestPipewireCaptureError_NamesKDE(t *testing.T) {
	for _, status := range []captureStatus{
		captureStatusFailed,
		captureStatusTimeout,
	} {
		err := pipewireCaptureError(status)
		if err == nil {
			t.Fatalf("pipewireCaptureError(%d) = nil, want an error", status)
		}

		if !strings.Contains(err.Error(), captureLabelPortal) {
			t.Errorf("error = %q, which does not name %q", err.Error(), captureLabelPortal)
		}
	}
}

func TestPipewireCaptureError_Retriable(t *testing.T) {
	for _, status := range []captureStatus{
		captureStatusNoDisplay,
		captureStatusNoProtocol,
		captureStatusFormat,
	} {
		err := pipewireCaptureError(status)
		if derrors.IsNotSupported(err) {
			t.Errorf(
				"pipewireCaptureError(%d) is CodeNotSupported, want a retriable failure: %v",
				status,
				err,
			)
		}
	}
}

// TestKdeCaptureRegion_NoStoredGrant keeps the
// consent dialog off hint refresh, which runs under the handler lock.
func TestKdeCaptureRegion_NoStoredGrant(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	img, err := kdeCaptureRegion(context.Background(), twoMonitorStreams()[0].bounds, true)
	if err == nil {
		t.Fatal("kdeCaptureRegion() error = nil, want a refusal with no grant stored")
	}

	if img != nil {
		t.Error("kdeCaptureRegion returned an image alongside its error")
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("error code = %q, want %q", derrors.GetCode(err), derrors.CodeNotSupported)
	}
}

func TestSystemAdapter_CheckCapture(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	tests := []struct {
		name    string
		backend string
		want    bool
	}{
		{name: "X11 has no gate", backend: backendX11, want: true},
		{name: "wlroots has no gate", backend: backendWaylandWlroots, want: true},
		{
			name:    "KDE reports the portal's consent",
			backend: backendWaylandKDE,
			// nativeBackendsCompiledIn is false with CGO_ENABLED=0, where there's no
			// capture to gate. With cgo, no session exists here.
			want: !nativeBackendsCompiledIn,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			adapter := NewSystemAdapter(testCase.backend)

			got := adapter.CheckScreenCapturePermission(context.Background())
			if got != testCase.want {
				t.Errorf("CheckScreenCapturePermission() = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestSystemAdapter_RequestCapture(t *testing.T) {
	for _, backend := range []string{backendX11, backendWaylandWlroots} {
		t.Run(backend, func(t *testing.T) {
			adapter := NewSystemAdapter(backend)

			got := adapter.RequestScreenCapturePermission(context.Background())
			if got != ports.ScreenCaptureGranted {
				t.Errorf("RequestScreenCapturePermission() = %v, want granted", got)
			}
		})
	}
}

func TestRequestScreenCastConsent_Canceled(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := requestScreenCastConsent(ctx)
	if got != ports.ScreenCaptureCanceled {
		t.Errorf("requestScreenCastConsent() = %v, want canceled", got)
	}
}

// TestScreenCastConsentHeld_MutexHeld follows the
// ports.SystemPort rule that a Granted consent is followed by a true
// permission check.
func TestScreenCastConsentHeld_MutexHeld(t *testing.T) {
	state := globalScreenCastState

	state.mu.Lock()

	t.Cleanup(func() {
		state.ready.Store(false)
		state.mu.Unlock()
	})

	if screenCastConsentHeld() {
		t.Error("consent reported held with no session established")
	}

	// What a granted consent does, from inside the hold the grant takes.
	state.ready.Store(true)

	answered := make(chan bool, 1)

	go func() { answered <- screenCastConsentHeld() }()

	select {
	case held := <-answered:
		if !held {
			t.Error("consent reported not held while the mutex was busy, " +
				"which would drop the activation the user just approved")
		}
	case <-time.After(time.Second):
		t.Fatal("screenCastConsentHeld blocked on the session mutex; it runs under " +
			"the mode handler's lock and must never wait")
	}
}
