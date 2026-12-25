//go:build linux

package linux

import (
	"strings"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

func TestX11BoundsForActiveWindow(t *testing.T) {
	tests := []struct {
		name         string
		result       x11ActiveWindowResult
		wantGeometry bool
		wantErr      bool
		wantCode     derrors.Code
	}{
		{
			name:         "a found window is worth asking about",
			result:       x11ActiveWindowFound,
			wantGeometry: true,
		},
		{
			// The only nil error case. The display replied, so widening to
			// the active screen is correct.
			name:   "an unfocused desktop reports no bounds and no failure",
			result: x11ActiveWindowNone,
		},
		{
			name:     "a display no live window manager owns is a failure",
			result:   x11ActiveWindowNoWindowManager,
			wantErr:  true,
			wantCode: derrors.CodeActionFailed,
		},
		{
			name:     "a failed property read is a failure",
			result:   x11ActiveWindowQueryFailed,
			wantErr:  true,
			wantCode: derrors.CodeActionFailed,
		},
		{
			name:     "a malformed property is a failure",
			result:   x11ActiveWindowMalformed,
			wantErr:  true,
			wantCode: derrors.CodeActionFailed,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			readGeometry, err := x11ShouldReadWindowGeometry(testCase.result)

			if readGeometry != testCase.wantGeometry {
				t.Errorf("x11ShouldReadWindowGeometry(%v) geometry = %v, want %v",
					testCase.result, readGeometry, testCase.wantGeometry)
			}

			if !testCase.wantErr {
				if err != nil {
					t.Fatalf("x11ShouldReadWindowGeometry(%v) = %v, want nil error",
						testCase.result, err)
				}

				return
			}

			if err == nil {
				t.Fatalf("x11ShouldReadWindowGeometry(%v) = nil, want %q",
					testCase.result, testCase.wantCode)
			}

			if got := derrors.GetCode(err); got != testCase.wantCode {
				t.Errorf("x11ShouldReadWindowGeometry(%v) code = %q, want %q",
					testCase.result, got, testCase.wantCode)
			}
		})
	}
}

func TestX11WindowGeometryError(t *testing.T) {
	err := x11WindowGeometryError()
	if err == nil {
		t.Fatal("x11WindowGeometryError() = nil, want a failure")
	}

	if got := derrors.GetCode(err); got != derrors.CodeActionFailed {
		t.Errorf("x11WindowGeometryError() code = %q, want %q", got, derrors.CodeActionFailed)
	}

	if derrors.IsNotSupported(err) {
		t.Error("x11WindowGeometryError() reports CodeNotSupported, so a caller would " +
			"read a live X11 session as one that cannot answer at all")
	}

	for _, word := range []string{"XGetWindowAttributes", "XTranslateCoordinates"} {
		if !strings.Contains(err.Error(), word) {
			t.Errorf("x11WindowGeometryError() = %q, want it to mention %q", err.Error(), word)
		}
	}
}
