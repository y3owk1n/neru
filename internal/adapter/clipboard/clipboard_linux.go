//go:build linux

package clipboard

import (
	"context"
	"os"
	"os/exec"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// copierCandidates lists the copiers in the order tried, each with the display
// socket it needs. xclip and xsel also work under Xwayland.
var copierCandidates = []struct {
	socket string
	argv   []string
}{
	{socket: "WAYLAND_DISPLAY", argv: []string{"wl-copy"}},
	{socket: "DISPLAY", argv: []string{"xclip", "-selection", "clipboard"}},
	{socket: "DISPLAY", argv: []string{"xsel", "--clipboard", "--input"}},
}

// writeText sets the clipboard through the first installed copier whose
// display socket is set. It looks each call, so a copier installed while Neru
// runs works on the next copy.
func writeText(ctx context.Context, text string) error {
	argv, ok := findCopier(os.Getenv, exec.LookPath)
	if !ok {
		return derrors.New(
			derrors.CodeNotSupported,
			"no clipboard tool found: install wl-clipboard on Wayland, or xclip or xsel on X11",
		)
	}

	return runCopier(ctx, argv, nil, text)
}

// findCopier returns the first candidate with its socket set and its command
// on PATH.
func findCopier(
	getenv func(string) string,
	lookPath func(string) (string, error),
) ([]string, bool) {
	for _, candidate := range copierCandidates {
		if getenv(candidate.socket) == "" {
			continue
		}

		_, err := lookPath(candidate.argv[0])
		if err == nil {
			return candidate.argv, true
		}
	}

	return nil, false
}
