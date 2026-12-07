package ipcctrl

import (
	"strings"

	"github.com/y3owk1n/neru/internal/adapter/ipc"
	"github.com/y3owk1n/neru/internal/domain/modecmd"
)

// probeArgs walks a hints probe's arguments, handling both "--flag=value" and
// "--flag value" with the bounds check in one place. Mode commands use the
// grammar in internal/domain/modecmd.
type probeArgs struct {
	args []string
	// index is the argument being read. take advances it past a value.
	index int
}

// newProbeArgs starts a walk over a request's arguments, skipping the
// request's name if the caller included it.
func newProbeArgs(cmd ipc.Command) *probeArgs {
	if len(cmd.Args) > 0 && cmd.Args[0] == cmd.Action {
		return &probeArgs{args: cmd.Args[1:]}
	}

	return &probeArgs{args: cmd.Args}
}

// more reports whether an argument remains.
func (m *probeArgs) more() bool { return m.index < len(m.args) }

// arg returns the argument being read.
func (m *probeArgs) arg() string { return m.args[m.index] }

// next moves to the following argument.
func (m *probeArgs) next() { m.index++ }

// is reports whether the current argument is the named flag, in any spelling
// that flag accepts.
func (m *probeArgs) is(name modecmd.Flag) bool {
	descriptor, known := modecmd.Lookup(name)
	if !known {
		return false
	}

	return descriptor.Match(m.arg())
}

// take reads the current flag's value in either form, consuming the next
// argument if needed. missing is the full message shown when there's no value.
func (m *probeArgs) take(missing string) (string, *ipc.Response) {
	arg := m.arg()

	if _, after, ok := strings.Cut(arg, "="); ok {
		return after, nil
	}

	if m.index+1 >= len(m.args) {
		return "", &ipc.Response{
			Success: false,
			Message: missing,
			Code:    ipc.CodeInvalidInput,
		}
	}

	m.index++

	return m.args[m.index], nil
}

// refuse builds the refusal a flag returns when its value is unusable.
func refuse(message string) *ipc.Response {
	return &ipc.Response{
		Success: false,
		Message: message,
		Code:    ipc.CodeInvalidInput,
	}
}
