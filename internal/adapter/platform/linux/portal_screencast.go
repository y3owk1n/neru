//go:build linux

package linux

import (
	"context"
	"image"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// The org.freedesktop.portal.ScreenCast handshake. Transport is in
// portal_bus.go, restore policy in portal_session.go.
//
// KDE's only pixel source, since KWin has no screencopy protocol Neru can use.
// The user consents once and later starts restore the grant
// (docs/adr/0013-parity-is-measured-in-words-not-subsystems.md).
//
// No pixels pass through here. pipewire_capture.c reads, crops and releases
// frames. Log only dimensions, durations and booleans.

// ScreenCast methods in call order, plus the plain call that opens the
// PipeWire connection.
const (
	screenCastCreateSession      = "org.freedesktop.portal.ScreenCast.CreateSession"
	screenCastSelectSources      = "org.freedesktop.portal.ScreenCast.SelectSources"
	screenCastStart              = "org.freedesktop.portal.ScreenCast.Start"
	screenCastOpenPipeWireRemote = "org.freedesktop.portal.ScreenCast.OpenPipeWireRemote"
)

// screenCastSourceMonitor is source type 1, whole outputs. Window streams
// (type 2) carry no position, so they can't map to a global region.
const screenCastSourceMonitor uint32 = 1

// screenCastCursorHidden is cursor_mode 1, no pointer. Keeps the cursor out
// of detection, and every backend must support it.
const screenCastCursorHidden uint32 = 1

// screenCastStream is one streamed monitor and its position.
type screenCastStream struct {
	// nodeID is the PipeWire node frames arrive on.
	nodeID uint32
	// bounds is the monitor in global logical pixels. Zero when the portal
	// gave no size (see selectScreenCastStream).
	bounds image.Rectangle
	// positioned reports whether the portal gave a position. Plasma 5.27 to
	// 6.5 sends only a size, position came with screencasting v6. Unpositioned
	// streams sit at the origin until placeScreenCastStreams finds the output.
	positioned bool
	// mappingID is the output name from Plasma screencasting v5 or later,
	// empty on older versions.
	mappingID string
}

// screenCastGrant is an established ScreenCast grant with its streams,
// restore token, and the funcs that outlive the handshake.
type screenCastGrant struct {
	streams      []screenCastStream
	restoreToken string
	// openPipeWire returns a PipeWire remote fd for one capture. The native
	// reader closes it.
	openPipeWire func(ctx context.Context) (int, error)
	// close ends the portal session and its connection, which removes KDE's
	// screen sharing indicator.
	close func()
}

// grantRestoreToken implements portalRestorableGrant.
func (g screenCastGrant) grantRestoreToken() string { return g.restoreToken }

var _ portalRestorableGrant = screenCastGrant{}

// openScreenCastSession runs the ScreenCast handshake and returns the grant.
// A non-empty restoreToken restores that grant without the picker. Per spec a
// bad token just prompts, and the caller decides if that's OK. ctx bounds
// every step, including the dial.
func openScreenCastSession(ctx context.Context, restoreToken string) (screenCastGrant, error) {
	conn, err := dialPortalBus(ctx)
	if err != nil {
		return screenCastGrant{}, unrelatedToStoredGrant(err)
	}

	grant, err := negotiateScreenCast(ctx, conn, restoreToken)
	if err != nil {
		_ = conn.Close()

		return screenCastGrant{}, err
	}

	return grant, nil
}

// negotiateScreenCast runs CreateSession, SelectSources and Start on conn and
// returns the grant. OpenPipeWireRemote runs per capture so no stream stays
// open between captures.
func negotiateScreenCast(
	ctx context.Context,
	conn *dbus.Conn,
	restoreToken string,
) (screenCastGrant, error) {
	// Failures up to CreateSession happen before the token is sent.
	requester, release, err := newPortalRequester(ctx, conn, portalNameScreenCast)
	if err != nil {
		return screenCastGrant{}, unrelatedToStoredGrant(err)
	}

	defer release()

	session, err := createPortalSession(ctx, requester, screenCastCreateSession)
	if err != nil {
		return screenCastGrant{}, unrelatedToStoredGrant(err)
	}

	// SelectSources sends the token and Start consumes it, so their errors stay
	// unmarked and count against the stored grant.
	_, err = requester.call(ctx, screenCastSelectSources,
		screenCastSelectSourcesOptions(restoreToken), session)
	if err != nil {
		closePortalSession(conn, session)

		return screenCastGrant{}, err
	}

	results, err := requester.call(ctx, screenCastStart,
		map[string]dbus.Variant{}, session, portalNoParentWindow)
	if err != nil {
		closePortalSession(conn, session)

		return screenCastGrant{}, err
	}

	newToken, _ := results[portalRestoreTokenKey].Value().(string)

	return screenCastGrant{
		streams:      decodeScreenCastStreams(results),
		restoreToken: newToken,
		openPipeWire: func(callCtx context.Context) (int, error) {
			return openPipeWireRemote(callCtx, portalObjectOn(conn), session)
		},
		close: func() {
			closePortalSession(conn, session)

			_ = conn.Close()
		},
	}, nil
}

// portalObjectOn returns the portal object for plain calls. The handshake's
// signal subscription is gone by the first capture.
func portalObjectOn(conn *dbus.Conn) dbus.BusObject {
	return conn.Object(portalBusName, portalObjectPath)
}

// openPipeWireRemote opens a PipeWire connection to the session's streams.
// The caller owns the fd.
func openPipeWireRemote(
	ctx context.Context,
	portal dbus.BusObject,
	session dbus.ObjectPath,
) (int, error) {
	var remote dbus.UnixFD

	err := portal.CallWithContext(
		ctx,
		screenCastOpenPipeWireRemote,
		noPortalCallFlags,
		session,
		map[string]dbus.Variant{},
	).Store(&remote)
	if err != nil {
		return 0, portalCallFailed(
			err,
			"the ScreenCast portal granted a session but would not open a PipeWire "+
				"connection to read frames from",
		)
	}

	return int(remote), nil
}

// screenCastSelectSourcesOptions builds the SelectSources options.
// portalRequester adds the handle token. multiple is true so one grant includes
// all monitors. An empty restore token is left out, since some backends
// reject an empty one.
func screenCastSelectSourcesOptions(restoreToken string) map[string]dbus.Variant {
	options := map[string]dbus.Variant{
		"types":        dbus.MakeVariant(screenCastSourceMonitor),
		"multiple":     dbus.MakeVariant(true),
		"cursor_mode":  dbus.MakeVariant(screenCastCursorHidden),
		"persist_mode": dbus.MakeVariant(portalPersistUntilRevoked),
	}

	if restoreToken != "" {
		options[portalRestoreTokenKey] = dbus.MakeVariant(restoreToken)
	}

	return options
}

// decodeScreenCastStreams reads the a(ua{sv}) streams from a Start reply.
// Streams without geometry are kept, so the caller's error can name the
// missing geometry.
func decodeScreenCastStreams(results map[string]dbus.Variant) []screenCastStream {
	raw, ok := results["streams"].Value().([][]any)
	if !ok {
		return nil
	}

	// Each entry is (node id, properties).
	const streamFields = 2

	streams := make([]screenCastStream, 0, len(raw))

	for _, entry := range raw {
		if len(entry) < streamFields {
			continue
		}

		nodeID, isNode := entry[0].(uint32)
		if !isNode {
			continue
		}

		properties, _ := entry[1].(map[string]dbus.Variant)
		bounds, positioned := streamBounds(properties)
		mappingID, _ := properties["mapping_id"].Value().(string)

		streams = append(streams, screenCastStream{
			nodeID:     nodeID,
			bounds:     bounds,
			positioned: positioned,
			mappingID:  mappingID,
		})
	}

	return streams
}

// streamBounds builds a rect from a stream's position and size and reports
// whether it had a position. No size gives an empty rect. No position puts it
// at the origin.
func streamBounds(properties map[string]dbus.Variant) (image.Rectangle, bool) {
	width, height, hasSize := portalIntPair(properties, "size")
	if !hasSize || width <= 0 || height <= 0 {
		return image.Rectangle{}, false
	}

	originX, originY, hasPosition := portalIntPair(properties, "position")
	if !hasPosition {
		return image.Rect(0, 0, width, height), false
	}

	return image.Rect(originX, originY, originX+width, originY+height), true
}

// portalIntPair reads a D-Bus (ii) struct, which godbus decodes as []any of
// two int32.
func portalIntPair(properties map[string]dbus.Variant, key string) (int, int, bool) {
	const pairFields = 2

	value, present := properties[key]
	if !present {
		return 0, 0, false
	}

	pair, isStruct := value.Value().([]any)
	if !isStruct || len(pair) < pairFields {
		return 0, 0, false
	}

	first, firstOK := pair[0].(int32)
	second, secondOK := pair[1].(int32)

	if !firstOK || !secondOK {
		return 0, 0, false
	}

	return int(first), int(second), true
}

// screenCastOutput is a wl_output with its connector name ("DP-1", "eDP-1")
// and global bounds.
type screenCastOutput struct {
	name   string
	bounds image.Rectangle
}

// placeScreenCastStreams places unpositioned streams on wl_outputs, matching
// by mapping_id (Plasma screencasting v5+) first, then by size. Each output is
// claimed once, so identical monitors pair off in KWin's order. Unmatched
// streams stay at the origin, which is right for one display. A guess beats no
// hints on current Plasma.
func placeScreenCastStreams(
	streams []screenCastStream,
	outputs []screenCastOutput,
) []screenCastStream {
	placed := make([]screenCastStream, len(streams))
	copy(placed, streams)

	used := make([]bool, len(outputs))

	// Outputs with an already positioned stream are taken.
	for _, stream := range placed {
		if !stream.positioned {
			continue
		}

		for i, output := range outputs {
			if output.bounds == stream.bounds {
				used[i] = true
			}
		}
	}

	claim := func(stream *screenCastStream, match func(screenCastOutput) bool) {
		for i, output := range outputs {
			if used[i] || !match(output) {
				continue
			}

			used[i] = true
			stream.bounds = output.bounds
			stream.positioned = true

			return
		}
	}

	// Match by name first so a size guess can't take an exact match's output.
	for i := range placed {
		stream := &placed[i]
		if stream.positioned || stream.bounds.Empty() || stream.mappingID == "" {
			continue
		}

		claim(stream, func(output screenCastOutput) bool {
			return strings.EqualFold(output.name, stream.mappingID)
		})
	}

	for i := range placed {
		stream := &placed[i]
		if stream.positioned || stream.bounds.Empty() {
			continue
		}

		claim(stream, func(output screenCastOutput) bool {
			return output.bounds.Size() == stream.bounds.Size()
		})
	}

	return placed
}

// selectScreenCastStream finds the monitor that fully contains region and
// returns region in its local logical coordinates. Regions spanning monitors
// are refused, as on X11 and wlroots.
func selectScreenCastStream(
	streams []screenCastStream,
	region image.Rectangle,
) (screenCastStream, image.Rectangle, error) {
	if len(streams) == 0 {
		return screenCastStream{}, image.Rectangle{}, derrors.New(
			derrors.CodeActionFailed,
			"the approved screen-sharing session streams no monitor, so re-approve it "+
				"and pick a screen",
		)
	}

	placed := 0

	for _, stream := range streams {
		if stream.bounds.Empty() {
			continue
		}

		placed++

		if region.In(stream.bounds) {
			local := region.Sub(stream.bounds.Min)

			return stream, local, nil
		}
	}

	if placed == 0 {
		return screenCastStream{}, image.Rectangle{}, derrors.New(
			derrors.CodeActionFailed,
			"the ScreenCast portal named no size for the monitors it is "+
				"streaming, so a captured frame could not be placed on screen",
		)
	}

	return screenCastStream{}, image.Rectangle{}, derrors.Newf(
		derrors.CodeActionFailed,
		"no shared monitor covers the requested region %v, and a region that leaves a "+
			"screen or spans two of them cannot be captured",
		region,
	)
}
