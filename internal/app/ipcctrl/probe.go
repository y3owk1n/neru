package ipcctrl

import (
	"context"

	"github.com/y3owk1n/neru/v2/internal/adapter/ipc"
	"github.com/y3owk1n/neru/v2/internal/domain/element"
	"github.com/y3owk1n/neru/v2/internal/domain/modecmd"
)

// probeOptions is what a hints probe needs. A probe draws and enters nothing,
// so it takes only the collection flags plus --label-direction, never the
// activation flags.
type probeOptions struct {
	FilterRoles        []string
	FilterTextContains []string
	Strategy           string
	CaptureScope       string
	LabelDirection     string
	SplitWord          bool
}

// extractProbeOptions reads a probe request's flags. Unknown flags are
// refused, so an activation flag doesn't silently do nothing. Flag names come
// from the modecmd grammar.
func (c *Controller) extractProbeOptions(cmd ipc.Command) (probeOptions, *ipc.Response) {
	var opts probeOptions

	args := newProbeArgs(cmd)
	for ; args.more(); args.next() {
		resp := readProbeFlag(args, &opts)
		if resp != nil {
			return opts, resp
		}
	}

	return opts, nil
}

// readProbeFlag reads the flag the reader is positioned on into opts.
func readProbeFlag(args *probeArgs, opts *probeOptions) *ipc.Response {
	switch {
	case args.is(modecmd.FlagRole):
		return readProbeList(args, modecmd.FlagRole, &opts.FilterRoles)

	case args.is(modecmd.FlagText):
		return readProbeList(args, modecmd.FlagText, &opts.FilterTextContains)

	case args.is(modecmd.FlagStrategy):
		value, resp := args.take(valueMessage(modecmd.FlagStrategy))
		if resp != nil {
			return resp
		}

		strategy, err := modecmd.ParseStrategy(value)
		if err != nil {
			return refuse(valueMessage(modecmd.FlagStrategy))
		}

		opts.Strategy = strategy

		return nil

	case args.is(modecmd.FlagCaptureScope):
		value, resp := args.take(valueMessage(modecmd.FlagCaptureScope))
		if resp != nil {
			return resp
		}

		scope, err := modecmd.ParseCaptureScope(value)
		if err != nil {
			return refuse(valueMessage(modecmd.FlagCaptureScope))
		}

		opts.CaptureScope = scope

		return nil

	case args.is(modecmd.FlagLabelDirection):
		value, resp := args.take(valueMessage(modecmd.FlagLabelDirection))
		if resp != nil {
			return resp
		}

		direction, err := modecmd.ParseLabelDirection(value)
		if err != nil {
			return refuse(valueMessage(modecmd.FlagLabelDirection))
		}

		opts.LabelDirection = direction

		return nil

	case args.is(modecmd.FlagSplitWord):
		opts.SplitWord = true

		return nil

	default:
		return refuse("unexpected argument for a hints probe: " + args.arg())
	}
}

// roleEntry spells a native role with this platform's vocabulary prefix, so
// it can be passed back to --role.
func roleEntry(role element.Role) string {
	vocab, ok := element.CurrentVocabulary()
	if !ok || role == "" {
		return string(role)
	}

	return string(vocab) + ":" + string(role)
}

// readProbeList appends a comma separated filter. The flag repeats and
// entries accumulate.
func readProbeList(args *probeArgs, flag modecmd.Flag, field *[]string) *ipc.Response {
	value, resp := args.take(valueMessage(flag))
	if resp != nil {
		return resp
	}

	// An empty value is a mistake, so refuse it.
	if value == "" {
		return refuse(valueMessage(flag))
	}

	*field = append(*field, parseCSV(value)...)

	return nil
}

// valueMessage is a flag's missing or bad value message, shared by probes and
// mode commands.
func valueMessage(flag modecmd.Flag) string {
	descriptor, known := modecmd.Lookup(flag)
	if !known {
		return flag.Long() + " requires a value"
	}

	return descriptor.ValueMessage()
}

// handleQueryHints handles `neru query hints`. It returns what hints mode
// would label in the focused window, without drawing or entering a mode.
func (c *Controller) handleQueryHints(ctx context.Context, cmd ipc.Command) ipc.Response {
	if c.Modes == nil {
		return c.modesUnavailableResponse()
	}

	opts, errResp := c.extractProbeOptions(cmd)
	if errResp != nil {
		return *errResp
	}

	hints, probeErr := c.Modes.ProbeHints(
		ctx,
		opts.FilterRoles,
		opts.FilterTextContains,
		opts.Strategy,
		opts.CaptureScope,
		opts.LabelDirection,
		opts.SplitWord,
	)
	if probeErr != nil {
		return queryFailedResponse("hints", probeErr)
	}

	data := ipc.HintsData{Hints: make([]ipc.HintData, len(hints))}
	for idx, hint := range hints {
		elem := hint.Element()
		bounds := elem.Bounds()
		data.Hints[idx] = ipc.HintData{
			Label:       hint.Label(),
			Role:        roleEntry(elem.Role()),
			Title:       elem.Title(),
			Description: elem.Description(),
			Value:       elem.Value(),
			Source:      string(elem.Source()),
			Identifier:  elem.Identifier(),
			Focused:     elem.IsFocused(),
			X:           bounds.Min.X,
			Y:           bounds.Min.Y,
			Width:       bounds.Dx(),
			Height:      bounds.Dy(),
		}
	}

	return ipc.Response{Success: true, Message: "hints retrieved", Data: data, Code: ipc.CodeOK}
}
