//go:build linux

package linux

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// Stores portal restore tokens, so KDE's consent prompt is asked once. The
// portal returns a token for a persist_mode session, and presenting it later
// restores the session without a prompt.
//
// RemoteDesktop (input) and ScreenCast (capture) are separate consents with
// separate files, so revoking one keeps the other.
//
// A token is a credential. Store it owner only and never log it, put it in an
// error, or show it in `neru doctor`.
const (
	// restoreTokenFileMode is owner read and write only.
	restoreTokenFileMode os.FileMode = 0o600
	// restoreTokenDirMode is owner only.
	restoreTokenDirMode os.FileMode = 0o700
	// remoteDesktopTokenBase and screenCastTokenBase start the token file names
	// under XDG_STATE_HOME/neru.
	remoteDesktopTokenBase = "remote-desktop"
	screenCastTokenBase    = "screen-cast"
	// restoreTokenSuffix ends every token file name.
	restoreTokenSuffix = ".token"
)

// tokenDesktop is the backend label (wayland-kde, wayland-gnome) that issued
// the stored grants. Each desktop's portal only honors its own tokens, so
// each gets its own file. Set once by NewSystemAdapter.
var tokenDesktop atomic.Pointer[string]

// setTokenDesktop records the backend the stored grants belong to.
func setTokenDesktop(backend string) {
	tokenDesktop.Store(&backend)
}

// restoreTokenStore keeps the restore token across restarts. An interface so
// tests can skip the filesystem.
type restoreTokenStore interface {
	// load returns the stored token, or "" if missing or unreadable.
	load() string
	// save replaces the stored token.
	save(token string) error
	// clear removes the stored token. Clearing nothing is not an error.
	clear() error
}

// fileRestoreTokenStore stores the token in Neru's state directory.
type fileRestoreTokenStore struct {
	path string
	// legacyPath is the old file shared by all desktops. load falls back to it
	// and clear removes it. Equals path when no desktop was recorded.
	legacyPath string
}

var _ restoreTokenStore = (*fileRestoreTokenStore)(nil)

// newFileRestoreTokenStore resolves grant's token path under XDG_STATE_HOME
// for the recorded desktop, like LogDir. It creates nothing on disk.
func newFileRestoreTokenStore(grant string) (*fileRestoreTokenStore, error) {
	base, err := xdgDir("XDG_STATE_HOME", ".local", "state")
	if err != nil {
		return nil, err
	}

	dir := filepath.Join(base, "neru")
	legacy := filepath.Join(dir, grant+restoreTokenSuffix)

	path := legacy
	if desktop := tokenDesktop.Load(); desktop != nil && *desktop != "" {
		path = filepath.Join(dir, grant+"."+*desktop+restoreTokenSuffix)
	}

	return &fileRestoreTokenStore{path: path, legacyPath: legacy}, nil
}

// load reads the trimmed token, falling back to the legacy file.
func (s *fileRestoreTokenStore) load() string {
	contents, err := os.ReadFile(s.path)
	if err != nil {
		contents, err = os.ReadFile(s.legacyPath)
	}

	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(contents))
}

// save writes the token through a temp file renamed over the target. The file
// always gets restoreTokenFileMode, and a crash mid write keeps the old token.
func (s *fileRestoreTokenStore) save(token string) error {
	dir := filepath.Dir(s.path)

	err := os.MkdirAll(dir, restoreTokenDirMode)
	if err != nil {
		return err
	}

	// Temp file named after its target, unique so concurrent saves don't
	// collide.
	temp, err := os.CreateTemp(dir, "."+filepath.Base(s.path)+".*")
	if err != nil {
		return err
	}

	// Always remove the temp file.
	defer func() { _ = os.Remove(temp.Name()) }()

	err = temp.Chmod(restoreTokenFileMode)
	if err != nil {
		_ = temp.Close()

		return err
	}

	_, err = temp.WriteString(token)
	if err != nil {
		_ = temp.Close()

		return err
	}

	err = temp.Close()
	if err != nil {
		return err
	}

	return os.Rename(temp.Name(), s.path)
}

// clear removes the token and the legacy file. Missing files are fine.
func (s *fileRestoreTokenStore) clear() error {
	for _, path := range []string{s.path, s.legacyPath} {
		err := os.Remove(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}
