//go:build darwin

package platform

import (
	"context"
	"os/exec"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// OpenExternal opens a URL or file path with the macOS default handler.
// It does not validate the target or wait for the launched app.
func OpenExternal(ctx context.Context, target string) error {
	err := exec.CommandContext(ctx, "/usr/bin/open", target).Run()
	if err != nil {
		return derrors.Wrap(err, derrors.CodeExecFailed, "failed to launch the system open handler")
	}

	return nil
}
