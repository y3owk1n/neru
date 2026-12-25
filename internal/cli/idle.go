package cli

import "github.com/y3owk1n/neru/v2/internal/domain"

// IdleCmd is the CLI idle command. It takes no flags, and the shared builder
// rejects any given.
var IdleCmd = BuildModeCommand(ModeConfig{
	Mode:  domain.ModeIdle,
	Short: "Exit the current navigation mode",
	Long: `Exit the current navigation mode (hints, grid, recursive-grid, scroll)
and return to idle state. Useful for scripting mode transitions.`,
})

func init() {
	RootCmd.AddCommand(IdleCmd)
}
