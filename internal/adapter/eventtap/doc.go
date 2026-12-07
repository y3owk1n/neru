// Package eventtap implements ports.EventTapPort over the platform keyboard
// capture backends.
//
// Adapter wraps a tap.Tap and tracks whether capture is enabled. Package tap
// holds the backend contract, and darwin, linux and windows implement it.
// factory_<os>.go picks the backend.
package eventtap
