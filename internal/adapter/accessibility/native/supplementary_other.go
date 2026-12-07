//go:build !darwin

package native

// supportsSupplementaryElements is false off macOS, so hints skip the Dock,
// menu bar and other macOS surfaces. Probing for those apps by bundle ID would
// only log "application not found".
func supportsSupplementaryElements() bool { return false }
