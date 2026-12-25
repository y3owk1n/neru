//go:build !windows

package ipcendpoint

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/y3owk1n/neru/v2/internal/derrors"
)

// Unix socket endpoint for darwin and linux. The socket is 0600 inside a 0700
// directory owned by the daemon's user, so the socket mode is never the only
// gate and another account can't squat the name (`/tmp` is world-writable
// wherever `$TMPDIR` is unset).
const (
	// SocketName is the name of the socket file inside the endpoint directory.
	SocketName = "neru.sock"

	// lockName is the file beside the socket that a daemon holds an exclusive
	// lock on for as long as it runs (see AcquireInstanceLock).
	lockName = "neru.lock"

	// socketPerms is the socket's own mode: owner-only.
	socketPerms = 0o600

	// endpointDirPerms is the mode of the directory holding the endpoint:
	// owner-only, no traversal for anyone else.
	endpointDirPerms fs.FileMode = 0o700

	// endpointDirName is the endpoint directory inside a runtime directory that
	// is already private to one user.
	endpointDirName = "neru"

	// endpointDirPrefix starts the endpoint directory's name inside a shared
	// temporary directory, where the owner has to be part of the name.
	endpointDirPrefix = "neru-"

	// runtimeDirRoot is where a Linux session's runtime directory lives. Probed
	// only when $XDG_RUNTIME_DIR is absent (see endpointDirs). On macOS the
	// probe finds nothing and costs one Lstat.
	runtimeDirRoot = "/run/user"

	// endpointDirCandidates is how many directories endpointDirs can return: the
	// session's runtime directory, and the temporary directory behind it.
	endpointDirCandidates = 2
)

// endpointDirs returns the directories the endpoint may live in, most
// preferred first. The daemon binds in the first, and the CLI searches the list.
//
// A systemd daemon and a CLI run from cron or `ssh host neru status` may not
// share $XDG_RUNTIME_DIR. It is always /run/user/<uid> when set, so probing
// that path keeps both on the same endpoint.
func endpointDirs() []string {
	uid := os.Getuid()
	dirs := make([]string, 0, endpointDirCandidates)

	sessionDir := sessionRuntimeDir(uid)
	if sessionDir != "" {
		dirs = append(dirs, filepath.Join(sessionDir, endpointDirName))
	}

	// os.TempDir() is per-user and 0700 on macOS and shared on Linux, so the
	// owner goes in the name and prepareEndpointDir insists on the mode.
	return append(dirs, filepath.Join(os.TempDir(), endpointDirPrefix+strconv.Itoa(uid)))
}

// sessionRuntimeDir returns this session's runtime directory, or "" when there
// is none to use.
func sessionRuntimeDir(uid int) string {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if filepath.IsAbs(runtimeDir) {
		return runtimeDir
	}

	// Variable absent. When set, it is this same path.
	sessionDir := filepath.Join(runtimeDirRoot, strconv.Itoa(uid))
	if verifyOwnedDir(sessionDir) != nil {
		return ""
	}

	return sessionDir
}

// DaemonPath is where the daemon listens.
func DaemonPath() string {
	return filepath.Join(endpointDirs()[0], SocketName)
}

// legacyEndpointPath is the old socket location, straight in the temporary
// directory. Clients dial it only if it is a socket this user owns and no
// current endpoint exists, so an upgraded CLI can reach an old daemon and the
// version handshake can ask for a restart. Safe, since another account can't
// create a file owned by this user or unlink one from a sticky directory.
// Drop once old daemons are gone.
func legacyEndpointPath() string {
	return filepath.Join(os.TempDir(), SocketName)
}

// ClientPath returns the endpoint a client should dial: the first candidate
// that exists and is a socket this user owns, or the daemon's preferred path
// when there is none to be found.
func ClientPath() string {
	dirs := endpointDirs()

	for _, dir := range dirs {
		candidate := filepath.Join(dir, SocketName)
		if verifyPrivateDir(dir) == nil && verifyOwnedSocket(candidate) == nil {
			return candidate
		}
	}

	if legacy := legacyEndpointPath(); verifyOwnedSocket(legacy) == nil {
		return legacy
	}

	return filepath.Join(dirs[0], SocketName)
}

// Hint returns extra guidance for a failed connection. None on Unix, since
// ClientPath already falls back to the legacy location.
func Hint() string {
	return ""
}

// prepareEndpointDir creates the endpoint directory and refuses to use one this
// user does not exclusively own.
func prepareEndpointDir(dir string) error {
	mkdirErr := os.MkdirAll(dir, endpointDirPerms)
	if mkdirErr != nil {
		return derrors.Wrapf(
			mkdirErr,
			derrors.CodeIPCFailed,
			"cannot create the IPC endpoint directory %s",
			dir,
		)
	}

	// Check ownership before chmod so a planted directory reports as foreign,
	// not as a failed chmod.
	ownerErr := verifyOwnedDir(dir)
	if ownerErr != nil {
		return ownerErr
	}

	// MkdirAll applies the umask and leaves an existing directory's mode alone.
	chmodErr := os.Chmod(dir, endpointDirPerms)
	if chmodErr != nil {
		return derrors.Wrapf(
			chmodErr,
			derrors.CodeIPCFailed,
			"cannot restrict the IPC endpoint directory %s to its owner",
			dir,
		)
	}

	return nil
}

// prepareEndpoint clears the way for a fresh listener, refusing to unlink
// anything that is not this user's own socket.
func prepareEndpoint(path string) error {
	ownedErr := verifyOwnedSocket(path)
	if ownedErr != nil {
		if errors.Is(ownedErr, fs.ErrNotExist) {
			return nil
		}

		return ownedErr
	}

	removeErr := os.Remove(path)
	if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return derrors.Wrapf(
			removeErr,
			derrors.CodeIPCFailed,
			"cannot remove the stale IPC endpoint %s",
			path,
		)
	}

	return nil
}

// Listen binds the daemon's socket at path, in a directory only this user can
// enter, refusing to replace anything that is not this user's own socket.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	dirErr := prepareEndpointDir(filepath.Dir(path))
	if dirErr != nil {
		return nil, dirErr
	}

	prepareErr := prepareEndpoint(path)
	if prepareErr != nil {
		return nil, prepareErr
	}

	listener, listenErr := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if listenErr != nil {
		return nil, derrors.Wrapf(
			listenErr,
			derrors.CodeIPCFailed,
			"cannot listen on the IPC endpoint %s",
			path,
		)
	}

	// bind() applies the umask. The 0700 directory protects the socket until
	// this chmod.
	chmodErr := os.Chmod(path, socketPerms)
	if chmodErr != nil {
		_ = listener.Close()

		return nil, derrors.Wrapf(
			chmodErr,
			derrors.CodeIPCFailed,
			"cannot restrict the IPC endpoint %s to its owner",
			path,
		)
	}

	return listener, nil
}

// AcquireInstanceLock makes this process the only daemon for this user, or
// returns ErrAlreadyRunning when another one already is. The kernel drops the
// lock when the process exits, even on a crash, so it never goes stale.
//
// Listen replaces whatever socket this user owns, and Cleanup removes it, so
// both are safe only while this lock is held.
func AcquireInstanceLock() (func(), error) {
	dir := filepath.Dir(DaemonPath())

	dirErr := prepareEndpointDir(dir)
	if dirErr != nil {
		return nil, dirErr
	}

	path := filepath.Join(dir, lockName)

	file, openErr := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, socketPerms)
	if openErr != nil {
		return nil, derrors.Wrapf(
			openErr,
			derrors.CodeIPCFailed,
			"cannot open the instance lock %s",
			path,
		)
	}

	flockErr := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if flockErr != nil {
		_ = file.Close()

		if errors.Is(flockErr, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}

		return nil, derrors.Wrapf(
			flockErr,
			derrors.CodeIPCFailed,
			"cannot take the instance lock %s",
			path,
		)
	}

	return func() { _ = file.Close() }, nil
}

// Dial connects to the daemon's socket at path.
func Dial(ctx context.Context, dialer net.Dialer, path string) (net.Conn, error) {
	return dialer.DialContext(ctx, "unix", path)
}

// Cleanup removes the socket at path once the daemon stops listening on it.
func Cleanup(path string) error {
	removeErr := os.Remove(path)
	if removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return removeErr
	}

	return nil
}

// inspectOwnedDir returns dir's metadata if it is a real directory owned by
// this user. Symlinks are rejected so a planted link can't move the endpoint.
func inspectOwnedDir(dir string) (fs.FileInfo, error) {
	info, lstatErr := os.Lstat(dir)
	if lstatErr != nil {
		return nil, derrors.Wrapf(
			lstatErr,
			derrors.CodeIPCFailed,
			"cannot inspect the IPC endpoint directory %s",
			dir,
		)
	}

	if !info.Mode().IsDir() {
		return nil, derrors.Newf(
			derrors.CodeIPCFailed,
			"the IPC endpoint directory %s is not a directory",
			dir,
		)
	}

	ownerErr := verifyOwner(dir, info)
	if ownerErr != nil {
		return nil, ownerErr
	}

	return info, nil
}

// verifyOwnedDir reports whether dir is a real directory belonging to this user.
func verifyOwnedDir(dir string) error {
	_, err := inspectOwnedDir(dir)

	return err
}

// verifyPrivateDir is verifyOwnedDir plus a 0700 mode check. Clients use it to
// decide whether to trust the endpoint inside.
func verifyPrivateDir(dir string) error {
	info, err := inspectOwnedDir(dir)
	if err != nil {
		return err
	}

	if info.Mode().Perm()&0o077 != 0 {
		return derrors.Newf(
			derrors.CodeIPCFailed,
			"the IPC endpoint directory %s is reachable by other users",
			dir,
		)
	}

	return nil
}

// verifyOwnedSocket reports whether path is a socket owned by this user. A
// missing path wraps fs.ErrNotExist, which prepareEndpoint treats as a clear
// path.
func verifyOwnedSocket(path string) error {
	info, lstatErr := os.Lstat(path)
	if lstatErr != nil {
		return derrors.Wrapf(
			lstatErr,
			derrors.CodeIPCFailed,
			"cannot inspect the IPC endpoint %s",
			path,
		)
	}

	if info.Mode()&fs.ModeSocket == 0 {
		return derrors.Newf(
			derrors.CodeIPCFailed,
			"%s exists and is not a socket, so neru will not replace it",
			path,
		)
	}

	return verifyOwner(path, info)
}

// verifyOwner reports whether info describes something owned by this user.
func verifyOwner(path string, info fs.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return derrors.Newf(derrors.CodeIPCFailed, "cannot read the owner of %s", path)
	}

	if int(stat.Uid) != os.Getuid() {
		return derrors.Newf(
			derrors.CodeIPCFailed,
			"%s belongs to uid %d rather than to this user",
			path,
			stat.Uid,
		)
	}

	return nil
}
