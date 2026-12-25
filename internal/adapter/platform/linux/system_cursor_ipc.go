//go:build linux

package linux

import (
	"context"
	"image"
	"os"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli"
)

// Cursor position from compositor IPC. Hyprland doesn't reliably send the
// wl_pointer.enter that layer-shell discovery needs (#1279), so its CLI is
// asked first. Sway and niri use discovery.

// waylandCompositorCursorPosition returns the cursor position from compositor
// IPC, if any. ok=false means use layer-shell discovery. The socket variable
// picks the CLI, never the backend (internal/adapter/platform/AGENTS.md).
func waylandCompositorCursorPosition(ctx context.Context) (image.Point, bool) {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return image.Point{}, false
	}

	return hyprlandCursorPosition(ctx)
}

// hyprlandCursorPosition reads `hyprctl -j cursorpos`. x/y are logical pixels,
// the same space as zxdg_output_v1 screens. A failed query just falls back to
// discovery (compare #1493).
func hyprlandCursorPosition(ctx context.Context) (image.Point, bool) {
	var pos struct {
		X int `json:"x"`
		Y int `json:"y"`
	}

	err := compositorcli.QueryContext(ctx, &pos, "hyprctl", "-j", "cursorpos")
	if err != nil {
		return image.Point{}, false
	}

	return image.Point{X: pos.X, Y: pos.Y}, true
}
