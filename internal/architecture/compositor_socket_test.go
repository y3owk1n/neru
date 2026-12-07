package architecture_test

import (
	"strings"
	"testing"
)

// compositorSocketEnv are the IPC socket variables wlroots compositors export.
// They may be read outside the detector, but only after it decides the session
// is wlroots. A systemd unit can leave SWAYSOCK set in an X11 login.
var compositorSocketEnv = []string{
	"HYPRLAND_INSTANCE_SIGNATURE",
	"NIRI_SOCKET",
	"SWAYSOCK",
}

// compositorSocketReaders maps each file allowed to read these variables to
// the wlroots check it runs first. TestCompositorSocketReaders keeps
// the list current.
var compositorSocketReaders = map[string]string{
	"internal/adapter/platform/linux/system_focused_window.go": "picks the " +
		"compositor CLI to query for focused-window bounds, reached only from " +
		"waylandFocusedWindowSource once the backend has already answered — KDE " +
		"is routed to its KWin bridge before any socket is read, so a KDE " +
		"session that inherited SWAYSOCK is no longer asked about a sway tree",
	"internal/adapter/accessibility/atspi/window_origin.go": "picks the " +
		"compositor CLI to query for the focused window's origin, reached only " +
		"from newWindowOriginSource's BackendWaylandWlroots arm",
	"internal/adapter/platform/linux/system_cursor_ipc.go": "picks the " +
		"compositor CLI to query for the physical cursor position, reached only " +
		"from SystemAdapter.SyncCursorPosition behind waylandUsesWlrClientStack; " +
		"an unset or stale socket answers not-found and the sync falls back to " +
		"layer-shell discovery",
}

// Picking by socket alone once started the KWin bridge on plain X11 (#1430).
func TestCompositorSocketsReadOnly(t *testing.T) {
	reads := envNameReads(t, compositorSocketEnv)

	for file, variables := range reads {
		if _, allowed := compositorSocketReaders[file]; allowed {
			continue
		}

		t.Errorf(
			"%s reads %s; a compositor socket says which compositor CLI is "+
				"reachable, not which compositor this session runs, so ask "+
				"platform.DetectLinuxBackend for the session and read the socket "+
				"only behind that answer (internal/adapter/platform/AGENTS.md: "+
				"never probe the compositor elsewhere)",
			file, strings.Join(variables, ", "),
		)
	}
}

// Also the floor. If every entry goes quiet, the match broke.
func TestCompositorSocketReaders(t *testing.T) {
	reads := envNameReads(t, compositorSocketEnv)

	for file, reason := range compositorSocketReaders {
		if len(reads[file]) > 0 {
			continue
		}

		t.Errorf(
			"compositorSocketReaders names %s, which reads none of %v; drop the "+
				"entry (%s)",
			file, compositorSocketEnv, reason,
		)
	}
}
