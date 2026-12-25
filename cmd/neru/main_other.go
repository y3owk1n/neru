//go:build !darwin

package main

import "github.com/y3owk1n/neru/v2/internal/cli"

// main starts the CLI. See main_darwin.go for why it's per platform.
func main() {
	cli.LaunchFunc = LaunchDaemon

	cli.Execute()
}
