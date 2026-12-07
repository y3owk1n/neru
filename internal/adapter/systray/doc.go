// Package systray implements ports.SystrayPort over the platform trays:
// darwin (NSStatusItem via cgo), linux (D-Bus StatusNotifierItem with
// dbusmenu), windows (Shell_NotifyIcon). backend_<os>.go aliases each
// backend's functions so Adapter is written once.
package systray
