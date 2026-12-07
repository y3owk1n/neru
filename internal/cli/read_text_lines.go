package cli

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/internal/derrors"
)

// ReadTextLinesFunc is set by main. It reads one request from in and writes
// the lines to out.
var ReadTextLinesFunc func(ctx context.Context, in io.Reader, out io.Writer) error

// ReadTextLinesCmd reads the text lines of the image on stdin and writes them
// to stdout. Hidden. The daemon runs it as a helper per accurate read, so a
// model compiling for a new script doesn't block the daemon.
var ReadTextLinesCmd = &cobra.Command{
	Use:    "read-text-lines",
	Short:  "Read the text lines of the image on stdin and exit",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if ReadTextLinesFunc == nil {
			return derrors.New(derrors.CodeNotSupported, "this build cannot read text lines")
		}

		return ReadTextLinesFunc(cmd.Context(), os.Stdin, os.Stdout)
	},
}

func init() {
	RootCmd.AddCommand(ReadTextLinesCmd)
}
