// Package accessibility implements ports.AccessibilityPort: clickable
// elements, the focused app, and element tree walks.
//
// It holds the adapter and the filtering that shapes backend results for the
// hint services. Subpackage ax is the backend contract, atspi the Linux
// backend over D-Bus, and native the macOS and Windows backend.
// factory_linux.go and factory_other.go pick the backend.
package accessibility
