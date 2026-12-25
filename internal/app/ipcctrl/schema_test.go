package ipcctrl_test

import (
	"context"
	"encoding/json"
	"image"
	"testing"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/config"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/event"
	"github.com/y3owk1n/neru/v2/internal/ipcschema"
	"github.com/y3owk1n/neru/v2/internal/ports"
	portmocks "github.com/y3owk1n/neru/v2/internal/ports/mocks"
	"github.com/y3owk1n/neru/v2/internal/schematest"
)

// IPC schema definitions checked by several cases.
const (
	statusDefinition = "status"
	cursorDefinition = "query_cursor"
	windowDefinition = "query_window"
)

// focusedBundleID is the app the query cases report as focused.
const focusedBundleID = "com.apple.Safari"

func TestReplies_Schema(t *testing.T) {
	schema := ipcSchema(t)
	controller := newTestController()

	status := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandStatus},
	)
	assertMatches(t, schema, "response", status)
	assertMatches(t, schema, statusDefinition, status.Data)

	described := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandDescribe},
	)
	assertMatches(t, schema, "response", described)
	assertMatches(t, schema, "describe", described.Data)

	toggle := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandToggleScrollInvert},
	)
	assertMatches(t, schema, "response", toggle)
	assertMatches(t, schema, "toggle_scroll_invert", toggle.Data)

	screenShare := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: domain.CommandToggleScreenShare},
	)
	assertMatches(t, schema, "response", screenShare)

	// Elsewhere the toggle is refused, with no data.
	if config.HidesFromScreenShareHere() {
		assertMatches(t, schema, "toggle_screen_share", screenShare.Data)
	}

	refused := controller.HandleCommand(
		context.Background(),
		ipc.Command{Action: "no-such-command"},
	)
	assertMatches(t, schema, "response", refused)

	assertMatches(
		t,
		schema,
		"request",
		ipc.Command{Action: actionHints, Args: []string{"--action=left_click"}},
	)
}

func TestQueryReplies_Schema(t *testing.T) {
	schema := ipcSchema(t)

	displays := func(context.Context) ([]ports.Screen, error) { return twoDisplays(), nil }
	cursorAt := func(point image.Point) func(context.Context) (image.Point, error) {
		return func(context.Context) (image.Point, error) { return point, nil }
	}
	window := func(found bool) func(context.Context) (image.Rectangle, bool, error) {
		return func(context.Context) (image.Rectangle, bool, error) {
			return image.Rect(100, 50, 900, 650), found, nil
		}
	}
	app := &portmocks.MockAccessibilityPort{
		FocusedAppBundleIDFunc: func(context.Context) (string, error) { return focusedBundleID, nil },
	}

	tests := []struct {
		name       string
		definition string
		action     string
		system     *portmocks.MockSystemPort
	}{
		{
			"displays",
			"query_displays",
			domain.CommandQueryDisplays,
			&portmocks.MockSystemPort{ScreensFunc: displays},
		},
		{"no displays", "query_displays", domain.CommandQueryDisplays, &portmocks.MockSystemPort{}},
		{
			"cursor on a display",
			cursorDefinition,
			domain.CommandQueryCursor,
			&portmocks.MockSystemPort{
				ScreensFunc:        displays,
				CursorPositionFunc: cursorAt(image.Pt(10, 10)),
			},
		},
		{
			"cursor on no display", cursorDefinition, domain.CommandQueryCursor,
			&portmocks.MockSystemPort{CursorPositionFunc: cursorAt(image.Pt(-5000, -5000))},
		},
		{
			"focused window", windowDefinition, domain.CommandQueryWindow,
			&portmocks.MockSystemPort{FocusedWindowBoundsFunc: window(true)},
		},
		{
			"no focused window", windowDefinition, domain.CommandQueryWindow,
			&portmocks.MockSystemPort{FocusedWindowBoundsFunc: window(false)},
		},
		{"app", "query_app", domain.CommandQueryApp, &portmocks.MockSystemPort{}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resp := queryWith(t, testCase.system, app, testCase.action)
			if !resp.Success {
				t.Fatalf("%s failed: %s (%s)", testCase.action, resp.Message, resp.Code)
			}

			assertMatches(t, schema, "response", resp)
			assertMatches(t, schema, testCase.definition, resp.Data)
		})
	}
}

func TestWatchLines_Schema(t *testing.T) {
	schema := ipcSchema(t)
	bus := event.NewBus(nil)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	lines, _ := watchLines(ctx, t, watchController(bus), nil)

	assertMatches(t, schema, "watch_line", nextLine(t, lines))

	bus.Publish(
		event.Event{
			Name:   event.Select,
			Mode:   actionHints,
			Action: "left_click",
			Point:  image.Pt(3, 4),
		},
	)
	assertMatches(t, schema, "watch_line", nextLine(t, lines))
}

func TestPublishedSchema_NonWireFormat(t *testing.T) {
	schema := ipcSchema(t)

	tests := []struct {
		name       string
		definition string
		document   string
	}{
		{"status without its mode", statusDefinition, `{"enabled":true}`},
		{"request with an unknown field", "request", `{"action":"status","params":{}}`},
		{
			"cursor x that is a string",
			cursorDefinition,
			`{"x":"1","y":2,"display":null,"display_index":null}`,
		},
		{"window that is not an object", windowDefinition, `[1]`},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var document any

			err := json.Unmarshal([]byte(testCase.document), &document)
			if err != nil {
				t.Fatalf("json.Unmarshal() error = %v", err)
			}

			if check(schema, testCase.definition, document) == nil {
				t.Errorf("the %s schema accepted %s", testCase.definition, testCase.document)
			}
		})
	}
}

func ipcSchema(t *testing.T) map[string]any {
	t.Helper()

	out, err := ipcschema.Render()
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var schema map[string]any

	err = json.Unmarshal(out, &schema)
	if err != nil {
		t.Fatalf("the IPC schema is not JSON: %v", err)
	}

	return schema
}

// assertMatches checks value, decoded as a client would, against one
// definition.
func assertMatches(t *testing.T, schema map[string]any, definition string, value any) {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%T) error = %v", value, err)
	}

	var document any

	err = json.Unmarshal(encoded, &document)
	if err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", encoded, err)
	}

	err = check(schema, definition, document)
	if err != nil {
		t.Errorf("%s: %v\n%s", definition, err, encoded)
	}
}

func check(schema map[string]any, definition string, document any) error {
	definitions, _ := schema["definitions"].(map[string]any)
	node, _ := definitions[definition].(map[string]any)

	return schematest.Check(schema, node, document, definition)
}
