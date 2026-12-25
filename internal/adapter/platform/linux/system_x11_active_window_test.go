//go:build linux

package linux

import (
	"errors"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// activeWindowProperty is the EWMH property these results come from. Each
// failure message must mention it.
const activeWindowProperty = "_NET_ACTIVE_WINDOW"

// supportingWMCheckProperty tells a live window manager from one that exited
// and left its properties on the root window.
const supportingWMCheckProperty = "_NET_SUPPORTING_WM_CHECK"

// focusedAppFeature is the capability label `neru doctor` prints these under.
const focusedAppFeature = "focused-app inspection"

// TestX11ActiveWindowQueryError expects errNoFocusedWindow only for the
// unfocused desktop. `neru doctor` uses that sentinel to pick its wording.
func TestX11ActiveWindowQueryError(t *testing.T) {
	tests := []struct {
		name     string
		result   x11ActiveWindowResult
		wantErr  bool
		wantCode derrors.Code
		// wantWords are substrings the message must contain to identify the
		// failure.
		wantWords []string
	}{
		{
			name:    "a found window is not an error",
			result:  x11ActiveWindowFound,
			wantErr: false,
		},
		{
			name:      "nothing focused is not supported, not failed",
			result:    x11ActiveWindowNone,
			wantErr:   true,
			wantCode:  derrors.CodeNotSupported,
			wantWords: []string{"no window", "focus"},
		},
		{
			// Root window properties outlive their client, so a killed window
			// manager leaves _NET_SUPPORTED behind. Only the
			// _NET_SUPPORTING_WM_CHECK handshake fails.
			name:      "no live EWMH window manager names itself",
			result:    x11ActiveWindowNoWindowManager,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{activeWindowProperty, supportingWMCheckProperty, "window manager"},
		},
		{
			name:      "a failed property read names itself",
			result:    x11ActiveWindowQueryFailed,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{"XGetWindowProperty", activeWindowProperty},
		},
		{
			name:      "a malformed property names itself",
			result:    x11ActiveWindowMalformed,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{activeWindowProperty, "malformed"},
		},
		{
			// The header may gain a sixth result before this switch does. It
			// must surface as a failure.
			name:      "an answer nobody has classified is a failure",
			result:    x11ActiveWindowMalformed + 1,
			wantErr:   true,
			wantCode:  derrors.CodeActionFailed,
			wantWords: []string{"unknown " + activeWindowProperty + " query result"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := x11ActiveWindowQueryError(testCase.result)

			if !testCase.wantErr {
				if err != nil {
					t.Fatalf("x11ActiveWindowQueryError(%v) = %v, want nil", testCase.result, err)
				}

				return
			}

			if err == nil {
				t.Fatalf(
					"x11ActiveWindowQueryError(%v) = nil, want %q",
					testCase.result,
					testCase.wantCode,
				)
			}

			if got := derrors.GetCode(err); got != testCase.wantCode {
				t.Errorf("x11ActiveWindowQueryError(%v) code = %q, want %q",
					testCase.result, got, testCase.wantCode)
			}

			wantSentinel := testCase.result == x11ActiveWindowNone
			if got := errors.Is(err, errNoFocusedWindow); got != wantSentinel {
				t.Errorf("x11ActiveWindowQueryError(%v) wraps errNoFocusedWindow = %t, want %t",
					testCase.result, got, wantSentinel)
			}

			for _, word := range testCase.wantWords {
				if !strings.Contains(err.Error(), word) {
					t.Errorf("x11ActiveWindowQueryError(%v) = %q, want it to mention %q",
						testCase.result, err.Error(), word)
				}
			}
		})
	}
}

func TestSystemAdapter_UnavailableUnfocused(t *testing.T) {
	adapter := NewSystemAdapter(backendX11)
	feature := focusedAppFeature

	unfocused := adapter.unavailableDetail(feature, x11ActiveWindowQueryError(x11ActiveWindowNone))

	if strings.Contains(unfocused, "unavailable") {
		t.Errorf("an unfocused desktop is described as %q; it must not claim the "+
			"capability is unavailable", unfocused)
	}

	for _, word := range []string{feature, backendX11, "focus"} {
		if !strings.Contains(unfocused, word) {
			t.Errorf("the unfocused-desktop detail %q does not mention %q", unfocused, word)
		}
	}

	// A real failure keeps the original wording.
	broken := adapter.unavailableDetail(
		feature,
		x11ActiveWindowQueryError(x11ActiveWindowNoWindowManager),
	)
	if !strings.Contains(broken, "unavailable") {
		t.Errorf("a failed query is described as %q; it must still read as unavailable", broken)
	}
}
