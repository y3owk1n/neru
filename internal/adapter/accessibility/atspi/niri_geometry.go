//go:build linux

package atspi

import (
	"image"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform/compositorcli"
)

// niriOriginSource reads the origin from niri. It is the output's logical
// origin plus layout.tile_pos_in_workspace_view plus
// layout.window_offset_in_tile (the border). Tiled windows get a tile position
// only from niri#4711 (after 26.04). Older niri gives them no origin
// (niri#2381).
type niriOriginSource struct {
	logger *zap.Logger
}

func newNiriOriginSource(logger *zap.Logger) *niriOriginSource {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &niriOriginSource{logger: logger.Named("accessibility.niri")}
}

func (n *niriOriginSource) start() {}

// niriWindow mirrors the fields of `niri msg -j focused-window` we use.
type niriWindow struct {
	Layout struct {
		WindowSize             []int     `json:"window_size"`                //nolint:tagliatelle // niri wire format is snake_case.
		TilePosInWorkspaceView []float64 `json:"tile_pos_in_workspace_view"` //nolint:tagliatelle // niri wire format is snake_case.
		WindowOffsetInTile     []float64 `json:"window_offset_in_tile"`      //nolint:tagliatelle // niri wire format is snake_case.
	} `json:"layout"`
}

// niriOutput mirrors the fields of `niri msg -j focused-output` we use.
type niriOutput struct {
	Logical struct {
		X int `json:"x"`
		Y int `json:"y"`
	} `json:"logical"`
}

// originFor asks niri where the focused window is. With no tile position
// (tiled, before niri#4711) the output query is skipped, so that isn't
// reported as a failure.
func (n *niriOriginSource) originFor(frame windowFrame) (image.Point, bool, error) {
	var win niriWindow

	winErr := compositorcli.Query(&win, "niri", "msg", "-j", "focused-window")
	if winErr != nil {
		return image.Point{}, false, winErr
	}

	tileX, tileY, ok := niriOriginTile(win, frame.Width, frame.Height, n.logger)
	if !ok {
		return image.Point{}, false, nil
	}

	var out niriOutput

	outErr := compositorcli.Query(&out, "niri", "msg", "-j", "focused-output")
	if outErr != nil {
		return image.Point{}, false, outErr
	}

	return niriComputeOrigin(out, tileX, tileY), true, nil
}

// niriOriginTile returns where the window content starts in the workspace
// view: tile position plus offset in the tile. It returns false with no tile
// position, or when the size doesn't match the AT-SPI frame (focus moved).
func niriOriginTile(
	win niriWindow,
	frameW, frameH int,
	logger *zap.Logger,
) (float64, float64, bool) {
	tile := win.Layout.TilePosInWorkspaceView
	if len(tile) < coordPairLen {
		logger.Debug("Niri origin unavailable: no tile position (tiled window before niri#4711)")

		return 0, 0, false
	}

	if len(win.Layout.WindowSize) < coordPairLen ||
		absInt(win.Layout.WindowSize[0]-frameW) > windowOriginSizeTolerance ||
		absInt(win.Layout.WindowSize[1]-frameH) > windowOriginSizeTolerance {
		logger.Debug("Niri origin rejected: window size does not match AT-SPI frame",
			zap.Ints("window_size", win.Layout.WindowSize),
			zap.Int("frame_w", frameW), zap.Int("frame_h", frameH))

		return 0, 0, false
	}

	offsetX, offsetY := niriOffsetInTile(win.Layout.WindowOffsetInTile)

	return tile[0] + offsetX, tile[1] + offsetY, true
}

// niriOffsetInTile returns the content offset in the tile, the border width if
// any. A missing field means zero.
func niriOffsetInTile(offset []float64) (float64, float64) {
	if len(offset) < coordPairLen {
		return 0, 0
	}

	return offset[0], offset[1]
}

// niriComputeOrigin adds the focused output's logical origin to a workspace
// view position.
func niriComputeOrigin(out niriOutput, tileX, tileY float64) image.Point {
	return image.Pt(out.Logical.X+int(tileX), out.Logical.Y+int(tileY))
}
