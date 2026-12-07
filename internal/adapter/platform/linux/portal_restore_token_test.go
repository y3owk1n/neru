//go:build linux

package linux

import (
	"os"
	"path/filepath"
	"testing"
)

// storeUnderTempState builds a store under a throwaway XDG_STATE_HOME, so the
// permission checks see only what the store creates.
func storeUnderTempState(t *testing.T) (*fileRestoreTokenStore, string) {
	t.Helper()

	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)

	store, err := newFileRestoreTokenStore(remoteDesktopTokenBase)
	if err != nil {
		t.Fatalf("newFileRestoreTokenStore(remoteDesktopTokenBase) error = %v", err)
	}

	return store, filepath.Join(state, "neru")
}

func TestFileRestoreTokenStore_SaveOwnerOnly(t *testing.T) {
	store, dir := storeUnderTempState(t)

	err := store.save("token-abc")
	if err != nil {
		t.Fatalf("save() error = %v", err)
	}

	info, err := os.Stat(store.path)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}

	if got := info.Mode().Perm(); got != restoreTokenFileMode {
		t.Errorf("token file mode = %v, want %v", got, restoreTokenFileMode)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat token directory: %v", err)
	}

	if got := dirInfo.Mode().Perm(); got != restoreTokenDirMode {
		t.Errorf("token directory mode = %v, want %v", got, restoreTokenDirMode)
	}

	if got := store.load(); got != "token-abc" {
		t.Errorf("load() = %q, want %q", got, "token-abc")
	}
}

func TestFileRestoreTokenStore_SaveTightens(t *testing.T) {
	store, dir := storeUnderTempState(t)

	err := os.MkdirAll(dir, restoreTokenDirMode)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	err = os.WriteFile(store.path, []byte("stale"), 0o644)
	if err != nil {
		t.Fatalf("seed loose token file: %v", err)
	}

	err = store.save("token-xyz")
	if err != nil {
		t.Fatalf("save() error = %v", err)
	}

	info, err := os.Stat(store.path)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}

	if got := info.Mode().Perm(); got != restoreTokenFileMode {
		t.Errorf("token file mode = %v, want %v", got, restoreTokenFileMode)
	}

	if got := store.load(); got != "token-xyz" {
		t.Errorf("load() = %q, want %q", got, "token-xyz")
	}
}

func TestFileRestoreTokenStore_Clear(t *testing.T) {
	store, _ := storeUnderTempState(t)

	err := store.save("token-abc")
	if err != nil {
		t.Fatalf("save() error = %v", err)
	}

	err = store.clear()
	if err != nil {
		t.Fatalf("clear() error = %v", err)
	}

	if got := store.load(); got != "" {
		t.Errorf("load() after clear = %q, want empty", got)
	}

	err = store.clear()
	if err != nil {
		t.Errorf("clear() on an already-cleared store error = %v, want nil", err)
	}
}

// TestFileRestoreTokenStore_LoadWhitespace exists because the
// portal refuses a trailing newline.
func TestFileRestoreTokenStore_LoadWhitespace(t *testing.T) {
	store, dir := storeUnderTempState(t)

	err := os.MkdirAll(dir, restoreTokenDirMode)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	err = os.WriteFile(store.path, []byte("  token-abc\n"), restoreTokenFileMode)
	if err != nil {
		t.Fatalf("seed token file: %v", err)
	}

	if got := store.load(); got != "token-abc" {
		t.Errorf("load() = %q, want %q", got, "token-abc")
	}
}

// onDesktop sets backend as the stored grants' desktop for the test.
func onDesktop(t *testing.T, backend string) {
	t.Helper()

	previous := tokenDesktop.Load()

	setTokenDesktop(backend)
	t.Cleanup(func() { tokenDesktop.Store(previous) })
}

// storeOn builds the screencast token store for backend's desktop.
func storeOn(t *testing.T, backend string) *fileRestoreTokenStore {
	t.Helper()

	onDesktop(t, backend)

	store, err := newFileRestoreTokenStore(screenCastTokenBase)
	if err != nil {
		t.Fatalf("newFileRestoreTokenStore(screenCastTokenBase) error = %v", err)
	}

	return store
}

func TestFileRestoreTokenStore_PerDesktop(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	err := storeOn(t, backendWaylandKDE).save("kde-grant")
	if err != nil {
		t.Fatalf("save() on KDE error = %v", err)
	}

	gnome := storeOn(t, backendWaylandGNOME)
	if got := gnome.load(); got != "" {
		t.Fatalf("load() on GNOME = %q, want no token before GNOME granted one", got)
	}

	err = gnome.save("gnome-grant")
	if err != nil {
		t.Fatalf("save() on GNOME error = %v", err)
	}

	if got := storeOn(t, backendWaylandKDE).load(); got != "kde-grant" {
		t.Errorf("load() on KDE = %q, want %q", got, "kde-grant")
	}

	if got := storeOn(t, backendWaylandGNOME).load(); got != "gnome-grant" {
		t.Errorf("load() on GNOME = %q, want %q", got, "gnome-grant")
	}
}

func TestFileRestoreTokenStore_LegacyShared(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)

	dir := filepath.Join(state, "neru")

	err := os.MkdirAll(dir, restoreTokenDirMode)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	shared := filepath.Join(dir, screenCastTokenBase+restoreTokenSuffix)

	err = os.WriteFile(shared, []byte("shared-grant"), restoreTokenFileMode)
	if err != nil {
		t.Fatalf("write shared token: %v", err)
	}

	store := storeOn(t, backendWaylandKDE)
	if got := store.load(); got != "shared-grant" {
		t.Fatalf("load() = %q, want the shared token %q", got, "shared-grant")
	}

	err = store.clear()
	if err != nil {
		t.Fatalf("clear() error = %v", err)
	}

	_, err = os.Stat(shared)
	if !os.IsNotExist(err) {
		t.Errorf("shared token still on disk after clear(), stat error = %v", err)
	}

	if got := store.load(); got != "" {
		t.Errorf("load() after clear() = %q, want no token", got)
	}
}
