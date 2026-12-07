//go:build linux

package gnomeshell

import (
	"bytes"
	"context"
	"embed"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// UUID is the extension's GNOME Shell id, also its directory name and the
// gnome-extensions argument.
const UUID = "neru@y3owk1n.github.io"

const (
	extensionDirMode  = 0o755
	extensionFileMode = 0o644
	enableTimeout     = 3 * time.Second
	// The shell enables whatever this setting lists at login, even unseen
	// extensions. gnome-extensions enable refuses one the shell hasn't loaded.
	settingsCommand = "gsettings"
	settingsSchema  = "org.gnome.shell"
	settingsKey     = "enabled-extensions"
)

// extensionFiles are written verbatim into the user's extensions directory.
//
//go:embed extension/extension.js extension/metadata.json
var extensionFiles embed.FS

var extensionFileNames = []string{"extension.js", "metadata.json"}

// extensionDir returns $XDG_DATA_HOME/gnome-shell/extensions/<uuid>, with
// XDG_DATA_HOME defaulting to ~/.local/share.
func extensionDir() string {
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}

		dataHome = filepath.Join(home, ".local", "share")
	}

	return filepath.Join(dataHome, "gnome-shell", "extensions", UUID)
}

// Install writes the extension into dir, replacing files that differ, and
// reports whether anything was written. An up-to-date install writes nothing.
func Install(dir string) (bool, error) {
	err := os.MkdirAll(dir, extensionDirMode)
	if err != nil {
		return false, err
	}

	changed := false

	for _, name := range extensionFileNames {
		want, err := extensionFiles.ReadFile("extension/" + name)
		if err != nil {
			return changed, err
		}

		path := filepath.Join(dir, name)

		have, err := os.ReadFile(path)
		if err == nil && bytes.Equal(have, want) {
			continue
		}

		err = os.WriteFile(path, want, extensionFileMode)
		if err != nil {
			return changed, err
		}

		changed = true
	}

	return changed, nil
}

// installIfShellIsUp installs the extension once per process when GNOME Shell
// is on the bus and the extension isn't, and enables it for the next login.
// It returns a sentence naming the user's next step. Without a shell on the
// bus it does nothing.
func (b *Bridge) installIfShellIsUp(conn *dbus.Conn) string {
	b.startMu.Lock()
	dir, done := b.dataDir, b.installed
	b.installed = true
	b.startMu.Unlock()

	if done || dir == "" {
		return ""
	}

	shellUp, err := nameHasOwner(conn, shellName)
	if err != nil || !shellUp {
		return ""
	}

	// Only enable a first install. A copy already on disk but not on the bus
	// was disabled by the user or awaits login, so leave it.
	fresh := !Installed(dir)

	changed, err := Install(dir)
	if err != nil {
		return "it could not be installed into " + dir + ": " + err.Error()
	}

	if !fresh {
		verb := "it is installed in "
		if changed {
			verb = "it has been updated in "
		}

		return verb + dir + ", and if it is enabled, log out and back in to load it, " +
			"otherwise run `gnome-extensions enable " + UUID + "`"
	}

	if !enable() {
		return "it has been installed into " + dir + ", so log out and back in, then run " +
			"`gnome-extensions enable " + UUID + "` to load it"
	}

	return "it has been installed into " + dir + " and enabled, so log out and back in to load it"
}

// Installed reports whether any version of the extension is in dir, by
// checking for metadata.json.
func Installed(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "metadata.json"))

	return err == nil
}

// enable adds the extension to enabled-extensions and reports whether it's
// listed afterwards. Best effort.
func enable() bool {
	ctx, cancel := context.WithTimeout(context.Background(), enableTimeout)
	defer cancel()

	current, err := exec.CommandContext(ctx, settingsCommand, "get", settingsSchema, settingsKey).
		Output()
	if err != nil {
		return false
	}

	uuids := parseStringArray(string(current))
	if slices.Contains(uuids, UUID) {
		return true
	}

	next := formatStringArray(append(uuids, UUID))

	return exec.CommandContext(ctx, settingsCommand, "set", settingsSchema, settingsKey, next).
		Run() ==
		nil
}

// parseStringArray parses gsettings output for a string array, such as
// ['a', 'b'] or @as []. UUIDs never contain quotes.
func parseStringArray(text string) []string {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "@as")
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "[")
	text = strings.TrimSuffix(text, "]")

	var items []string

	for item := range strings.SplitSeq(text, ",") {
		item = strings.TrimSpace(item)
		item = strings.Trim(item, "'\"")

		if item != "" {
			items = append(items, item)
		}
	}

	return items
}

func formatStringArray(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + item + "'"
	}

	return "[" + strings.Join(quoted, ", ") + "]"
}
