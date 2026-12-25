package app

import (
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/adapter/platform"
)

// noCGOLinuxUnavailable is what a CGO_ENABLED=0 Linux daemon can't do. Each
// entry is a backend that needs native linkage and returns CodeNotSupported.
var noCGOLinuxUnavailable = []string{
	"cursor position and movement",
	"clicks and drags",
	"scrolling",
	"global hotkeys",
	"keyboard capture",
	"overlay drawing",
	"screen enumeration and display-hotplug events",
	"the focused application",
	"key injection (`neru key`)",
	"the vision hint strategy",
}

// announceBuildBoundary warns once at startup when this is a CGO_ENABLED=0
// Linux build, which ADR 0013 puts outside the parity boundary. It starts
// fine and then fails feature by feature, so say so up front (ADR 0012). A
// warning, since the build is supported. Silent on every other build.
func announceBuildBoundary(logger *zap.Logger, targetOS platform.OS, cgoEnabled bool) {
	if targetOS != platform.Linux || cgoEnabled {
		return
	}

	logger.Warn(
		"This is a CGO_ENABLED=0 Linux build: it runs, but nothing that reaches the display server does",
		zap.Strings("unavailable", noCGOLinuxUnavailable),
		zap.String(
			"remedy",
			"install the Linux build dependencies (docs/contributing/development.md) and rebuild with CGO_ENABLED=1",
		),
	)
}
