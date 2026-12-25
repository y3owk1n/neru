package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"go.uber.org/zap"

	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/ipcendpoint"
)

// maxStreams caps open streams. Each holds a connection and a goroutine
// until its client leaves.
const maxStreams = 16

// StreamHandler serves a streaming action. It writes values through emit and
// returns when ctx ends (client left or server stopped) or emit fails.
//
// An error before the first emit refuses the stream and becomes the client's
// reply. After that, an error only ends the stream.
type StreamHandler func(ctx context.Context, cmd Command, emit func(value any) error) error

// HandleStream registers handler for action. Call it before Start.
func (s *Server) HandleStream(action string, handler StreamHandler) {
	if s.streamHandlers == nil {
		s.streamHandlers = make(map[string]StreamHandler)
	}

	s.streamHandlers[action] = handler
}

// serveStream serves a stream action until it ends. It replies OK just before
// the first value, so a stream that can't start replies with its error.
func (s *Server) serveStream(
	ctx context.Context,
	connection net.Conn,
	encoder *json.Encoder,
	cmd Command,
	handler StreamHandler,
	reply func(Response),
	logger *zap.Logger,
) {
	if refusal := s.addStream(connection); refusal != nil {
		reply(*refusal)

		return
	}
	defer s.removeStream(connection)

	// Streams outlive the command read deadline.
	deadlineErr := connection.SetReadDeadline(time.Time{})
	if deadlineErr != nil {
		logger.Debug("Failed to clear the stream's read deadline", zap.Error(deadlineErr))

		return
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The client sends nothing more, so this read returns only when the
	// client leaves or Stop closes the connection. Either ends the stream.
	go func() {
		_, _ = io.Copy(io.Discard, connection)

		cancel()
	}()

	started := false
	emit := func(value any) error {
		if !started {
			reply(
				Response{
					Version: BuildVersion(),
					Success: true,
					Message: "streaming",
					Code:    CodeOK,
				},
			)

			started = true
		}

		writeErr := connection.SetWriteDeadline(time.Now().Add(ConnectionWriteTimeout))
		if writeErr != nil {
			return writeErr
		}

		return encoder.Encode(value)
	}

	handlerErr := handler(streamCtx, cmd, emit)

	switch {
	case handlerErr == nil, isPeerGoneErr(handlerErr), streamCtx.Err() != nil:
		logger.Debug("Stream ended", zap.String("action", cmd.Action))
	case !started:
		reply(Response{
			Version: BuildVersion(),
			Success: false,
			Message: handlerErr.Error(),
			Code:    responseCode(handlerErr),
		})
	default:
		logger.Debug("Stream ended on a failed write",
			zap.String("action", cmd.Action), zap.Error(handlerErr))
	}
}

// responseCode returns the wire error code for a refused stream's error.
func responseCode(err error) string {
	switch {
	case derrors.IsNotSupported(err):
		return CodeNotSupported
	case derrors.IsCode(err, derrors.CodeInvalidInput):
		return CodeInvalidInput
	default:
		return CodeActionFailed
	}
}

// addStream records connection as an open stream, or returns a refusal when
// maxStreams are open or Stop already ran.
func (s *Server) addStream(connection net.Conn) *Response {
	s.streamsMu.Lock()
	defer s.streamsMu.Unlock()

	if s.streamsClosed {
		return &Response{
			Version: BuildVersion(),
			Success: false,
			Message: "the daemon is stopping",
			Code:    CodeActionFailed,
		}
	}

	if len(s.streams) >= maxStreams {
		return &Response{
			Version: BuildVersion(),
			Success: false,
			Message: fmt.Sprintf("at most %d streams can be open at once", maxStreams),
			Code:    CodeBusy,
		}
	}

	if s.streams == nil {
		s.streams = make(map[net.Conn]struct{})
	}

	s.streams[connection] = struct{}{}

	return nil
}

// removeStream forgets a stream that has ended.
func (s *Server) removeStream(connection net.Conn) {
	s.streamsMu.Lock()
	defer s.streamsMu.Unlock()

	delete(s.streams, connection)
}

// closeStreams closes all stream connections, ending their handlers, and
// refuses new streams. streamsMu is a leaf lock.
func (s *Server) closeStreams() {
	s.streamsMu.Lock()
	defer s.streamsMu.Unlock()

	s.streamsClosed = true

	for connection := range s.streams {
		_ = connection.Close()
	}
}

// Stream sends cmd and passes each line after the reply to each, until the
// daemon closes the connection or each fails. timeout applies to the connect
// and the reply only.
//
// A refused stream returns its reply. A stream the daemon ends returns the
// accepting reply. Either way the error is nil unless the close fails.
func (c *Client) Stream(
	cmd Command,
	timeout time.Duration,
	each func(line json.RawMessage) error,
) (Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	connection, dialErr := ipcendpoint.Dial(
		ctx,
		net.Dialer{Timeout: ConnectionTimeout},
		c.socketPath,
	)
	if dialErr != nil {
		return Response{}, derrors.Wrap(dialErr, derrors.CodeIPCFailed, connectFailureMessage())
	}

	return streamOver(connection, cmd, timeout, each)
}

// streamOver runs Stream on connection, then closes it.
func streamOver(
	connection net.Conn,
	cmd Command,
	timeout time.Duration,
	each func(line json.RawMessage) error,
) (Response, error) {
	response, streamErr := readStream(connection, cmd, timeout, each)

	// A failed close still fails the call, or the caller never hears of it.
	closeErr := connection.Close()

	if streamErr != nil {
		return response, streamErr
	}

	if closeErr != nil {
		return response, derrors.Wrap(
			closeErr,
			derrors.CodeIPCFailed,
			"failed to close connection",
		)
	}

	return response, nil
}

// readStream sends cmd over connection, reads the reply, and hands each line
// after it to each.
func readStream(
	connection net.Conn,
	cmd Command,
	timeout time.Duration,
	each func(line json.RawMessage) error,
) (Response, error) {
	deadlineErr := connection.SetDeadline(time.Now().Add(timeout))
	if deadlineErr != nil {
		return Response{}, derrors.Wrap(
			deadlineErr,
			derrors.CodeIPCFailed,
			"failed to set connection deadline",
		)
	}

	if cmd.Version == "" {
		cmd.Version = BuildVersion()
	}

	encodeErr := json.NewEncoder(connection).Encode(cmd)
	if encodeErr != nil {
		return Response{}, derrors.Wrap(encodeErr, derrors.CodeIPCFailed, "failed to send command")
	}

	decoder := json.NewDecoder(connection)

	var response Response

	decodeErr := decoder.Decode(&response)
	if decodeErr != nil {
		return Response{}, derrors.Wrap(
			decodeErr,
			derrors.CodeIPCFailed,
			"failed to receive response",
		)
	}

	if !response.Success {
		return response, nil
	}

	clearErr := connection.SetDeadline(time.Time{})
	if clearErr != nil {
		return response, derrors.Wrap(
			clearErr,
			derrors.CodeIPCFailed,
			"failed to clear connection deadline",
		)
	}

	for {
		var line json.RawMessage

		lineErr := decoder.Decode(&line)
		if errors.Is(lineErr, io.EOF) || isPeerGoneErr(lineErr) {
			return response, nil
		}

		if lineErr != nil {
			return response, derrors.Wrap(
				lineErr,
				derrors.CodeIPCFailed,
				"failed to read the stream",
			)
		}

		eachErr := each(line)
		if eachErr != nil {
			return response, eachErr
		}
	}
}
