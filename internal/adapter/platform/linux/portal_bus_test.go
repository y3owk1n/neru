//go:build linux

package linux

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Transport shared by both KDE grants: the reply object path, the bus dial, and
// the two mappings the restore policy branches on. RemoteDesktop and ScreenCast
// must behave the same here.

// TestPortalRequestPath_SenderName follows the portal
// spec. A wrong path hangs silently.
func TestPortalRequestPath_SenderName(t *testing.T) {
	tests := []struct {
		name        string
		sender      string
		handleToken string
		want        dbus.ObjectPath
	}{
		{
			name:        "unique name loses its colon and gains underscores",
			sender:      ":1.42",
			handleToken: "neru_1",
			want:        "/org/freedesktop/portal/desktop/request/1_42/neru_1",
		},
		{
			name:        "every dot is replaced, not just the first",
			sender:      ":1.2.3",
			handleToken: "tok",
			want:        "/org/freedesktop/portal/desktop/request/1_2_3/tok",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := portalRequestPath(testCase.sender, testCase.handleToken)
			if got != testCase.want {
				t.Errorf("portalRequestPath(%q, %q) = %q, want %q",
					testCase.sender, testCase.handleToken, got, testCase.want)
			}
		})
	}
}

func TestPortalHandleToken_ValidPathElement(t *testing.T) {
	valid := regexp.MustCompile(`^[A-Za-z0-9_]+$`)

	seen := make(map[string]bool)

	for range 32 {
		token := portalHandleToken()
		if !valid.MatchString(token) {
			t.Fatalf("portalHandleToken() = %q, want only [A-Za-z0-9_]", token)
		}

		if seen[token] {
			t.Fatalf("portalHandleToken() repeated %q; a reused handle would "+
				"collide with an in-flight request", token)
		}

		seen[token] = true
	}
}

func TestPortalCallFailed_NoErrorBody(t *testing.T) {
	busError := dbus.Error{
		Name: "org.freedesktop.portal.Error.InvalidArgument",
		Body: []any{"restore_token 'secret-credential' is not valid"},
	}

	err := portalCallFailed(busError, "the portal refused SelectDevices")
	if err == nil {
		t.Fatal("portalCallFailed() = nil, want an error")
	}

	if strings.Contains(err.Error(), "secret-credential") {
		t.Errorf("error carries the bus error body: %q", err.Error())
	}

	if !strings.Contains(err.Error(), busError.Name) {
		t.Errorf("error = %q, want it to name %q", err.Error(), busError.Name)
	}
}

func TestPortalCallFailed_Timeout(t *testing.T) {
	err := portalCallFailed(context.DeadlineExceeded, "the portal refused Start")

	if !derrors.IsCode(err, derrors.CodeTimeout) {
		t.Errorf("portalCallFailed(DeadlineExceeded) code = %q, want %q",
			derrors.GetCode(err), derrors.CodeTimeout)
	}

	if storedGrantPresumedDead(err) {
		t.Error("a timed-out call marks the stored grant dead, want it kept")
	}
}

func TestPortalBusConnection_DialFailures(t *testing.T) {
	tests := []struct {
		name     string
		dialer   func(chan<- struct{}, <-chan struct{}) *sessionBusDialer
		outlast  bool
		wantCode derrors.Code
		wantSays string
	}{
		{
			name: "nothing to dial",
			dialer: func(chan<- struct{}, <-chan struct{}) *sessionBusDialer {
				return &sessionBusDialer{
					policy:  refuseWhileDialing,
					connect: func() (*dbus.Conn, error) { return nil, errNoBus },
				}
			},
			wantCode: derrors.CodeNotSupported,
			wantSays: "no reachable D-Bus session bus",
		},
		{
			name: "a dial that outlasts the caller",
			dialer: func(dials chan<- struct{}, release <-chan struct{}) *sessionBusDialer {
				return &sessionBusDialer{
					policy:  refuseWhileDialing,
					connect: wedgedConnect(dials, release),
				}
			},
			outlast:  true,
			wantCode: derrors.CodeTimeout,
			wantSays: "did not accept a connection in time",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			release := make(chan struct{})
			defer close(release)

			dials := make(chan struct{}, 1)
			dialer := testCase.dialer(dials, release)

			ctx, cancel := context.WithTimeout(context.Background(), dialTestBudget)
			defer cancel()

			_, err := portalBusConnection(ctx, dialer)
			if err == nil {
				t.Fatal("portalBusConnection() = nil, want the reason there is no connection")
			}

			if !derrors.IsCode(err, testCase.wantCode) {
				t.Errorf("code = %q, want %q", derrors.GetCode(err), testCase.wantCode)
			}

			if !strings.Contains(err.Error(), testCase.wantSays) {
				t.Errorf("error = %q, want it to say %q", err.Error(), testCase.wantSays)
			}

			if !testCase.outlast {
				return
			}

			// The dial is still pending and the input path holds the keyboard grab
			// here. A new caller is turned away.
			refused, cancelRefused := context.WithTimeout(context.Background(), dialTestBudget)
			defer cancelRefused()

			_, err = portalBusConnection(refused, dialer)
			if !derrors.IsCode(err, derrors.CodeTimeout) {
				t.Errorf("a refused caller got code %q, want %q",
					derrors.GetCode(err), derrors.CodeTimeout)
			}

			if !strings.Contains(err.Error(), "is still unanswered") {
				t.Errorf("a refused caller was told %q, which does not say a dial is stuck",
					err.Error())
			}
		})
	}
}

func TestPortalResponseError_Cancelation(t *testing.T) {
	tests := []struct {
		name     string
		code     uint32
		wantErr  bool
		canceled bool
	}{
		{name: "success", code: portalResponseSuccess},
		{name: "user canceled", code: portalResponseCanceled, wantErr: true, canceled: true},
		{name: "ended by other means", code: portalResponseEnded, wantErr: true},
		{name: "unknown code", code: 99, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := portalResponseError(portalNameRemoteDesktop, testCase.code)

			if (err != nil) != testCase.wantErr {
				t.Fatalf(
					"portalResponseError(%d) = %v, wantErr %v",
					testCase.code,
					err,
					testCase.wantErr,
				)
			}

			if got := errors.Is(err, errPortalRequestCanceled); got != testCase.canceled {
				t.Errorf("errors.Is(err, errPortalRequestCanceled) = %v, want %v",
					got, testCase.canceled)
			}
		})
	}
}
