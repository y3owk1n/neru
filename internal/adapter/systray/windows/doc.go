// Package windows drives the windows system tray.
//
// Windows-only, so filenames carry no platform suffix. Package-level functions
// because there's one process-wide native tray. The parent package's Adapter
// wraps it as a port.
package windows
