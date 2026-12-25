package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/derrors"
	"github.com/y3owk1n/neru/v2/internal/domain"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// ModeConfig holds one mode command's docs. Its flags come from the grammar's
// descriptor table.
type ModeConfig struct {
	// Mode is the mode the command enters and its name.
	Mode domain.Mode

	Short string
	Long  string

	// Aliases are other spellings, such as "recursive-grid".
	Aliases []string
}

// BuildModeCommand creates the CLI command for a mode, idle included. The
// grammar decides which flags each accepts.
func BuildModeCommand(config ModeConfig) *cobra.Command {
	cmd := &cobra.Command{
		Use:     domain.ModeString(config.Mode),
		Aliases: config.Aliases,
		Short:   config.Short,
		Long:    config.Long,
		// Refuse stray arguments ("neru idle left_click"). The custom mode
		// command takes one, the declared mode to enter.
		Args: modeArgs(config.Mode),
		RunE: func(cmd *cobra.Command, args []string) error {
			request, err := readModeCommand(cmd, args, config)
			if err != nil {
				return err
			}

			// Parse first, so a typo fails the same whether the daemon is up.
			runningErr := requiresRunningInstance()
			if runningErr != nil {
				return runningErr
			}

			return sendCommand(cmd, request.action, request.args)
		},
	}

	registerModeFlags(cmd, config)

	return cmd
}

// modeArgs returns a mode command's positional args: none, or one declared
// mode name for the custom mode command.
func modeArgs(mode domain.Mode) cobra.PositionalArgs {
	if mode == domain.ModeCustom {
		return cobra.ExactArgs(1)
	}

	return cobra.NoArgs
}

// registerModeFlags registers exactly the flags the grammar gives the mode.
// Presence-only flags are booleans, repeatable ones are lists, the rest are
// values.
func registerModeFlags(cmd *cobra.Command, config ModeConfig) {
	for _, descriptor := range modecmd.All() {
		if descriptor.AcceptedBy(config.Mode) {
			registerFlag(cmd, descriptor)
		}
	}
}

// registerFlag registers one flag in the shape its rule reads.
func registerFlag(cmd *cobra.Command, descriptor modecmd.Descriptor) {
	name, short, usage := descriptor.Name().String(), descriptor.Short(), descriptor.Usage()

	switch descriptor.Kind() {
	case modecmd.KindPresence:
		cmd.Flags().BoolP(name, short, false, usage)
	case modecmd.KindList:
		cmd.Flags().StringArrayP(name, short, nil, usage)
	case modecmd.KindValue:
		cmd.Flags().StringP(name, short, "", usage)
	}
}

// modeRequest is what a mode command sends: its action and arguments.
type modeRequest struct {
	action string
	args   []string
}

// readModeCommand turns the typed command into a request. The grammar
// validates the activation and writes it back out, so errors match the
// daemon's word for word.
func readModeCommand(cmd *cobra.Command, args []string, config ModeConfig) (modeRequest, error) {
	activation, err := readActivation(cmd, config.Mode)
	if err != nil {
		return modeRequest{}, err
	}

	if config.Mode == domain.ModeCustom {
		activation.Name = args[0]
	}

	validateErr := modecmd.Validate(activation)
	if validateErr != nil {
		return modeRequest{}, validateErr
	}

	return modeRequest{
		action: domain.ModeString(config.Mode),
		args:   modecmd.Render(activation),
	}, nil
}

// readActivation builds the activation from the typed flags. Unset flags add
// nothing, so config applies. A presence-only flag set false counts as unset.
func readActivation(cmd *cobra.Command, mode domain.Mode) (modecmd.Activation, error) {
	activation := modecmd.Activation{Mode: mode}

	for _, descriptor := range modecmd.All() {
		if !descriptor.AcceptedBy(mode) || !cmd.Flags().Changed(descriptor.Name().String()) {
			continue
		}

		err := applyFlag(cmd, descriptor, &activation)
		if err != nil {
			return modecmd.Activation{}, err
		}
	}

	return activation, nil
}

// readTargetsFromStdin reads --targets from stdin, up to what the daemon
// accepts in one request.
func readTargetsFromStdin(cmd *cobra.Command) (string, error) {
	stdin, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), ipc.MaxCommandBytes+1))
	if err != nil {
		return "", derrors.Wrap(err, derrors.CodeInvalidInput, "read --targets from stdin")
	}

	if len(stdin) > ipc.MaxCommandBytes {
		return "", derrors.Newf(
			derrors.CodeInvalidInput,
			"--targets on stdin exceeds the %d byte limit of one request",
			ipc.MaxCommandBytes,
		)
	}

	return string(stdin), nil
}

// applyFlag passes one flag's typed value to the flag's rule.
func applyFlag(
	cmd *cobra.Command,
	descriptor modecmd.Descriptor,
	activation *modecmd.Activation,
) error {
	name := descriptor.Name().String()

	switch descriptor.Kind() {
	case modecmd.KindPresence:
		on, err := cmd.Flags().GetBool(name)
		if err != nil || !on {
			return err
		}

		return descriptor.Apply(activation, "")

	case modecmd.KindList:
		values, err := cmd.Flags().GetStringArray(name)
		if err != nil {
			return err
		}

		for _, value := range values {
			applyErr := descriptor.Apply(activation, value)
			if applyErr != nil {
				return applyErr
			}
		}

		return nil

	case modecmd.KindValue:
		value, err := cmd.Flags().GetString(name)
		if err != nil {
			return err
		}

		// Only the CLI has stdin for --targets.
		if descriptor.Name() == modecmd.FlagTargets && value == "-" {
			stdin, readErr := readTargetsFromStdin(cmd)
			if readErr != nil {
				return readErr
			}

			value = stdin
		}

		return descriptor.Apply(activation, value)
	}

	// Unreachable while the exhaustiveness check holds. Fail loudly so no flag
	// is silently dropped.
	return derrors.Newf(
		derrors.CodeInternal,
		"%s is written in a shape this command cannot read",
		descriptor.Name().Long(),
	)
}
