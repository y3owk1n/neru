//go:build darwin

package darwin

// SupportsSupplementaryElements is true. macOS has the Dock, menu bar,
// Notification Center, Stage Manager and Picture-in-Picture for hints to scan.
func SupportsSupplementaryElements() bool { return true }
