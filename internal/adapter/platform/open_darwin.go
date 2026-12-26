//go:build darwin

package platform

import (
	"context"
	"os"
	"os/exec"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// OpenExternal opens a URL or file path with the macOS default handler. A file
// that no app handles, such as a .toml, opens in the default text editor.
// It does not wait for the launched app.
func OpenExternal(ctx context.Context, target string) error {
	err := exec.CommandContext(ctx, "/usr/bin/open", target).Run()
	if err == nil {
		return nil
	}

	_, statErr := os.Stat(target)
	if statErr == nil {
		err = exec.CommandContext(ctx, "/usr/bin/open", "-t", target).Run()
	}

	if err != nil {
		return derrors.Wrap(err, derrors.CodeExecFailed, "failed to launch the system open handler")
	}

	return nil
}
