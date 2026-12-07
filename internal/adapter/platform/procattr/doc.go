// Package procattr keeps Windows from giving a console window to a child
// process Neru spawns. The daemon has no console, so each child would flash
// one, long enough for a tiling window manager to tile it.
package procattr
