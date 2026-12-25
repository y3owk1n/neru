//go:build linux

package linux

import (
	"errors"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// wmPIDProperty is the EWMH property these results come from. Each message
// must mention it.
const wmPIDProperty = "_NET_WM_PID"

// TestX11WindowPIDError expects errNoWindowPID only for the absent property.
// It is separate from errNoFocusedWindow because a window does have focus here.
func TestX11WindowPIDError(t *testing.T) {
	tests := []struct {
		name     string
		result   x11WindowPIDResult
		wantErr  bool
		wantCode derrors.Code
		// wantWords are substrings the message must contain to identify the
		// result.
		wantWords []string
	}{
		{
			name:    "a pid that was read is not an error",
			result:  x11WindowPIDFound,
			wantErr: false,
		},
		{
			name:      "a window that advertises no pid is not supported, not failed",
			result:    x11WindowPIDAbsent,
			wantErr:   true,
			wantCode:  derrors.CodeNotSupported,
			wantWords: []string{wmPIDProperty, "no"},
		},
		{
			name:      "a window that closed names itself",
			result:    x11WindowPIDWindowGone,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{wmPIDProperty, "closed"},
		},
		{
			name:      "a failed property read names itself",
			result:    x11WindowPIDQueryFailed,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{"XGetWindowProperty", wmPIDProperty},
		},
		{
			name:      "a malformed property names itself",
			result:    x11WindowPIDMalformed,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{wmPIDProperty, "malformed"},
		},
		{
			// The header may gain a sixth result before this switch does. It
			// must surface as a failure.
			name:      "an answer nobody has classified is a failure",
			result:    x11WindowPIDMalformed + 1,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{"unknown " + wmPIDProperty + " query result"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := x11WindowPIDError(testCase.result)

			if !testCase.wantErr {
				if err != nil {
					t.Fatalf("x11WindowPIDError(%v) = %v, want nil", testCase.result, err)
				}

				return
			}

			if err == nil {
				t.Fatalf(
					"x11WindowPIDError(%v) = nil, want %q",
					testCase.result,
					testCase.wantCode,
				)
			}

			if got := derrors.GetCode(err); got != testCase.wantCode {
				t.Errorf("x11WindowPIDError(%v) code = %q, want %q",
					testCase.result, got, testCase.wantCode)
			}

			wantSentinel := testCase.result == x11WindowPIDAbsent
			if got := errors.Is(err, errNoWindowPID); got != wantSentinel {
				t.Errorf("x11WindowPIDError(%v) wraps errNoWindowPID = %t, want %t",
					testCase.result, got, wantSentinel)
			}

			if errors.Is(err, errNoFocusedWindow) {
				t.Errorf("x11WindowPIDError(%v) = %v claims nothing has focus, but a "+
					"window was found", testCase.result, err)
			}

			for _, word := range testCase.wantWords {
				if !strings.Contains(err.Error(), word) {
					t.Errorf("x11WindowPIDError(%v) = %q, want it to mention %q",
						testCase.result, err.Error(), word)
				}
			}
		})
	}
}

func TestSystemAdapter_UnavailableNoPID(t *testing.T) {
	adapter := NewSystemAdapter(backendX11)
	feature := focusedAppFeature

	noPID := adapter.unavailableDetail(feature, x11WindowPIDError(x11WindowPIDAbsent))

	if strings.Contains(noPID, "unavailable") {
		t.Errorf("a window that advertises no pid is described as %q; it must not claim "+
			"the capability is unavailable", noPID)
	}

	for _, word := range []string{feature, backendX11, wmPIDProperty} {
		if !strings.Contains(noPID, word) {
			t.Errorf("the no-pid detail %q does not mention %q", noPID, word)
		}
	}

	// A window that closed during the query keeps the failure wording.
	broken := adapter.unavailableDetail(feature, x11WindowPIDError(x11WindowPIDWindowGone))
	if !strings.Contains(broken, "unavailable") {
		t.Errorf("a failed query is described as %q; it must still read as unavailable", broken)
	}
}
