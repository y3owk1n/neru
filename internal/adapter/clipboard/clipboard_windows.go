//go:build windows

package clipboard

import (
	"context"

	"github.com/atotto/clipboard"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// writeText sets the clipboard as Unicode text through Win32. The library
// retries for a second while another app holds the clipboard, inside the
// adapter's deadline.
func writeText(_ context.Context, text string) error {
	err := clipboard.WriteAll(text)
	if err != nil {
		return derrors.Wrap(err, derrors.CodeActionFailed, "failed to write the clipboard")
	}

	return nil
}
