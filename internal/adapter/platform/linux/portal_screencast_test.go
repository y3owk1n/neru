//go:build linux

package linux

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// twoMonitorStreams is two monitors side by side in Neru's global top-left
// logical space. Plasma with screencasting v6 reports this directly.
// placeScreenCastStreams builds it for released Plasma, which gives only a size.
func twoMonitorStreams() []screenCastStream {
	return []screenCastStream{
		{nodeID: 41, bounds: image.Rect(0, 0, 1920, 1080), positioned: true},
		{nodeID: 42, bounds: image.Rect(1920, 0, 3840, 1080), positioned: true},
	}
}

func TestSelectScreenCastStream_HoldsRegion(t *testing.T) {
	stream, local, err := selectScreenCastStream(
		twoMonitorStreams(),
		image.Rect(2020, 100, 2420, 400),
	)
	if err != nil {
		t.Fatalf("selectScreenCastStream() error = %v", err)
	}

	if stream.nodeID != 42 {
		t.Errorf("stream.nodeID = %d, want 42", stream.nodeID)
	}

	want := image.Rect(100, 100, 500, 400)
	if local != want {
		t.Errorf("local region = %v, want %v", local, want)
	}
}

// TestSelectScreenCastStream_NoMonitor is for #1459.
func TestSelectScreenCastStream_NoMonitor(t *testing.T) {
	tests := []struct {
		name   string
		region image.Rectangle
	}{
		{name: "spans both monitors", region: image.Rect(1820, 100, 2020, 400)},
		{name: "runs off the right edge", region: image.Rect(3700, 0, 4000, 200)},
		{name: "starts above the top edge", region: image.Rect(10, -50, 110, 50)},
		{name: "on no monitor at all", region: image.Rect(5000, 5000, 5100, 5100)},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, _, err := selectScreenCastStream(twoMonitorStreams(), testCase.region)
			if err == nil {
				t.Fatal("selectScreenCastStream() error = nil, want a refusal")
			}

			if !derrors.IsCode(err, derrors.CodeActionFailed) {
				t.Errorf("error code = %q, want %q",
					derrors.GetCode(err), derrors.CodeActionFailed)
			}
		})
	}
}

func TestSelectScreenCastStream_NoGeometry(t *testing.T) {
	streams := []screenCastStream{{nodeID: 7}}

	_, _, err := selectScreenCastStream(streams, image.Rect(0, 0, 100, 100))
	if err == nil {
		t.Fatal("selectScreenCastStream() error = nil, want a refusal")
	}

	if !strings.Contains(err.Error(), "no size") {
		t.Errorf("error = %q, want it to name the missing size", err.Error())
	}
}

func TestSelectScreenCastStream_NoStreams(t *testing.T) {
	_, _, err := selectScreenCastStream(nil, image.Rect(0, 0, 100, 100))
	if err == nil {
		t.Fatal("selectScreenCastStream() error = nil, want a refusal")
	}
}

func TestScreenCastSelectSourcesOptions(t *testing.T) {
	options := screenCastSelectSourcesOptions(storedToken)

	types, isUint := options["types"].Value().(uint32)
	if !isUint || types != screenCastSourceMonitor {
		t.Errorf("types = %v, want monitors only (%d)", options["types"], screenCastSourceMonitor)
	}

	multiple, isBool := options["multiple"].Value().(bool)
	if !isBool || !multiple {
		t.Errorf("multiple = %v, want true so a region on any screen can be captured",
			options["multiple"])
	}

	cursor, isUint := options["cursor_mode"].Value().(uint32)
	if !isUint || cursor != screenCastCursorHidden {
		t.Errorf("cursor_mode = %v, want hidden (%d)", options["cursor_mode"],
			screenCastCursorHidden)
	}

	persist, isUint := options["persist_mode"].Value().(uint32)
	if !isUint || persist != portalPersistUntilRevoked {
		t.Errorf("persist_mode = %v, want %d", options["persist_mode"], portalPersistUntilRevoked)
	}

	token, isString := options[portalRestoreTokenKey].Value().(string)
	if !isString || token != storedToken {
		t.Errorf("restore_token = %v, want the stored token", options[portalRestoreTokenKey])
	}
}

func TestScreenCastSelectSourcesOptions_OmitsTheRestoreTokenWhenThereIsNothingToRestore(
	t *testing.T,
) {
	options := screenCastSelectSourcesOptions("")

	if _, ok := options[portalRestoreTokenKey]; ok {
		t.Errorf("options carry a restore_token key with nothing to restore: %v", options)
	}
}

// portalStreamReply builds a Start reply's streams entry as godbus decodes it.
// a(ua{sv}) arrives as a slice of two element slices, and each (ii) as a slice
// of int32.
func portalStreamReply(entries ...[]any) map[string]dbus.Variant {
	return map[string]dbus.Variant{"streams": dbus.MakeVariant(entries)}
}

func portalStreamEntry(nodeID uint32, x, y, width, height int32) []any {
	return []any{
		nodeID,
		map[string]dbus.Variant{
			"position": dbus.MakeVariant([]any{x, y}),
			"size":     dbus.MakeVariant([]any{width, height}),
		},
	}
}

// portalSizedStreamEntry is the stream released Plasma (5.27 to 6.5) reports,
// a size and source type with no position.
func portalSizedStreamEntry(nodeID uint32, width, height int32, mappingID string) []any {
	properties := map[string]dbus.Variant{
		"size":        dbus.MakeVariant([]any{width, height}),
		"source_type": dbus.MakeVariant(screenCastSourceMonitor),
	}
	if mappingID != "" {
		properties["mapping_id"] = dbus.MakeVariant(mappingID)
	}

	return []any{nodeID, properties}
}

// Connector names KWin reports for two outputs, as mapping ids and wl_output
// names.
const (
	leftOutputName  = "DP-1"
	rightOutputName = "DP-2"
)

func TestDecodeScreenCastStreams_NoPosition(t *testing.T) {
	streams := decodeScreenCastStreams(portalStreamReply(
		portalSizedStreamEntry(7, 1280, 800, ""),
		portalSizedStreamEntry(8, 1920, 1080, leftOutputName),
	))

	want := []screenCastStream{
		{nodeID: 7, bounds: image.Rect(0, 0, 1280, 800)},
		{nodeID: 8, bounds: image.Rect(0, 0, 1920, 1080), mappingID: leftOutputName},
	}
	if len(streams) != len(want) {
		t.Fatalf("decoded %+v, want %+v", streams, want)
	}

	for i := range want {
		if streams[i] != want[i] {
			t.Errorf("stream %d = %+v, want %+v", i, streams[i], want[i])
		}
	}
}

func TestPlaceScreenCastStreams_Unpositioned(t *testing.T) {
	sized := func(nodeID uint32, w, h int) screenCastStream {
		return screenCastStream{nodeID: nodeID, bounds: image.Rect(0, 0, w, h)}
	}
	placedAt := func(stream screenCastStream, bounds image.Rectangle) screenCastStream {
		stream.bounds = bounds
		stream.positioned = true

		return stream
	}

	left := image.Rect(0, 0, 1920, 1080)
	right := image.Rect(1920, 0, 3840, 1080)
	wide := image.Rect(1920, 0, 4480, 1440)

	tests := []struct {
		name    string
		streams []screenCastStream
		outputs []screenCastOutput
		want    []screenCastStream
	}{
		{
			name:    "single monitor with no outputs listed stays at the origin",
			streams: []screenCastStream{sized(7, 1280, 800)},
			want:    []screenCastStream{sized(7, 1280, 800)},
		},
		{
			name:    "different sizes find their own output",
			streams: []screenCastStream{sized(41, 1920, 1080), sized(42, 2560, 1440)},
			outputs: []screenCastOutput{{leftOutputName, left}, {rightOutputName, wide}},
			want: []screenCastStream{
				placedAt(sized(41, 1920, 1080), left),
				placedAt(sized(42, 2560, 1440), wide),
			},
		},
		{
			name:    "identical monitors pair off in order",
			streams: []screenCastStream{sized(41, 1920, 1080), sized(42, 1920, 1080)},
			outputs: []screenCastOutput{{leftOutputName, left}, {rightOutputName, right}},
			want: []screenCastStream{
				placedAt(sized(41, 1920, 1080), left),
				placedAt(sized(42, 1920, 1080), right),
			},
		},
		{
			name: "mapping id beats size and order",
			streams: []screenCastStream{
				{nodeID: 41, bounds: image.Rect(0, 0, 1920, 1080), mappingID: rightOutputName},
				sized(42, 1920, 1080),
			},
			outputs: []screenCastOutput{{leftOutputName, left}, {rightOutputName, right}},
			want: []screenCastStream{
				{nodeID: 41, bounds: right, positioned: true, mappingID: rightOutputName},
				placedAt(sized(42, 1920, 1080), left),
			},
		},
		{
			name: "a positioned stream is kept and its output not reused",
			streams: []screenCastStream{
				{nodeID: 41, bounds: left, positioned: true},
				sized(42, 1920, 1080),
			},
			outputs: []screenCastOutput{{leftOutputName, left}, {rightOutputName, right}},
			want: []screenCastStream{
				{nodeID: 41, bounds: left, positioned: true},
				placedAt(sized(42, 1920, 1080), right),
			},
		},
		{
			name:    "no output of that size stays at the origin",
			streams: []screenCastStream{sized(41, 1280, 800)},
			outputs: []screenCastOutput{{leftOutputName, left}},
			want:    []screenCastStream{sized(41, 1280, 800)},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			input := make([]screenCastStream, len(testCase.streams))
			copy(input, testCase.streams)

			placed := placeScreenCastStreams(input, testCase.outputs)

			for i := range testCase.want {
				if placed[i] != testCase.want[i] {
					t.Errorf("placed[%d] = %+v, want %+v", i, placed[i], testCase.want[i])
				}
			}

			for i := range input {
				if input[i] != testCase.streams[i] {
					t.Errorf("placeScreenCastStreams mutated its input at %d", i)
				}
			}
		})
	}
}

func TestDecodeScreenCastStreams_Positions(t *testing.T) {
	streams := decodeScreenCastStreams(portalStreamReply(
		portalStreamEntry(41, 0, 0, 1920, 1080),
		portalStreamEntry(42, 1920, 0, 1920, 1080),
	))

	want := twoMonitorStreams()
	if len(streams) != len(want) {
		t.Fatalf("decoded %d streams, want %d", len(streams), len(want))
	}

	for i, stream := range streams {
		if stream != want[i] {
			t.Errorf("stream %d = %+v, want %+v", i, stream, want[i])
		}
	}
}

func TestDecodeScreenCastStreams_NoGeometry(t *testing.T) {
	streams := decodeScreenCastStreams(portalStreamReply(
		[]any{uint32(7), map[string]dbus.Variant{}},
	))

	if len(streams) != 1 {
		t.Fatalf("decoded %d streams, want 1", len(streams))
	}

	if streams[0].nodeID != 7 {
		t.Errorf("nodeID = %d, want 7", streams[0].nodeID)
	}

	if !streams[0].bounds.Empty() {
		t.Errorf("bounds = %v, want the zero rectangle", streams[0].bounds)
	}
}

func TestDecodeScreenCastStreams_BadReply(t *testing.T) {
	tests := []struct {
		name    string
		results map[string]dbus.Variant
	}{
		{name: "no streams key", results: map[string]dbus.Variant{}},
		{
			name:    "streams is not a list of structs",
			results: map[string]dbus.Variant{"streams": dbus.MakeVariant("nonsense")},
		},
		{name: "a struct with no members", results: portalStreamReply([]any{})},
		{
			name:    "a node id that is not a number",
			results: portalStreamReply([]any{"41", map[string]dbus.Variant{}}),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := decodeScreenCastStreams(testCase.results); len(got) != 0 {
				t.Errorf("decoded %+v, want nothing", got)
			}
		})
	}
}

// screenCastAnswer builds a portal answer with a fresh restore token.
func screenCastAnswer(token string) screenCastGrant {
	return screenCastGrant{
		streams:      twoMonitorStreams(),
		restoreToken: token,
	}
}

func TestRestorePortalGrant_NothingStored(t *testing.T) {
	store := &fakeTokenStore{}

	attempts := 0
	open := func(context.Context, string) (screenCastGrant, error) {
		attempts++

		return screenCastGrant{}, nil
	}

	_, err := restorePortalGrant(context.Background(), store, open)
	if err == nil {
		t.Fatal("restorePortalGrant() error = nil, want a refusal with nothing stored")
	}

	if attempts != 0 {
		t.Errorf("portal attempts = %d, want 0 — a prompt must never come from a capture",
			attempts)
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("error code = %q, want %q", derrors.GetCode(err), derrors.CodeNotSupported)
	}
}

func TestRestorePortalGrant_KeepsNextToken(t *testing.T) {
	store := &fakeTokenStore{token: storedToken}

	var presented []string

	open := func(_ context.Context, token string) (screenCastGrant, error) {
		presented = append(presented, token)

		return screenCastAnswer(nextToken), nil
	}

	grant, err := restorePortalGrant(context.Background(), store, open)
	if err != nil {
		t.Fatalf("restorePortalGrant() error = %v", err)
	}

	if len(grant.streams) != 2 {
		t.Errorf("grant carries %d streams, want 2", len(grant.streams))
	}

	if len(presented) != 1 || presented[0] != storedToken {
		t.Errorf("portal attempts = %q, want one presenting the stored token", presented)
	}

	if len(store.saved) != 1 || store.saved[0] != nextToken {
		t.Errorf("tokens saved = %q, want the token the grant returned", store.saved)
	}
}

func TestRestorePortalGrant_RefusedToken(t *testing.T) {
	store := &fakeTokenStore{token: revokedToken}

	attempts := 0
	open := func(context.Context, string) (screenCastGrant, error) {
		attempts++

		return screenCastGrant{}, errNotRestorable
	}

	_, err := restorePortalGrant(context.Background(), store, open)
	if err == nil {
		t.Fatal("restorePortalGrant() error = nil, want the portal's refusal")
	}

	if attempts != 1 {
		t.Errorf("portal attempts = %d, want exactly 1 — no prompting retry here", attempts)
	}

	if store.cleared != 1 {
		t.Errorf("stored token cleared %d times, want 1", store.cleared)
	}
}

func TestRestorePortalGrant_OtherFailure(t *testing.T) {
	store := &fakeTokenStore{token: storedToken}

	open := func(context.Context, string) (screenCastGrant, error) {
		return screenCastGrant{}, derrors.New(derrors.CodeTimeout, "no answer in time")
	}

	_, err := restorePortalGrant(context.Background(), store, open)
	if err == nil {
		t.Fatal("restorePortalGrant() error = nil, want the timeout")
	}

	if store.cleared != 0 {
		t.Errorf("stored token cleared %d times, want 0", store.cleared)
	}
}
