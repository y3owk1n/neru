//go:build !windows

package clipboard

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// waitDelay bounds how long a killed copier may keep its pipes open.
const waitDelay = 500 * time.Millisecond

// runCopier pipes text to a copier such as pbcopy or wl-copy, with env added
// to the environment. Output is discarded. wl-copy, xclip and xsel fork a
// child that keeps serving the selection, and a captured pipe would make Run
// wait for it.
func runCopier(ctx context.Context, argv []string, env []string, text string) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = strings.NewReader(text)

	cmd.Env = append(os.Environ(), env...)
	cmd.WaitDelay = waitDelay

	err := cmd.Run()
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "%s failed", argv[0])
	}

	return nil
}
