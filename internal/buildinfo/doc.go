// Package buildinfo holds the binary's build-stamped identity, so `--version`,
// the man page generator and the tray needn't import internal/cli.
//
// Version, GitCommit and BuildDate are set with -ldflags -X (LDFLAGS in the
// justfile and nix/package.nix). Without ldflags they keep their defaults.
package buildinfo
