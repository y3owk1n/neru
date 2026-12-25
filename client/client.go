// Package client talks to a running Neru daemon over IPC, using the protocol
// in https://github.com/y3owk1n/neru/blob/main/docs/reference/ipc.md.
//
// Status, the queries, Watch and Ping return typed replies. Other commands go
// through Send, which takes the same words as `neru` after the command name.
//
// The client speaks protocol 2. Like the protocol, it breaks only at a major
// Neru release.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"strings"
	"syscall"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ipcendpoint"
)

// ProtocolVersion is the protocol this package speaks. A daemon on a lower one
// refuses requests with ERR_VERSION_MISMATCH.
const ProtocolVersion = 2

// ErrNoDaemon means no daemon listens on the endpoint. A daemon that is up
// but stopped returns ERR_NOT_RUNNING for most commands.
var ErrNoDaemon = errors.New("no neru daemon is listening")

// Error is a request the daemon refused. Code is one of the ERR_ codes in the
// IPC reference.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// Client sends requests to this user's daemon. Each call opens a new
// connection, so a Client is safe to share.
type Client struct{}

// New returns a client for this user's daemon. The endpoint is looked up per
// call, so a client made before the daemon starts still finds it.
func New() *Client {
	return &Client{}
}

type request struct {
	Protocol int      `json:"protocol"`
	Action   string   `json:"action"`
	Args     []string `json:"args,omitempty"`
}

type reply struct {
	Protocol int             `json:"protocol"`
	Success  bool            `json:"success"`
	Message  string          `json:"message"`
	Code     string          `json:"code"`
	Data     json.RawMessage `json:"data"`
}

// Send runs one command and returns its reply data, empty if there is none.
func (c *Client) Send(ctx context.Context, action string, args ...string) (json.RawMessage, error) {
	answer, err := c.exchange(ctx, action, args, nil)
	if err != nil {
		return nil, err
	}

	return answer.Data, nil
}

// Ping returns the daemon's protocol. Above ProtocolVersion means the daemon
// may have changed something this package relies on.
func (c *Client) Ping(ctx context.Context) (int, error) {
	answer, err := c.exchange(ctx, "ping", nil, nil)
	if err != nil {
		return 0, err
	}

	return answer.Protocol, nil
}

// Status returns what `neru status --json` prints.
func (c *Client) Status(ctx context.Context) (StatusData, error) {
	return call[StatusData](ctx, c, "status")
}

// Describe returns what `neru describe --json` prints.
func (c *Client) Describe(ctx context.Context) (DescribeData, error) {
	return call[DescribeData](ctx, c, "describe")
}

// Displays returns every connected display.
func (c *Client) Displays(ctx context.Context) (DisplaysData, error) {
	return call[DisplaysData](ctx, c, "query-displays")
}

// Cursor returns where the cursor is and which display holds it.
func (c *Client) Cursor(ctx context.Context) (CursorData, error) {
	return call[CursorData](ctx, c, "query-cursor")
}

// Window returns the focused window's bounds, or nil when no window has focus.
func (c *Client) Window(ctx context.Context) (*WindowData, error) {
	return call[*WindowData](ctx, c, "query-window")
}

// App returns the focused application.
func (c *Client) App(ctx context.Context) (AppData, error) {
	return call[AppData](ctx, c, "query-app")
}

// Hints returns the elements hints mode would label. flags are the
// collection flags `neru query hints` takes, such as "--role", "button".
func (c *Client) Hints(ctx context.Context, flags ...string) (HintsData, error) {
	return call[HintsData](ctx, c, "query-hints", flags...)
}

// Snap runs `neru action snap` and returns where the cursor landed. flags are
// its flags, such as "--direction", "right".
func (c *Client) Snap(ctx context.Context, flags ...string) (SnapData, error) {
	return call[SnapData](ctx, c, "action", append([]string{"snap"}, flags...)...)
}

// Watch calls each with every line of the watch stream, starting with a status
// snapshot. Naming events filters events but not snapshots. It returns nil when
// the daemon ends the stream, or the first error from each, ctx, or the close.
func (c *Client) Watch(ctx context.Context, each func(WatchLine) error, events ...string) error {
	var args []string
	if len(events) > 0 {
		args = []string{"--event=" + strings.Join(events, ",")}
	}

	_, err := c.exchange(ctx, "watch", args, func(decoder *json.Decoder) error {
		for {
			var line WatchLine

			decodeErr := decoder.Decode(&line)
			if errors.Is(decodeErr, io.EOF) {
				return nil
			}

			if decodeErr != nil {
				return derrors.Wrap(decodeErr, derrors.CodeIPCFailed, "read the watch stream")
			}

			eachErr := each(line)
			if eachErr != nil {
				return eachErr
			}
		}
	})

	return err
}

// call runs a command whose reply data decodes into T.
func call[T any](ctx context.Context, c *Client, action string, args ...string) (T, error) {
	var data T

	raw, err := c.Send(ctx, action, args...)
	if err != nil {
		return data, err
	}

	// No data (query-window with nothing focused) leaves the zero value.
	if len(raw) == 0 {
		return data, nil
	}

	err = json.Unmarshal(raw, &data)
	if err != nil {
		return data, derrors.Wrapf(
			err,
			derrors.CodeSerializationFailed,
			"read the %s reply",
			action,
		)
	}

	return data, nil
}

// exchange sends one request and reads its reply. A refused request returns
// *Error. If stream is set and the request succeeded, stream reads the rest of
// the connection. Canceling ctx closes the connection to end a blocked read.
func (c *Client) exchange(
	ctx context.Context,
	action string,
	args []string,
	stream func(*json.Decoder) error,
) (reply, error) {
	endpoint := ipcendpoint.ClientPath()

	conn, err := ipcendpoint.Dial(ctx, net.Dialer{}, endpoint)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
			err = ErrNoDaemon
		}

		return reply{}, derrors.Wrapf(err, derrors.CodeIPCFailed, "dial %s", endpoint)
	}

	return converse(
		ctx,
		conn,
		request{Protocol: ProtocolVersion, Action: action, Args: args},
		stream,
	)
}

// converse runs exchange on conn, then closes it.
func converse(
	ctx context.Context,
	conn net.Conn,
	req request,
	stream func(*json.Decoder) error,
) (reply, error) {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })

	answer, err := talk(conn, req, stream)

	// Skip the close if ctx already closed it.
	var closeErr error
	if stop() {
		closeErr = conn.Close()
	}

	// Report ctx's error over the closed connection error it caused.
	if err != nil && ctx.Err() != nil {
		return answer, ctx.Err()
	}

	if err != nil {
		return answer, err
	}

	// A failed close still fails the call. The caller can't see it otherwise.
	if closeErr != nil {
		return answer, derrors.Wrapf(
			closeErr,
			derrors.CodeIPCFailed,
			"close the %s connection",
			req.Action,
		)
	}

	return answer, nil
}

// talk writes req and reads the reply, then hands the rest of the connection
// to stream if set and the request succeeded.
func talk(conn net.Conn, req request, stream func(*json.Decoder) error) (reply, error) {
	err := json.NewEncoder(conn).Encode(req)
	if err != nil {
		return reply{}, derrors.Wrapf(err, derrors.CodeIPCFailed, "send %s", req.Action)
	}

	decoder := json.NewDecoder(conn)

	var answer reply

	err = decoder.Decode(&answer)
	if err != nil {
		return reply{}, derrors.Wrapf(err, derrors.CodeIPCFailed, "read the %s reply", req.Action)
	}

	if !answer.Success {
		return answer, &Error{Code: answer.Code, Message: answer.Message}
	}

	if stream != nil {
		return answer, stream(decoder)
	}

	return answer, nil
}
