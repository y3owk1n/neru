package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestBoundedReader_Read(t *testing.T) {
	t.Parallel()

	const payload = "hello"

	tests := []struct {
		name      string
		input     string
		remaining int64
		want      string
		wantErr   error
	}{
		{
			name:      "reads a payload that fits",
			input:     payload,
			remaining: 16,
			want:      payload,
			wantErr:   nil,
		},
		{
			// A decoder stops once it has a whole JSON value and doesn't ask
			// for the byte past the budget. io.ReadAll does.
			name:      "spends the budget exactly",
			input:     payload,
			remaining: 5,
			want:      payload,
			wantErr:   errCommandTooLarge,
		},
		{
			name:      "refuses a payload past the budget",
			input:     payload + " world",
			remaining: 5,
			want:      payload,
			wantErr:   errCommandTooLarge,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			reader := &boundedReader{
				reader:    strings.NewReader(testCase.input),
				remaining: testCase.remaining,
			}

			read, err := io.ReadAll(reader)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("io.ReadAll() error = %v, want %v", err, testCase.wantErr)
			}

			if string(read) != testCase.want {
				t.Errorf("io.ReadAll() = %q, want %q", read, testCase.want)
			}
		})
	}
}

func TestWriteResponse_AfterAcceptDeadline(t *testing.T) {
	t.Parallel()

	server, client := net.Pipe()

	t.Cleanup(func() {
		_ = server.Close()
		_ = client.Close()
	})

	// Act like a handler that ran past the connection's original deadline.
	setDeadlineErr := server.SetDeadline(time.Now().Add(-time.Second))
	if setDeadlineErr != nil {
		t.Fatalf("SetDeadline: %v", setDeadlineErr)
	}

	decoded := make(chan Response, 1)

	go func() {
		var response Response

		decodeErr := json.NewDecoder(client).Decode(&response)
		if decodeErr != nil {
			close(decoded)

			return
		}

		decoded <- response
	}()

	writeErr := writeResponse(
		server,
		json.NewEncoder(server),
		Response{Success: true, Message: "ran 3 step(s)", Code: CodeOK},
	)
	if writeErr != nil {
		t.Fatalf("writeResponse() error = %v, want the reply to be sent anyway", writeErr)
	}

	select {
	case response, ok := <-decoded:
		if !ok {
			t.Fatal("client could not decode the response")
		}

		if !response.Success || response.Message != "ran 3 step(s)" {
			t.Fatalf("client received %+v, want the response that was written", response)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the response never reached the client")
	}
}

func TestWriteResponse_StalledClient(t *testing.T) {
	t.Parallel()

	server, client := net.Pipe()

	t.Cleanup(func() {
		_ = server.Close()
		_ = client.Close()
	})

	// net.Pipe is unbuffered and nothing reads the client end. The write
	// blocks until the deadline set by writeResponse expires.
	done := make(chan error, 1)

	go func() {
		done <- writeResponse(
			server,
			json.NewEncoder(server),
			Response{Success: true, Code: CodeOK},
		)
	}()

	select {
	case writeErr := <-done:
		var netErr net.Error
		if !errors.As(writeErr, &netErr) || !netErr.Timeout() {
			t.Fatalf("writeResponse() error = %v, want a timeout once nobody reads", writeErr)
		}
	case <-time.After(ConnectionWriteTimeout + 5*time.Second):
		t.Fatal("writeResponse() never returned; the write deadline is not being applied")
	}
}

// failingCloseConn is a connection whose Close reports an error. A test cannot
// make a real socket's Close fail.
type failingCloseConn struct {
	net.Conn
}

var errCloseFailed = errors.New("close failed")

func (c failingCloseConn) Close() error {
	_ = c.Conn.Close()

	return errCloseFailed
}

func TestClient_SendCloseError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		reply        bool
		wantClose    bool
		wantResponse bool
	}{
		{
			name:         "after the daemon replied",
			reply:        true,
			wantClose:    true,
			wantResponse: true,
		},
		{
			name:         "keeps the receive error when the daemon hung up",
			reply:        false,
			wantClose:    false,
			wantResponse: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			daemon, conn := net.Pipe()
			t.Cleanup(func() { _ = daemon.Close() })

			go func() {
				var cmd Command

				decodeErr := json.NewDecoder(daemon).Decode(&cmd)
				if decodeErr != nil || !testCase.reply {
					_ = daemon.Close()

					return
				}

				//nolint:errchkjson // The client may close the pipe first.
				_ = json.NewEncoder(daemon).Encode(Response{Success: true, Code: CodeOK})
			}()

			client := &Client{
				dial: func(context.Context, net.Dialer, string) (net.Conn, error) {
					return failingCloseConn{Conn: conn}, nil
				},
			}

			response, err := client.SendWithTimeout(Command{Action: "ping"}, 2*time.Second)
			if err == nil {
				t.Fatal("SendWithTimeout() error = nil, want the failure reported")
			}

			if got := errors.Is(err, errCloseFailed); got != testCase.wantClose {
				t.Fatalf("errors.Is(err, errCloseFailed) = %v, want %v (err = %v)",
					got, testCase.wantClose, err)
			}

			if response.Success != testCase.wantResponse {
				t.Fatalf("response.Success = %v, want %v", response.Success, testCase.wantResponse)
			}
		})
	}
}
