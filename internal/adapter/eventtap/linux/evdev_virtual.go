//go:build linux

package linux

import (
	"path/filepath"
	"strings"
)

// sysfsRoot is the sysfs mount.
const sysfsRoot = "/sys"

// isVirtualInputNode reports whether an event node belongs to a uinput device,
// such as a remapper's output. Those sit under devices/virtual/input in sysfs,
// and Bluetooth (virtual/misc/uhid) keyboards don't. root is a test seam.
func isVirtualInputNode(root string, path string) bool {
	target, err := filepath.EvalSymlinks(filepath.Join(root, "class", "input", filepath.Base(path)))
	if err != nil {
		return false
	}

	return strings.HasPrefix(
		target,
		filepath.Join(root, "devices", "virtual", "input")+string(filepath.Separator),
	)
}
