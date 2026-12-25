//go:build linux

package linux

import (
	"image"
	"os"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/gnomeshell"
	"github.com/y3owk1n/neru/v2/internal/adapter/platform/kwin"
	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Wayland focused window bounds, from the compositor. Hyprland, Sway and niri
// answer through their CLIs
// ([github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli]), KWin
// through the script [github.com/y3owk1n/neru/v2/internal/adapter/platform/kwin]
// installs. No source or a failed CLI is an error, so callers can tell it
// from an unfocused desktop. Queries have short timeouts.

// coordPair is the length of an [x,y] / [w,h] JSON array.
const coordPair = 2

// focusedWindowSource names where a session's focused window geometry comes
// from.
type focusedWindowSource int

const (
	// focusedWindowSourceNone is a Wayland session with nothing to ask.
	focusedWindowSourceNone focusedWindowSource = iota
	focusedWindowSourceKWin
	focusedWindowSourceNiri
	focusedWindowSourceSway
	focusedWindowSourceHyprland
	focusedWindowSourceCosmic
	focusedWindowSourceGNOME
)

// waylandFocusedWindowSource picks the geometry source for a Wayland session.
// The backend wins over the socket variables, which may be inherited.
func waylandFocusedWindowSource(backend string) focusedWindowSource {
	if backend == backendWaylandKDE {
		return focusedWindowSourceKWin
	}

	// cosmic-comp has a toplevel protocol.
	if backend == backendWaylandCOSMIC {
		return focusedWindowSourceCosmic
	}

	// Mutter exposes no geometry. The Neru GNOME Shell extension does.
	if backend == backendWaylandGNOME {
		return focusedWindowSourceGNOME
	}

	switch {
	case os.Getenv("NIRI_SOCKET") != "":
		return focusedWindowSourceNiri
	case os.Getenv("SWAYSOCK") != "":
		return focusedWindowSourceSway
	case os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "":
		return focusedWindowSourceHyprland
	default:
		return focusedWindowSourceNone
	}
}

// waylandFocusedWindowBounds returns the focused window's global bounds.
// CodeNotSupported means no source. Other errors mean the source failed.
// found=false with a nil error means no window has a position, such as an
// unfocused desktop or a tiled niri window.
func waylandFocusedWindowBounds(backend string) (image.Rectangle, bool, error) {
	switch waylandFocusedWindowSource(backend) {
	case focusedWindowSourceKWin:
		return kwinFocusedWindowBounds()
	case focusedWindowSourceNiri:
		return niriFocusedWindowBounds()
	case focusedWindowSourceSway:
		return swayFocusedWindowBounds()
	case focusedWindowSourceHyprland:
		return hyprlandFocusedWindowBounds()
	case focusedWindowSourceCosmic:
		return wlrootsFocusedWindowGeometry()
	case focusedWindowSourceGNOME:
		return gnomeFocusedWindowBounds()
	case focusedWindowSourceNone:
	}

	return image.Rectangle{}, false, derrors.New(
		derrors.CodeNotSupported,
		"no focused-window geometry source on linux backend "+backend+
			": this compositor exposes neither an IPC neru can query nor a scripting bridge",
	)
}

// warmFocusedWindowSource starts the geometry source at construction, so the
// KWin script install overlaps daemon startup. Until installed the cache
// reports no window. The install probes the bus first and touches nothing on
// non-KWin sessions (#1430).
func warmFocusedWindowSource(backend string) {
	if backend == backendWaylandGNOME {
		gnomeshell.Shared(nil).EnsureStarted()

		return
	}

	if backend != backendWaylandKDE {
		return
	}

	kwin.Shared(nil).EnsureStarted()
}

// kwinFocusedWindowBounds reads the geometry KWin last pushed, installing the
// script if needed. The install is async, so an early call reports no window.
// It runs under the mode handler's lock, so it never blocks on D-Bus. A failed
// install is CodeNotSupported.
func kwinFocusedWindowBounds() (image.Rectangle, bool, error) {
	geometry := kwin.Shared(nil)
	geometry.EnsureStarted()

	rect, found, err := geometry.Bounds()
	if err != nil {
		return image.Rectangle{}, false, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"the KWin focused-window geometry script is not installed",
		)
	}

	return rect, found, nil
}

// hyprlandFocusedWindowBounds reads `hyprctl -j activewindow` ("at" and "size"
// in absolute pixels). With `-j` no active window is `{}`. Plain text says
// "Invalid", which would look like a failure.
func hyprlandFocusedWindowBounds() (image.Rectangle, bool, error) {
	var win struct {
		At   []int `json:"at"`
		Size []int `json:"size"`
	}

	err := compositorcli.Query(&win, "hyprctl", "-j", "activewindow")
	if err != nil {
		return image.Rectangle{}, false, err
	}

	if len(win.At) < coordPair || len(win.Size) < coordPair || win.Size[0] <= 0 ||
		win.Size[1] <= 0 {
		return image.Rectangle{}, false, nil
	}

	return image.Rect(win.At[0], win.At[1], win.At[0]+win.Size[0], win.At[1]+win.Size[1]), true, nil
}

type swayGeomRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type swayGeomNode struct {
	Focused       bool           `json:"focused"`
	Rect          swayGeomRect   `json:"rect"`
	Nodes         []swayGeomNode `json:"nodes"`
	FloatingNodes []swayGeomNode `json:"floating_nodes"` //nolint:tagliatelle // sway wire format is snake_case.
}

func swayFindFocused(node *swayGeomNode) *swayGeomNode {
	if node.Focused {
		return node
	}

	for i := range node.Nodes {
		if hit := swayFindFocused(&node.Nodes[i]); hit != nil {
			return hit
		}
	}

	for i := range node.FloatingNodes {
		if hit := swayFindFocused(&node.FloatingNodes[i]); hit != nil {
			return hit
		}
	}

	return nil
}

// swayFocusedWindowBounds returns the focused node's rect from
// `swaymsg -t get_tree`, already in global coordinates.
func swayFocusedWindowBounds() (image.Rectangle, bool, error) {
	var tree swayGeomNode

	err := compositorcli.Query(&tree, "swaymsg", "-t", "get_tree")
	if err != nil {
		return image.Rectangle{}, false, err
	}

	focused := swayFindFocused(&tree)
	if focused == nil || focused.Rect.Width <= 0 || focused.Rect.Height <= 0 {
		return image.Rectangle{}, false, nil
	}

	return image.Rect(
		focused.Rect.X,
		focused.Rect.Y,
		focused.Rect.X+focused.Rect.Width,
		focused.Rect.Y+focused.Rect.Height,
	), true, nil
}

// niriFocusedWindowBounds combines `niri msg -j focused-window` (size, tile
// position, border offset) with `niri msg -j focused-output` (logical origin).
// Tiled windows get tile_pos_in_workspace_view from niri#4711 (after 26.04).
// Older niri reports not found with no error for them (niri#2381).
func niriFocusedWindowBounds() (image.Rectangle, bool, error) {
	var win struct {
		Layout struct {
			WindowSize             []int     `json:"window_size"`                //nolint:tagliatelle // niri wire format is snake_case.
			TilePosInWorkspaceView []float64 `json:"tile_pos_in_workspace_view"` //nolint:tagliatelle // niri wire format is snake_case.
			WindowOffsetInTile     []float64 `json:"window_offset_in_tile"`      //nolint:tagliatelle // niri wire format is snake_case.
		} `json:"layout"`
	}

	winErr := compositorcli.Query(&win, "niri", "msg", "-j", "focused-window")
	if winErr != nil {
		return image.Rectangle{}, false, winErr
	}

	tile := win.Layout.TilePosInWorkspaceView
	if len(tile) < coordPair || len(win.Layout.WindowSize) < coordPair ||
		win.Layout.WindowSize[0] <= 0 || win.Layout.WindowSize[1] <= 0 {
		return image.Rectangle{}, false, nil
	}

	var out struct {
		Logical struct {
			X int `json:"x"`
			Y int `json:"y"`
		} `json:"logical"`
	}

	outErr := compositorcli.Query(&out, "niri", "msg", "-j", "focused-output")
	if outErr != nil {
		return image.Rectangle{}, false, outErr
	}

	// The tile includes the border. window_size doesn't.
	offsetX, offsetY := 0.0, 0.0
	if offset := win.Layout.WindowOffsetInTile; len(offset) >= coordPair {
		offsetX, offsetY = offset[0], offset[1]
	}

	originX := out.Logical.X + int(tile[0]+offsetX)
	originY := out.Logical.Y + int(tile[1]+offsetY)

	return image.Rect(
		originX,
		originY,
		originX+win.Layout.WindowSize[0],
		originY+win.Layout.WindowSize[1],
	), true, nil
}

// gnomeFocusedWindowBounds reads the extension's cache. EnsureStarted runs
// every call since the shell can reload the extension.
func gnomeFocusedWindowBounds() (image.Rectangle, bool, error) {
	bridge := gnomeshell.Shared(nil)
	bridge.EnsureStarted()

	bounds, found, err := bridge.Bounds()
	if err != nil {
		return image.Rectangle{}, false, derrors.Wrap(
			err,
			derrors.CodeNotSupported,
			"no GNOME focused-window geometry source",
		)
	}

	return bounds, found, nil
}
