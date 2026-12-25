package compositorcli

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// QueryTimeout bounds a query when the caller passed no deadline. Queries can
// run under the mode handler's lock, so keep it short enough that a wedged
// compositor doesn't freeze the keyboard.
const QueryTimeout = 500 * time.Millisecond

// pipeGuard bounds the stdout read after the deadline kills the CLI. It only
// elapses when a leaked child still holds the pipe. Worst case per query is
// the deadline plus this.
const pipeGuard = time.Second

// Query runs a compositor CLI under QueryTimeout and decodes its JSON stdout
// into dst.
//
// A nil error means the compositor answered and dst holds it. An error means
// no answer, which callers must not report as "no focused window".
func Query(dst any, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), QueryTimeout)
	defer cancel()

	return QueryContext(ctx, dst, name, args...)
}

// QueryContext is Query bounded by the caller's context. The CLI is killed at
// the deadline and pipeGuard bounds the read after that.
func QueryContext(ctx context.Context, dst any, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = pipeGuard

	out, err := cmd.Output()
	if err != nil {
		return derrors.Wrap(err, failureCode(ctx), failureMessage(ctx, name, args, err))
	}

	if json.Unmarshal(out, dst) != nil {
		// Drop the decoder error. It quotes the output, which often holds a
		// window title.
		return derrors.New(
			derrors.CodeBridgeFailed,
			query(name, args)+": its answer could not be decoded as JSON",
		)
	}

	return nil
}

// failureCode returns CodeTimeout for an expired query and CodeBridgeFailed
// for anything else.
func failureCode(ctx context.Context) derrors.Code {
	if ctx.Err() != nil {
		return derrors.CodeTimeout
	}

	return derrors.CodeBridgeFailed
}

// failureMessage says which CLI failed and how: timed out, exited with an
// error, or couldn't run. It classifies the error and never quotes it, since
// CLI output often holds window titles.
func failureMessage(ctx context.Context, name string, args []string, err error) string {
	switch {
	case ctx.Err() != nil:
		return query(name, args) + " did not answer before the query deadline"
	case errors.As(err, new(*exec.ExitError)):
		return query(name, args) + " exited with an error"
	default:
		return query(name, args) + " could not be run"
	}
}

// query spells out the command for error messages. Name and args are literals
// from Neru's source, so nothing from the compositor gets in.
func query(name string, args []string) string {
	if len(args) == 0 {
		return name
	}

	return name + " " + strings.Join(args, " ")
}
