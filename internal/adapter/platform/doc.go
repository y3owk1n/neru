// Package platform builds the per-OS implementations of the core ports and is
// the only place that picks a build's adapter. Factories are build-tagged so
// each target imports only its own adapter package and its cgo.
//
// On Linux, backend_linux.go also detects the live compositor at runtime.
// profile.go summarizes backend families and CGO needs for `neru doctor`.
package platform
