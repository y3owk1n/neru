package ipcctrl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/parity"
	"github.com/y3owk1n/neru/v2/internal/domain/state"
)

const (
	// toggleCommand is the command name parse failures report.
	toggleCommand = domain.CommandToggleScrollInvert

	stateOnArg  = flagState + "=" + toggleStateOn
	stateOffArg = flagState + "=" + toggleStateOff

	// blankArg is accidental whitespace from a caller.
	blankArg = "   "
)

func TestParseToggleState_Forms(t *testing.T) {
	t.Parallel()

	wantOn, wantOff := true, false

	tests := []struct {
		name string
		args []string
		want *bool
	}{
		{name: "no flag toggles", args: nil, want: nil},
		{name: "empty args toggle", args: []string{"", blankArg}, want: nil},
		{name: "inline on", args: []string{stateOnArg}, want: &wantOn},
		{name: "inline off", args: []string{stateOffArg}, want: &wantOff},
		{name: "separate on", args: []string{flagState, toggleStateOn}, want: &wantOn},
		{name: "separate off", args: []string{flagState, toggleStateOff}, want: &wantOff},
		{name: "explicit toggle", args: []string{flagState + "=" + toggleStateToggle}, want: nil},
		{name: "last one wins", args: []string{stateOnArg, stateOffArg}, want: &wantOff},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, errResponse := parseToggleState(toggleCommand, testCase.args)
			if errResponse != nil {
				t.Fatalf("parseToggleState(%v) = %+v, want success", testCase.args, errResponse)
			}

			switch {
			case testCase.want == nil && got != nil:
				t.Fatalf("parseToggleState(%v) = %t, want toggle", testCase.args, *got)
			case testCase.want != nil && got == nil:
				t.Fatalf("parseToggleState(%v) = toggle, want %t", testCase.args, *testCase.want)
			case testCase.want != nil && *got != *testCase.want:
				t.Fatalf("parseToggleState(%v) = %t, want %t", testCase.args, *got, *testCase.want)
			}
		})
	}
}

func TestParseToggleState_BadInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "unknown value", args: []string{flagState + "=maybe"}},
		{name: "empty value", args: []string{flagState + "="}},
		// The value is missing. Taking the next flag as the value would turn a typo
		// into a state change.
		{name: "flag as value", args: []string{flagState, stateOnArg}},
		{name: "missing value at end", args: []string{flagState}},
		{name: "unknown flag", args: []string{"--force"}},
		{name: "bare argument", args: []string{"on"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, errResponse := parseToggleState(toggleCommand, testCase.args)
			if errResponse == nil {
				t.Fatalf("parseToggleState(%v) = %v, want a rejection", testCase.args, got)
			}

			if errResponse.Success || errResponse.Code != ipc.CodeInvalidInput {
				t.Fatalf(
					"parseToggleState(%v) = %+v, want invalid input",
					testCase.args,
					errResponse,
				)
			}

			if !strings.Contains(errResponse.Message, toggleCommand) {
				t.Fatalf("message %q does not name the command", errResponse.Message)
			}
		})
	}
}

func TestHandleToggleScrollInvert_Converges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		initial bool
		args    []string
		want    bool
	}{
		{name: "toggle from off", initial: false, args: nil, want: true},
		{name: "toggle from on", initial: true, args: nil, want: false},
		{name: "on from off", initial: false, args: []string{stateOnArg}, want: true},
		// Asking for the current state isn't a flip, so repeating the call doesn't
		// undo it.
		{name: "on from on", initial: true, args: []string{stateOnArg}, want: true},
		{name: "off from on", initial: true, args: []string{stateOffArg}, want: false},
		{name: "off from off", initial: false, args: []string{stateOffArg}, want: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			appState := state.NewAppState()
			appState.SetScrollInverted(testCase.initial)

			handler := &Controller{AppState: appState, Logger: zap.NewNop()}

			resp := handler.handleToggleScrollInvert(
				context.Background(),
				ipc.Command{Args: testCase.args},
			)
			if !resp.Success {
				t.Fatalf("handleToggleScrollInvert(%v) = %+v, want success", testCase.args, resp)
			}

			if got := appState.IsScrollInverted(); got != testCase.want {
				t.Fatalf("scroll inverted = %t, want %t", got, testCase.want)
			}

			assertToggleData(t, resp, "inverted", testCase.want)
		})
	}
}

func TestHandleToggleScrollInvert_BadState(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()
	appState.SetScrollInverted(true)

	handler := &Controller{AppState: appState, Logger: zap.NewNop()}

	resp := handler.handleToggleScrollInvert(
		context.Background(),
		ipc.Command{Args: []string{flagState + "=maybe"}},
	)
	if resp.Success || resp.Code != ipc.CodeInvalidInput {
		t.Fatalf("handleToggleScrollInvert() = %+v, want invalid input", resp)
	}

	// A rejected command changes nothing.
	if !appState.IsScrollInverted() {
		t.Fatal("scroll inverted = false, want the state left untouched by a rejected command")
	}
}

func TestHandleToggleScreenShare_Converges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		initial bool
		args    []string
		want    bool
	}{
		{name: "toggle from visible", initial: false, args: nil, want: true},
		{name: "toggle from hidden", initial: true, args: nil, want: false},
		// "on" means hidden.
		{name: "on hides", initial: false, args: []string{stateOnArg}, want: true},
		{
			name:    "on from hidden",
			initial: true,
			args:    []string{flagState, toggleStateOn},
			want:    true,
		},
		{name: "off shows", initial: true, args: []string{stateOffArg}, want: false},
		{name: "off from visible", initial: false, args: []string{stateOffArg}, want: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			appState := state.NewAppState()
			appState.SetHiddenForScreenShare(testCase.initial)

			handler := &Controller{
				AppState: appState,
				Logger:   zap.NewNop(),
				platform: parity.Current,
			}
			handler.platform = func() (parity.Platform, bool) { return parity.Darwin, true }

			resp := handler.handleToggleScreenShare(
				context.Background(),
				ipc.Command{Args: testCase.args},
			)
			if !resp.Success {
				t.Fatalf("handleToggleScreenShare(%v) = %+v, want success", testCase.args, resp)
			}

			if got := appState.IsHiddenForScreenShare(); got != testCase.want {
				t.Fatalf("hidden for screen share = %t, want %t", got, testCase.want)
			}

			assertToggleData(t, resp, "hidden", testCase.want)
		})
	}
}

func TestHandleToggleScreenShare_OnLinux(t *testing.T) {
	t.Parallel()

	appState := state.NewAppState()

	handler := &Controller{AppState: appState, Logger: zap.NewNop(), platform: parity.Current}
	handler.platform = func() (parity.Platform, bool) { return parity.Linux, true }

	resp := handler.handleToggleScreenShare(context.Background(), ipc.Command{})
	if resp.Success || resp.Code != ipc.CodeNotSupported {
		t.Fatalf("handleToggleScreenShare() = %+v, want %s", resp, ipc.CodeNotSupported)
	}

	if appState.IsHiddenForScreenShare() {
		t.Error("hidden for screen share = true after a refused toggle")
	}
}

// assertToggleData checks the boolean a toggle response reports, which
// callers read to confirm the state.
func assertToggleData(t *testing.T, resp ipc.Response, key string, want bool) {
	t.Helper()

	// Read off the wire, as a client does.
	encoded, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatalf("json.Marshal(%T) error = %v", resp.Data, err)
	}

	var data map[string]any

	err = json.Unmarshal(encoded, &data)
	if err != nil {
		t.Fatalf("response data %s is not a JSON object: %v", encoded, err)
	}

	if got, isBool := data[key].(bool); !isBool || got != want {
		t.Fatalf("response data[%q] = %v, want %t", key, data[key], want)
	}
}
