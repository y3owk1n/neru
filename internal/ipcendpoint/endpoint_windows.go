//go:build windows

package ipcendpoint

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"sync"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Named pipe transport on Windows via go-winio. The pipe namespace is
// machine-wide, so the name includes the owner's SID and the pipe's security
// descriptor allows only that SID.
const (
	// pipePrefix is the stem every neru endpoint name is built from.
	pipePrefix = `\\.\pipe\neru`

	// legacyPipePath is the old machine-wide name. Dial tries it only when the
	// per-user name has no server, and it must pass verifyPipeServer too. Lets
	// an upgraded CLI reach an old daemon so the version handshake can ask for a
	// restart. Drop once old daemons are gone.
	legacyPipePath = pipePrefix

	// pipeBufferBytes is the buffer quota on each side of the pipe. With none,
	// some command lengths (513 bytes, say) never reached the daemon. 64 KiB
	// matches ipc.MaxCommandBytes.
	pipeBufferBytes = 64 << 10
)

// pipeHandle exposes the raw handle of a go-winio pipe so the server check can
// ask which process is on the other end.
type pipeHandle interface {
	Fd() uintptr
}

// pipeIdentity resolves this process's user SID once, from the process token.
// It never blocks but can fail.
var pipeIdentity = sync.OnceValues(currentUserSID) //nolint:gochecknoglobals

// currentUserSID returns the string form of the SID owning this process.
func currentUserSID() (string, error) {
	user, tokenErr := windows.GetCurrentProcessToken().GetTokenUser()
	if tokenErr != nil {
		return "", derrors.Wrap(
			tokenErr,
			derrors.CodeIPCFailed,
			"cannot read this process's user identity",
		)
	}

	return user.User.Sid.String(), nil
}

// pipeSecurityDescriptor is a protected DACL (no inherited entries) with one
// generic-all allow ACE for sid.
func pipeSecurityDescriptor(sid string) string {
	return "D:P(A;;GA;;;" + sid + ")"
}

// DaemonPath is where the daemon listens. Empty when the user's SID can't be
// read. Listen and Dial report why.
func DaemonPath() string {
	sid, sidErr := pipeIdentity()
	if sidErr != nil {
		return ""
	}

	return pipePrefix + "-" + sid
}

// ClientPath returns the endpoint a client should dial. A named pipe can't be
// inspected without opening it, so the legacy fallback lives in Dial.
func ClientPath() string {
	return DaemonPath()
}

// Hint returns extra guidance for a failed connection. None on Windows, since
// Dial already falls back to the legacy name.
func Hint() string {
	return ""
}

// Listen creates the daemon's pipe at path, open to this user alone.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	ctxErr := ctx.Err()
	if ctxErr != nil {
		return nil, ctxErr
	}

	sid, sidErr := pipeIdentity()
	if sidErr != nil {
		return nil, sidErr
	}

	listener, listenErr := winio.ListenPipe(path, &winio.PipeConfig{
		SecurityDescriptor: pipeSecurityDescriptor(sid),
		InputBufferSize:    pipeBufferBytes,
		OutputBufferSize:   pipeBufferBytes,
	})
	if listenErr != nil {
		return nil, derrors.Wrapf(
			listenErr,
			derrors.CodeIPCFailed,
			"cannot create the IPC endpoint %s (another process may already hold that name)",
			path,
		)
	}

	return listener, nil
}

// Dial opens path and returns the connection only if the serving process runs
// as this user. go-winio dials at SECURITY_ANONYMOUS, so the server can't
// impersonate the caller, and nothing is written before verifyPipeServer
// passes. If the per-user name has no server, the legacy name is tried under
// the same check so an old daemon can report the version mismatch.
func Dial(ctx context.Context, dialer net.Dialer, path string) (net.Conn, error) {
	sid, sidErr := pipeIdentity()
	if sidErr != nil {
		return nil, sidErr
	}

	if dialer.Timeout > 0 {
		var cancel context.CancelFunc

		ctx, cancel = context.WithTimeout(ctx, dialer.Timeout)
		defer cancel()
	}

	conn, dialErr := dialVerifiedPipe(ctx, path, sid)
	if errors.Is(dialErr, fs.ErrNotExist) && path == DaemonPath() {
		legacyConn, legacyErr := dialVerifiedPipe(ctx, legacyPipePath, sid)
		if legacyErr == nil {
			return legacyConn, nil
		}

		// Report the error from the per-user name. A missing legacy pipe is
		// normal.
	}

	return conn, dialErr
}

// dialVerifiedPipe opens path and closes it again unless owner is serving it.
func dialVerifiedPipe(ctx context.Context, path string, owner string) (net.Conn, error) {
	conn, dialErr := winio.DialPipeContext(ctx, path)
	if dialErr != nil {
		return nil, dialErr
	}

	verifyErr := verifyPipeServer(conn, path, owner)
	if verifyErr != nil {
		_ = conn.Close()

		return nil, verifyErr
	}

	return conn, nil
}

// verifyPipeServer reports whether the process serving conn runs as owner.
// Any failure to tell is a refusal, since another account can take the name
// first.
func verifyPipeServer(conn net.Conn, path string, owner string) error {
	pipe, ok := conn.(pipeHandle)
	if !ok {
		return derrors.Newf(derrors.CodeIPCFailed, "cannot read the owner of %s", path)
	}

	serverSID, sidErr := pipeServerSID(windows.Handle(pipe.Fd()))
	if sidErr != nil {
		return derrors.Wrapf(sidErr, derrors.CodeIPCFailed, "cannot read the owner of %s", path)
	}

	if serverSID != owner {
		return derrors.Newf(
			derrors.CodeIPCFailed,
			"%s belongs to %s rather than to this user",
			path,
			serverSID,
		)
	}

	return nil
}

// pipeServerSID returns the string SID of the user running the process that
// serves the pipe behind handle.
func pipeServerSID(handle windows.Handle) (string, error) {
	var pid uint32

	pidErr := windows.GetNamedPipeServerProcessId(handle, &pid)
	if pidErr != nil {
		return "", pidErr
	}

	process, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if openErr != nil {
		return "", openErr
	}
	defer func() { _ = windows.CloseHandle(process) }()

	var token windows.Token

	tokenErr := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token)
	if tokenErr != nil {
		return "", tokenErr
	}
	defer func() { _ = token.Close() }()

	user, userErr := token.GetTokenUser()
	if userErr != nil {
		return "", userErr
	}

	return user.User.Sid.String(), nil
}

// Cleanup does nothing. A named pipe goes away with its last handle.
func Cleanup(_ string) error {
	return nil
}

// AcquireInstanceLock takes no lock on Windows. Windows refuses a second
// process creating the same pipe, so a second daemon fails in Listen.
func AcquireInstanceLock() (func(), error) {
	return func() {}, nil
}
