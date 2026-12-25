package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ipcendpoint"
)

const (
	// DefaultTimeout is the default timeout for IPC operations.
	DefaultTimeout = 5 * time.Second

	// ConnectionTimeout is the timeout for establishing a connection.
	ConnectionTimeout = 2 * time.Second

	// ConnectionReadTimeout is the timeout for reading from a connection.
	ConnectionReadTimeout = 30 * time.Second

	// ConnectionWriteTimeout bounds writing a reply to a client that stopped
	// reading. It starts after the handler returns.
	ConnectionWriteTimeout = 5 * time.Second

	// PingTimeout is the timeout for ping operations.
	PingTimeout = 500 * time.Millisecond

	// listenerCloseTimeout bounds Stop's wait for the listener to close. See
	// closeListener.
	listenerCloseTimeout = 2 * time.Second

	// MaxCommandBytes caps one command so a peer can't make the daemon
	// buffer without limit. Real commands are far smaller.
	MaxCommandBytes = 64 << 10

	// defaultBuildVersion is the version used when SetBuildVersion is not called.
	defaultBuildVersion = "dev"

	// ProtocolVersion is the wire contract in docs/reference/ipc.md. Bump it
	// only for breaking changes, never for additions.
	ProtocolVersion = 2
)

// buildVersion is the build version client and server compare to catch a
// CLI and daemon mismatch. Set by SetBuildVersion.
var buildVersion atomic.Value //nolint:gochecknoglobals

func init() {
	buildVersion.Store(defaultBuildVersion)
}

// SetBuildVersion sets the build version used for IPC version checks. Both
// CLI and daemon must call it at startup, before any IPC.
func SetBuildVersion(v string) {
	if v != "" {
		buildVersion.Store(v)
	}
}

// BuildVersion returns the current build version used for IPC validation.
func BuildVersion() string {
	v, ok := buildVersion.Load().(string)
	if !ok {
		return defaultBuildVersion
	}

	return v
}

// IPC response codes.
const (
	CodeOK              = "OK"
	CodeUnknownCommand  = "ERR_UNKNOWN_COMMAND"
	CodeNotRunning      = "ERR_NOT_RUNNING"
	CodeAlreadyRunning  = "ERR_ALREADY_RUNNING"
	CodeModeDisabled    = "ERR_MODE_DISABLED"
	CodeInvalidInput    = "ERR_INVALID_INPUT"
	CodeActionFailed    = "ERR_ACTION_FAILED"
	CodeVersionMismatch = "ERR_VERSION_MISMATCH"

	// CodeChainBail tells a chain to abort, for example when the user exits
	// a mode without selecting.
	CodeChainBail = "ERR_CHAIN_BAIL"

	// CodeNotSupported indicates the operation is not supported on this platform.
	CodeNotSupported = "ERR_NOT_SUPPORTED"
	// CodeBusy means the daemon already has as many streams open as it allows.
	CodeBusy = "ERR_BUSY"
)

// Command is a command sent through the IPC interface.
type Command struct {
	Version  string   `json:"version,omitempty"`
	Protocol int      `json:"protocol,omitempty"`
	Action   string   `json:"action"`
	Args     []string `json:"args,omitempty"`
}

// Response is a response returned through the IPC interface.
type Response struct {
	Version  string `json:"version,omitempty"`
	Protocol int    `json:"protocol"`
	Success  bool   `json:"success"`
	Message  string `json:"message,omitempty"`
	Code     string `json:"code,omitempty"`
	Data     any    `json:"data,omitempty"`
}

// Server handles incoming IPC connections and routes commands to handlers.
type Server struct {
	listener       net.Listener
	logger         *zap.Logger
	handler        CommandHandler
	streamHandlers map[string]StreamHandler
	socketPath     string
	wg             sync.WaitGroup

	// streamsMu is held for streams (open stream connections) and
	// streamsClosed, set once Stop has closed them. See stream.go.
	streamsMu     sync.Mutex
	streams       map[net.Conn]struct{}
	streamsClosed bool
}

// CommandHandler is the interface for processing IPC commands.
type CommandHandler func(ctx context.Context, cmd Command) Response

// SocketPath returns the IPC endpoint (Unix socket or named pipe) a client
// should use. Usually the daemon's default path, but if a live daemon responds
// at another path (an older version, another runtime directory) it returns that.
func SocketPath() string {
	return ipcendpoint.ClientPath()
}

// errCommandTooLarge is returned by boundedReader past the limit, so the
// decode failure reports as a size error.
var errCommandTooLarge = errors.New("command exceeds the maximum size")

// boundedReader is io.LimitReader that returns errCommandTooLarge at the
// limit.
type boundedReader struct {
	reader    io.Reader
	remaining int64
}

func (b *boundedReader) Read(buf []byte) (int, error) {
	if b.remaining <= 0 {
		return 0, errCommandTooLarge
	}

	if int64(len(buf)) > b.remaining {
		buf = buf[:b.remaining]
	}

	read, err := b.reader.Read(buf)
	b.remaining -= int64(read)

	return read, err
}

// NewServer creates a new IPC server instance with the specified handler.
func NewServer(handler CommandHandler, logger *zap.Logger) (*Server, error) {
	if logger == nil {
		logger = zap.NewNop()
	}

	logger = logger.Named("ipc")
	// Always bind the default endpoint, never what SocketPath resolved.
	socketPath := ipcendpoint.DaemonPath()

	listener, listenerErr := ipcendpoint.Listen(context.Background(), socketPath)
	if listenerErr != nil {
		return nil, derrors.Wrap(
			listenerErr,
			derrors.CodeIPCFailed,
			"failed to create IPC endpoint",
		)
	}

	logger.Info("IPC server created", zap.String("endpoint", socketPath))

	return &Server{
		listener:   listener,
		logger:     logger,
		handler:    handler,
		socketPath: socketPath,
	}, nil
}

// Start begins accepting connections on the IPC server.
func (s *Server) Start() {
	go func() {
		for {
			connection, connectionErr := s.listener.Accept()
			if connectionErr != nil {
				if errors.Is(connectionErr, net.ErrClosed) {
					s.logger.Debug("IPC server listener closed, stopping accept loop")

					return
				}

				s.logger.Error("Failed to accept connection", zap.Error(connectionErr))

				continue
			}

			s.wg.Add(1)

			go s.handleConnection(connection)
		}
	}()
}

// Stop terminates the IPC server and cleans up resources.
func (s *Server) Stop() error {
	closeListenerErr := s.closeListener()
	if closeListenerErr != nil {
		return derrors.Wrap(closeListenerErr, derrors.CodeIPCFailed, "failed to close listener")
	}

	// Streams last as long as their client, so close them or the wait below
	// times out.
	s.closeStreams()

	done := make(chan struct{})

	go func() {
		s.wg.Wait()
		close(done)
	}()

	timer := time.NewTimer(1 * time.Second)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		s.logger.Warn("Timed out waiting for IPC connections to close")
	}

	cleanupErr := ipcendpoint.Cleanup(s.socketPath)
	if cleanupErr != nil {
		return derrors.Wrap(cleanupErr, derrors.CodeIPCFailed, "failed to clean up IPC endpoint")
	}

	return nil
}

// closeListener closes the listener and gives up after listenerCloseTimeout.
// The Windows named pipe listener can hang when a dropped client's aborted
// accept eats the close signal, as with a `neru status` probe at shutdown.
// Leaking a goroutine at exit beats hanging the exit.
func (s *Server) closeListener() error {
	if s.listener == nil {
		return nil
	}

	closed := make(chan error, 1)

	go func() {
		closed <- s.listener.Close()
	}()

	timer := time.NewTimer(listenerCloseTimeout)
	defer timer.Stop()

	select {
	case closeErr := <-closed:
		return closeErr
	case <-timer.C:
		s.logger.Warn("Timed out closing the IPC listener; abandoning it",
			zap.Duration("waited", listenerCloseTimeout))

		return nil
	}
}

// handleConnection processes a single client connection and executes the received command.
func (s *Server) handleConnection(connection net.Conn) {
	traceID := NewTraceID()
	logger := s.logger.With(zap.String("trace_id", traceID.String()))

	ctx := WithTraceID(context.Background(), traceID)

	defer func() {
		// Stop closes stream connections, so ErrClosed is expected.
		connectionCloseErr := connection.Close()
		if connectionCloseErr != nil && !errors.Is(connectionCloseErr, net.ErrClosed) {
			logger.Warn("Failed to close connection", zap.Error(connectionCloseErr))
		}

		s.wg.Done()
	}()

	// Check the peer before reading anything. A refused peer gets no reply,
	// so the endpoint isn't confirmed to them.
	authErr := authorizePeer(connection)
	if authErr != nil {
		logger.Warn("Refused an IPC connection from another user", zap.Error(authErr))

		return
	}

	// Bound the read for a client that never sends. writeResponse sets the
	// write deadline.
	deadlineErr := connection.SetReadDeadline(time.Now().Add(ConnectionReadTimeout))
	if deadlineErr != nil {
		logger.Error("Failed to set connection read deadline", zap.Error(deadlineErr))

		return
	}

	decoder := json.NewDecoder(&boundedReader{reader: connection, remaining: MaxCommandBytes})
	decoder.DisallowUnknownFields()

	encoder := json.NewEncoder(connection)

	// reply sends one response. A client that already left logs at debug.
	reply := func(response Response) {
		writeErr := writeResponse(connection, encoder, response)
		switch {
		case writeErr == nil:
		case isPeerGoneErr(writeErr):
			logger.Debug("Client disconnected before response was sent", zap.Error(writeErr))
		default:
			logger.Error("Failed to encode response", zap.Error(writeErr))
		}
	}

	var cmd Command

	decodeCommandErr := decoder.Decode(&cmd)
	if decodeCommandErr != nil {
		if errors.Is(decodeCommandErr, errCommandTooLarge) {
			logger.Debug("Refused an oversized command", zap.Int("limit_bytes", MaxCommandBytes))

			reply(Response{
				Success: false,
				Message: fmt.Sprintf("command exceeds the %d byte limit", MaxCommandBytes),
				Code:    CodeInvalidInput,
			})

			return
		}

		logger.Debug("Failed to decode command", zap.Error(decodeCommandErr))

		reply(Response{
			Success: false,
			Message: fmt.Sprintf("failed to decode command: %v", decodeCommandErr),
			Code:    CodeInvalidInput,
		})

		return
	}

	logger.Debug(
		"Received command",
		zap.String("action", cmd.Action),
		zap.String("version", cmd.Version),
	)

	if refusal := protocolRefusal(cmd.Protocol); refusal != nil {
		reply(*refusal)

		return
	}

	serverVersion := BuildVersion()
	if cmd.Version != "" && cmd.Version != serverVersion {
		logger.Debug("Build version mismatch",
			zap.String("client_version", cmd.Version),
			zap.String("server_version", serverVersion))

		reply(Response{
			Version: serverVersion,
			Success: false,
			Message: fmt.Sprintf(
				"version mismatch: client=%s, server=%s, restart the neru daemon",
				cmd.Version,
				serverVersion,
			),
			Code: CodeVersionMismatch,
		})

		return
	}

	if stream, isStream := s.streamHandlers[cmd.Action]; isStream {
		s.serveStream(ctx, connection, encoder, cmd, stream, reply, logger)

		return
	}

	response := s.handler(ctx, cmd)
	response.Version = serverVersion

	reply(response)
}

// protocolRefusal returns a refusal for a protocol this daemon doesn't speak,
// or nil. Zero means the client didn't ask.
func protocolRefusal(protocol int) *Response {
	switch {
	case protocol < 0:
		return &Response{
			Success: false,
			Message: fmt.Sprintf("protocol must not be negative, got %d", protocol),
			Code:    CodeInvalidInput,
		}
	case protocol > ProtocolVersion:
		return &Response{
			Version: BuildVersion(),
			Success: false,
			Message: fmt.Sprintf(
				"client needs protocol %d, daemon speaks %d",
				protocol,
				ProtocolVersion,
			),
			Code: CodeVersionMismatch,
		}
	default:
		return nil
	}
}

// writeResponse sends one response with a fresh write deadline. Handlers can
// run long (a sequence may wait on a mode), and a slow success still needs its
// reply delivered.
func writeResponse(connection net.Conn, encoder *json.Encoder, response Response) error {
	response.Protocol = ProtocolVersion

	deadlineErr := connection.SetWriteDeadline(time.Now().Add(ConnectionWriteTimeout))
	if deadlineErr != nil {
		return deadlineErr
	}

	return encoder.Encode(response)
}

// isPeerGoneErr reports whether err means the peer already left (broken
// pipe, reset, or closed). These are harmless races.
func isPeerGoneErr(err error) bool {
	return errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.ErrClosedPipe)
}

// Client provides an interface for sending commands to the IPC server.
type Client struct {
	socketPath string
	dial       func(ctx context.Context, dialer net.Dialer, path string) (net.Conn, error)
}

// NewClient creates a new IPC client instance.
func NewClient() *Client {
	return &Client{
		socketPath: SocketPath(),
		dial:       ipcendpoint.Dial,
	}
}

// Send transmits a command to the IPC server using the default timeout.
func (c *Client) Send(cmd Command) (Response, error) {
	return c.SendWithTimeout(cmd, DefaultTimeout)
}

// SendWithTimeout transmits a command to the IPC server with a specified timeout.
func (c *Client) SendWithTimeout(cmd Command, timeout time.Duration) (Response, error) {
	dialer := net.Dialer{
		Timeout: ConnectionTimeout,
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	connection, connectionErr := c.dial(ctx, dialer, c.socketPath)
	if connectionErr != nil {
		if derrors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Response{}, derrors.New(
				derrors.CodeTimeout,
				"connection timeout: neru may be unresponsive",
			)
		}

		return Response{}, derrors.Wrap(
			connectionErr,
			derrors.CodeIPCFailed,
			connectFailureMessage(),
		)
	}

	response, exchangeErr := exchange(ctx, connection, cmd, timeout)

	// A failed close still fails the call, or the caller never hears of it.
	connectionCloseErr := connection.Close()

	if exchangeErr != nil {
		return Response{}, exchangeErr
	}

	if connectionCloseErr != nil {
		return response, derrors.Wrap(
			connectionCloseErr,
			derrors.CodeIPCFailed,
			"failed to close connection",
		)
	}

	return response, nil
}

// exchange sends cmd over connection and reads the daemon's reply.
func exchange(
	ctx context.Context,
	connection net.Conn,
	cmd Command,
	timeout time.Duration,
) (Response, error) {
	connectionDeadlineErr := connection.SetDeadline(time.Now().Add(timeout))
	if connectionDeadlineErr != nil {
		return Response{}, derrors.Wrap(
			connectionDeadlineErr,
			derrors.CodeIPCFailed,
			"failed to set connection deadline",
		)
	}

	encoder := json.NewEncoder(connection)
	decoder := json.NewDecoder(connection)

	if cmd.Version == "" {
		cmd.Version = BuildVersion()
	}

	encodeErr := encoder.Encode(cmd)
	if encodeErr != nil {
		if derrors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Response{}, derrors.New(
				derrors.CodeTimeout,
				"send timeout: neru may be unresponsive",
			)
		}

		return Response{}, derrors.Wrap(encodeErr, derrors.CodeIPCFailed, "failed to send command")
	}

	var response Response

	decodeErr := decoder.Decode(&response)
	if decodeErr != nil {
		if derrors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Response{}, derrors.New(
				derrors.CodeTimeout,
				"receive timeout: neru may be unresponsive",
			)
		}

		return Response{}, derrors.Wrap(
			decodeErr,
			derrors.CodeIPCFailed,
			"failed to receive response",
		)
	}

	return response, nil
}

// connectFailureMessage explains a failed connect, plus any hint the
// transport has about where a daemon might be.
func connectFailureMessage() string {
	message := "failed to connect to neru (is it running?)"

	hint := ipcendpoint.Hint()
	if hint != "" {
		message += "; " + hint
	}

	return message
}

// IsServerRunning reports whether the daemon accepts connections, even with
// a different build version.
func IsServerRunning() bool {
	client := NewClient()

	// Any response, even a version mismatch, means it's up.
	_, err := client.SendWithTimeout(Command{Action: "ping"}, PingTimeout)

	return err == nil
}
